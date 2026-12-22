// Książkomat: podsumowanie przeczytanych książek. Program uruchamia mały serwer
// dostępny tylko na tym komputerze i pokazuje go w osobnym oknie.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ksiazkomat/core"
)

//go:embed web
var webFS embed.FS

//go:embed data/books.tsv.gz
var booksGz []byte

//go:embed data/date.txt
var booksDate string

type App struct {
	dir   string
	store *Store
	idx   *core.Index
	addr  string

	mu       sync.Mutex
	clients  map[chan string]bool
	lastGone time.Time
	ready    bool
	update   *release
	updating bool
	quit     chan struct{}
	demo     bool
	filling  atomic.Bool  // trwa uzupełnianie okładek
	left     atomic.Int32 // ile książek zostało do sprawdzenia
	syncedAt time.Time

	thumbs chan struct{}
}

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Ksiazkomat")
}

func main() {
	dir := flag.String("dane", dataDir(), "folder z danymi")
	port := flag.Int("port", 0, "stały port (0 = dowolny wolny)")
	noWin := flag.Bool("bez-okna", false, "nie otwieraj okna i nie zamykaj się samoczynnie")
	after := flag.Bool("po-aktualizacji", false, "przejmij okno poprzedniej wersji")
	demo := flag.Bool("pokaz", false, "pokaz na testowych książkach, bez dotykania prawdziwej listy")
	flag.Parse()
	if *demo {
		*dir = filepath.Join(*dir, "pokaz")
	}
	if err := run(*dir, *port, *noWin, *after, *demo); err != nil {
		showError("Książkomat nie mógł się uruchomić.\n\n" + err.Error())
		os.Exit(1)
	}
}

func run(dir string, port int, noWin, after, demo bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	portFile := filepath.Join(dir, "okno.txt")
	// Drugie kliknięcie ikony: pokaż okno już działającego programu zamiast otwierać drugą kopię danych.
	if raw, err := os.ReadFile(portFile); err == nil && !noWin && !after {
		addr := strings.TrimSpace(string(raw))
		c := http.Client{Timeout: time.Second}
		if res, err := c.Get("http://" + addr + "/api/hej"); err == nil {
			body, _ := io.ReadAll(io.LimitReader(res.Body, 100))
			res.Body.Close()
			if string(body) == "ksiazkomat" {
				_, err := openWindow("http://"+addr+"/", dir)
				return err
			}
		}
	}
	if lf, err := os.OpenFile(filepath.Join(dir, "dziennik.txt"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil && !noWin {
		log.SetOutput(lf)
		defer lf.Close()
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	for i := 0; err != nil && after && i < 60; i++ { // poprzednia wersja właśnie zwalnia adres
		time.Sleep(250 * time.Millisecond)
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	}
	if err != nil {
		return err
	}
	// Dane czytamy dopiero, gdy adres jest nasz, czyli żadna inna kopia programu już nic nie zapisze.
	if demo {
		if err := seedDemo(dir); err != nil {
			return err
		}
	}
	store, err := OpenStore(dir)
	if err != nil {
		return err
	}
	a := &App{demo: demo, quit: make(chan struct{}), dir: dir, store: store, idx: &core.Index{}, addr: ln.Addr().String(),
		clients: map[chan string]bool{}, lastGone: time.Now().Add(90 * time.Second), thumbs: make(chan struct{}, 4)}
	os.WriteFile(portFile, []byte(a.addr), 0o644)
	defer func() {
		// Po aktualizacji plik należy już do nowej wersji.
		if !a.updating {
			os.Remove(portFile)
		}
	}()
	go a.background()
	if !demo {
		go a.watchUpdates()
	}

	srv := &http.Server{Handler: a.guard(a.routes()), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Println("adres: http://" + a.addr)
	if noWin {
		return <-errc
	}
	if !after {
		if _, err := openWindow("http://"+a.addr+"/", dir); err != nil {
			return err
		}
	}
	// Okno trzyma otwarte połączenie; gdy zniknie na kilka sekund, kończymy pracę.
	for {
		select {
		case err := <-errc:
			return err
		case <-a.quit:
			srv.Close()
			return nil
		case <-time.After(time.Second):
			a.mu.Lock()
			gone := len(a.clients) == 0 && time.Now().After(a.lastGone.Add(6*time.Second))
			a.mu.Unlock()
			if gone {
				return nil
			}
		}
	}
}

// background wczytuje bazę tytułów i dociąga nowości.
func (a *App) background() {
	gz, err := gzip.NewReader(bytes.NewReader(booksGz))
	if err == nil {
		err = a.idx.Load(gz)
	}
	if err != nil {
		log.Println("baza tytułów:", err)
	}
	news := a.loadNews()
	a.idx.Add(news.Books)
	since, _ := time.Parse("2006-01-02", strings.TrimSpace(booksDate))
	if news.Synced.After(since) {
		since = news.Synced
	}
	a.mu.Lock()
	a.ready, a.syncedAt = true, since
	a.mu.Unlock()
	a.send("status")
	a.retryCovers()
	for {
		wait := 30 * time.Minute
		if time.Since(since) > 12*time.Hour {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			err := a.syncNews(ctx, since)
			cancel()
			if err != nil {
				log.Println("nowości:", err)
				wait = 5 * time.Minute
			} else {
				since = time.Now()
				a.mu.Lock()
				a.syncedAt = since
				a.mu.Unlock()
				a.send("status")
			}
		}
		time.Sleep(wait)
	}
}

// retryCovers dociąga okładki książek dodanych bez internetu.
func (a *App) retryCovers() {
	if !a.filling.CompareAndSwap(false, true) {
		return
	}
	a.store.mu.Lock()
	var todo []ReadBook
	for _, b := range slices.Concat(a.store.lib.Want, a.store.lib.Books) {
		if b.Cover == "" {
			todo = append(todo, b)
		}
	}
	a.store.mu.Unlock()
	go func() {
		for i := len(todo) - 1; i >= 0; i-- { // od ostatnio dodanych
			a.left.Store(int32(i + 1))
			a.send("covers")
			a.attachCover(todo[i], "")
			if i > 0 {
				time.Sleep(4 * time.Second) // Apple pozwala na ok. 20 zapytań na minutę
			}
		}
		a.left.Store(0)
		a.filling.Store(false)
		a.send("covers")
	}()
}

func (a *App) attachCover(b ReadBook, hint string) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	raw, err := a.findCover(ctx, hint, b.ISBN, b.Title, b.Author)
	if err != nil {
		log.Println("okładka:", b.Title, err)
		return
	}
	if err := a.setCover(b.ID, raw, false); err == nil {
		a.send("library")
	}
}

func (a *App) setCover(id string, raw []byte, replace bool) error {
	ext := imageExt(raw)
	if ext == "" {
		return errors.New("To nie jest obrazek. Wybierz plik JPG, PNG lub WEBP.")
	}
	name := id + "-" + strconv.FormatInt(time.Now().UnixMilli(), 36) + ext
	if err := os.WriteFile(filepath.Join(a.dir, "okladki", name), raw, 0o644); err != nil {
		return err
	}
	return a.store.update(func(l *Library) error {
		b := l.find(id)
		if b == nil || (b.Cover != "" && !replace) {
			os.Remove(filepath.Join(a.dir, "okladki", name))
			return errors.New("Tej książki nie ma już na liście.")
		}
		b.Cover = name
		return nil
	})
}

func (a *App) send(msg string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.clients {
		select {
		case c <- msg:
		default:
		}
	}
}

// guard wpuszcza tylko nasze okno: chroni dane przed stronami otwartymi w zwykłej przeglądarce.
func (a *App) guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.addr {
			http.Error(w, "zły adres", 403)
			return
		}
		if r.Method != "GET" && r.Header.Get("X-Ksiazkomat") != "1" {
			http.Error(w, "niedozwolone", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(400)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (a *App) library(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(a.store.JSON())
}

var reCoverName = regexp.MustCompile(`^k\d+-[a-z0-9]+\.(jpg|png|webp|gif)$`)

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	m.Handle("GET /", http.FileServerFS(sub))
	m.HandleFunc("GET /api/hej", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ksiazkomat") })
	m.HandleFunc("GET /api/library", func(w http.ResponseWriter, r *http.Request) { a.library(w) })
	m.HandleFunc("GET /api/genres", func(w http.ResponseWriter, r *http.Request) { reply(w, core.Genres) })
	m.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		reply(w, map[string]any{"version": version, "demo": a.demo, "coversLeft": a.left.Load(), "update": a.update, "ready": a.ready, "titles": a.idx.Len(), "synced": a.syncedAt.Format("2006-01-02")})
	})
	m.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		bs := a.idx.Search(r.URL.Query().Get("q"), 30, time.Now().Year())
		if bs == nil {
			bs = []core.Book{}
		}
		reply(w, bs)
	})
	m.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		if err := a.install(context.Background()); err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})
		time.AfterFunc(500*time.Millisecond, func() { close(a.quit) })
	})
	m.HandleFunc("POST /api/covers", func(w http.ResponseWriter, r *http.Request) {
		a.retryCovers()
		reply(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/books/{id}/image-search", func(w http.ResponseWriter, r *http.Request) {
		a.store.mu.Lock()
		b := a.store.lib.find(r.PathValue("id"))
		q := ""
		if b != nil {
			q = b.Title + " " + b.Author + " okładka książki"
		}
		a.store.mu.Unlock()
		if q == "" {
			fail(w, errors.New("Tej książki nie ma już na liście."))
			return
		}
		if err := openBrowser("https://www.google.com/search?" + url.Values{"udm": {"2"}, "q": {q}}.Encode()); err != nil {
			fail(w, errors.New("Nie udało się otworzyć przeglądarki."))
			return
		}
		reply(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/demo", func(w http.ResponseWriter, r *http.Request) {
		if err := a.startDemo(); err != nil {
			fail(w, errors.New("Nie udało się otworzyć pokazu."))
			return
		}
		reply(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if err := a.findUpdate(r.Context()); err != nil {
			fail(w, errors.New("Nie udało się sprawdzić aktualizacji. Spróbuj później."))
			return
		}
		reply(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("GET /api/live", func(w http.ResponseWriter, r *http.Request) {
		reply(w, a.searchLive(r.Context(), r.URL.Query().Get("q")))
	})
	m.HandleFunc("GET /api/thumb", a.thumb)
	m.HandleFunc("GET /okladki/{name}", func(w http.ResponseWriter, r *http.Request) {
		n := r.PathValue("name")
		if !reCoverName.MatchString(n) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(a.dir, "okladki", n))
	})
	m.HandleFunc("GET /api/events", a.events)
	m.HandleFunc("GET /api/export.csv", a.exportCSV)
	m.HandleFunc("GET /api/backup.json", a.backup)

	add := func(w http.ResponseWriter, r *http.Request, want bool) {
		var in struct {
			ReadBook
			CoverURL string `json:"coverUrl"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
			fail(w, err)
			return
		}
		b := in.ReadBook
		b.Added = time.Now().UnixMilli()
		if !reCoverName.MatchString(b.Cover) {
			b.Cover = ""
		}
		check := validBook
		if want {
			check, b.Date = validWant, ""
		}
		if err := check(&b); err != nil {
			fail(w, err)
			return
		}
		err := a.store.update(func(l *Library) error {
			b.ID = a.store.newID()
			if want {
				l.Want = append(l.Want, b)
			} else {
				l.Books = append(l.Books, b)
			}
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		if b.Cover == "" {
			go a.attachCover(b, in.CoverURL)
		}
		reply(w, b)
	}
	m.HandleFunc("POST /api/books", func(w http.ResponseWriter, r *http.Request) { add(w, r, false) })
	m.HandleFunc("POST /api/want", func(w http.ResponseWriter, r *http.Request) { add(w, r, true) })
	m.HandleFunc("DELETE /api/want/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.store.update(func(l *Library) error { take(&l.Want, r.PathValue("id")); return nil }); err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	// Przeniesienie między listami to jeden zapis, więc książka nie zginie ani się nie podwoi.
	m.HandleFunc("POST /api/want/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		err := a.store.update(func(l *Library) error {
			b, ok := take(&l.Want, r.PathValue("id"))
			if !ok {
				return errors.New("Tej książki nie ma już na liście.")
			}
			b.Date, b.Added = r.URL.Query().Get("date"), time.Now().UnixMilli()
			if err := validBook(&b); err != nil {
				return err
			}
			l.Books = append(l.Books, b)
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("POST /api/books/{id}/unread", func(w http.ResponseWriter, r *http.Request) {
		err := a.store.update(func(l *Library) error {
			b, ok := take(&l.Books, r.PathValue("id"))
			if !ok {
				return errors.New("Tej książki nie ma już na liście.")
			}
			b.Date = ""
			l.Want = append(l.Want, b)
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("PUT /api/books/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in ReadBook
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
			fail(w, err)
			return
		}
		err := a.store.update(func(l *Library) error {
			b := l.find(r.PathValue("id"))
			if b == nil {
				return errors.New("Tej książki nie ma już na liście.")
			}
			check := validBook
			if l.findWant(b.ID) != nil {
				check, in.Date = validWant, ""
			}
			if err := check(&in); err != nil {
				return err
			}
			in.ID, in.Cover, in.Added = b.ID, b.Cover, b.Added
			*b = in
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("DELETE /api/books/{id}", func(w http.ResponseWriter, r *http.Request) {
		// Plik okładki zostaje, żeby „Cofnij” przywróciło książkę w całości.
		err := a.store.update(func(l *Library) error {
			for i := range l.Books {
				if l.Books[i].ID == r.PathValue("id") {
					l.Books = append(l.Books[:i], l.Books[i+1:]...)
					return nil
				}
			}
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("POST /api/books/{id}/cover", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 15<<20))
		if err == nil {
			err = a.setCover(r.PathValue("id"), raw, true)
		}
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Goals    map[string]int `json:"goals"`
			TextSize int            `json:"textSize"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
			fail(w, err)
			return
		}
		err := a.store.update(func(l *Library) error {
			l.TextSize = max(0, min(2, in.TextSize))
			l.Goals = map[string]int{}
			for y, g := range in.Goals {
				if g > 0 && g < 10000 {
					l.Goals[y] = g
				}
			}
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.library(w)
	})
	m.HandleFunc("POST /api/restore", a.restore)
	return m
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "brak", 500)
		return
	}
	c := make(chan string, 16)
	a.mu.Lock()
	a.clients[c] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.clients, c)
		a.lastGone = time.Now()
		a.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, "data: hej\n\n")
	fl.Flush()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-c:
			fmt.Fprintf(w, "data: %s\n\n", msg)
		case <-tick.C:
			io.WriteString(w, ": .\n\n")
		}
		fl.Flush()
	}
}

// thumb podaje okładkę do podpowiedzi. Tylko szybkie źródła, bez zapytań po tytule.
func (a *App) thumb(w http.ResponseWriter, r *http.Request) {
	select {
	case a.thumbs <- struct{}{}:
		defer func() { <-a.thumbs }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	q := r.URL.Query()
	hint := strings.Replace(strings.Replace(q.Get("u"), "600x600bb", "200x200bb", 1), "-L.jpg", "-M.jpg", 1)
	raw, err := a.findCover(ctx, hint, q.Get("isbn"), "", "")
	w.Header().Set("Cache-Control", "max-age=86400")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(raw))
	w.Write(raw)
}

func (a *App) snapshot() Library {
	var l Library
	json.Unmarshal(a.store.JSON(), &l)
	return l
}

// csvSafe nie pozwala, by Excel potraktował tytuł jak formułę.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (a *App) exportCSV(w http.ResponseWriter, r *http.Request) {
	l := a.snapshot()
	sort.SliceStable(l.Books, func(i, j int) bool { return l.Books[i].Date < l.Books[j].Date })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="Ksiazkomat-lista.csv"`)
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true
	c.Write([]string{"Data przeczytania", "Tytuł", "Autor", "Gatunek", "Liczba stron", "Ocena", "Notatka", "ISBN"})
	for _, b := range l.Books {
		rate, pages := "", ""
		if b.Rating > 0 {
			rate = strconv.Itoa(b.Rating)
		}
		if b.Pages > 0 {
			pages = strconv.Itoa(b.Pages)
		}
		c.Write([]string{b.Date, csvSafe(b.Title), csvSafe(b.Author), csvSafe(b.Genre), pages, rate, csvSafe(b.Note), b.ISBN})
	}
	c.Flush()
}

type backupFile struct {
	Program string            `json:"program"`
	Library Library           `json:"library"`
	Covers  map[string][]byte `json:"covers"`
}

func (a *App) backup(w http.ResponseWriter, r *http.Request) {
	b := backupFile{"ksiazkomat", a.snapshot(), map[string][]byte{}}
	for _, x := range slices.Concat(b.Library.Books, b.Library.Want) {
		if reCoverName.MatchString(x.Cover) {
			if raw, err := os.ReadFile(filepath.Join(a.dir, "okladki", x.Cover)); err == nil {
				b.Covers[x.Cover] = raw
			}
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="Ksiazkomat-kopia-`+time.Now().Format("2006-01-02")+`.json"`)
	reply(w, b)
}

// restore dokłada książki z kopii; niczego nie kasuje, pomija te, które już są.
func (a *App) restore(w http.ResponseWriter, r *http.Request) {
	var in backupFile
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<30)).Decode(&in); err != nil || in.Program != "ksiazkomat" {
		fail(w, errors.New("To nie jest plik kopii zapasowej Książkomatu."))
		return
	}
	for n, raw := range in.Covers {
		p := filepath.Join(a.dir, "okladki", n)
		if _, err := os.Stat(p); err != nil && reCoverName.MatchString(n) && imageExt(raw) != "" {
			os.WriteFile(p, raw, 0o644)
		}
	}
	added := 0
	err := a.store.update(func(l *Library) error {
		have := map[string]bool{}
		for _, b := range slices.Concat(l.Books, l.Want) {
			have[b.ID] = true
		}
		for i, b := range slices.Concat(in.Library.Books, in.Library.Want) {
			check, list := validBook, &l.Books
			if i >= len(in.Library.Books) {
				check, list = validWant, &l.Want
			}
			if have[b.ID] || check(&b) != nil {
				continue
			}
			if !regexp.MustCompile(`^k\d+$`).MatchString(b.ID) {
				b.ID = a.store.newID()
			}
			if !reCoverName.MatchString(b.Cover) {
				b.Cover = ""
			}
			have[b.ID] = true
			*list = append(*list, b)
			added++
		}
		for y, g := range in.Library.Goals {
			if l.Goals[y] == 0 {
				l.Goals[y] = g
			}
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, map[string]int{"added": added})
}
