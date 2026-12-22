package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ksiazkomat/core"
)

const (
	bnURL     = "https://data.bn.org.pl/api/institutions/bibs.json?"
	olURL     = "https://openlibrary.org/search.json?"
	appleURL  = "https://itunes.apple.com/search?"
	olCover   = "https://covers.openlibrary.org/b/"
	googleURL = "https://books.google.com/books?"
)

var web = &http.Client{Timeout: 20 * time.Second}

func fetch(ctx context.Context, u string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Ksiazkomat/1.0")
	res, err := web.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, "", fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit))
	return raw, res.Header.Get("Content-Type"), err
}

func getJSON(ctx context.Context, u string, v any) error {
	raw, _, err := fetch(ctx, u, 40<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

type bnPage struct {
	NextPage string `json:"nextPage"`
	Bibs     []struct {
		Kind string `json:"kind"`
		Marc struct {
			Fields []map[string]any `json:"fields"`
		} `json:"marc"`
	} `json:"bibs"`
}

func (p bnPage) books(onlyPolish bool) []core.Book {
	var out []core.Book
	for _, r := range p.Bibs {
		if b, ok := core.FromMARC(core.FromJSON(r.Marc.Fields)); ok && (!onlyPolish || b.Lang == "pol") {
			b.Pop = 1
			out = append(out, b)
		}
	}
	return out
}

func searchBN(ctx context.Context, q string) ([]core.Book, error) {
	// API wymaga pełnych słów i nie ma wspólnego pola, więc pytamy osobno o tytuł i o autora.
	var out []core.Book
	var firstErr error
	for _, f := range []string{"title", "author"} {
		var p bnPage
		err := getJSON(ctx, bnURL+url.Values{f: {q}, "kind": {"książka"}, "limit": {"40"}}.Encode(), &p)
		if err != nil {
			firstErr = err
			continue
		}
		out = append(out, p.books(false)...)
	}
	return out, firstErr
}

func searchApple(ctx context.Context, q string) ([]core.Book, error) {
	var r struct {
		Results []struct {
			TrackName, ArtistName, ReleaseDate, ArtworkUrl100 string
			Genres                                            []string
		}
	}
	err := getJSON(ctx, appleURL+url.Values{"media": {"ebook"}, "country": {"pl"}, "limit": {"25"}, "term": {q}}.Encode(), &r)
	var out []core.Book
	for _, x := range r.Results {
		b := core.Book{Title: x.TrackName, Author: x.ArtistName, Genre: core.MapGenre(x.Genres), Pop: 1,
			Cover: strings.Replace(x.ArtworkUrl100, "100x100bb", "600x600bb", 1)}
		if len(x.ReleaseDate) >= 4 {
			fmt.Sscanf(x.ReleaseDate[:4], "%d", &b.Year)
		}
		out = append(out, b)
	}
	return out, err
}

func searchOL(ctx context.Context, q string) ([]core.Book, error) {
	toks := strings.Fields(core.Fold(q))
	if n := len(toks); n > 0 && len(toks[n-1]) > 2 {
		toks[n-1] += "*"
	}
	var r struct {
		Docs []struct {
			Title   string   `json:"title"`
			Authors []string `json:"author_name"`
			Cover   int      `json:"cover_i"`
			Pages   int      `json:"number_of_pages_median"`
			Year    int      `json:"first_publish_year"`
			Subject []string `json:"subject"`
			ISBN    []string `json:"isbn"`
			// Wydanie najlepiej pasujące do zapytania, zwykle to z polskim tytułem.
			Editions struct {
				Docs []struct {
					Title string `json:"title"`
					Cover int    `json:"cover_i"`
				} `json:"docs"`
			} `json:"editions"`
		} `json:"docs"`
	}
	err := getJSON(ctx, olURL+url.Values{"q": {strings.Join(toks, " ")}, "limit": {"20"}, "lang": {"pl"},
		"fields": {"title,author_name,cover_i,number_of_pages_median,first_publish_year,subject,isbn,editions,editions.title,editions.cover_i"}}.Encode(), &r)
	var out []core.Book
	for _, d := range r.Docs {
		b := core.Book{Title: d.Title, Pages: d.Pages, Year: d.Year, Genre: core.MapGenre(d.Subject), Pop: 1}
		if len(d.Editions.Docs) > 0 {
			e := d.Editions.Docs[0]
			if e.Title != "" {
				b.Title = e.Title
			}
			if e.Cover > 0 {
				d.Cover = e.Cover
			}
		}
		if len(d.Authors) > 0 {
			b.Author = d.Authors[0]
		}
		if len(d.ISBN) > 0 {
			b.ISBN = d.ISBN[0]
		}
		if d.Cover > 0 {
			b.Cover = fmt.Sprintf("%sid/%d-L.jpg", olCover, d.Cover)
		}
		out = append(out, b)
	}
	return out, err
}

// matches sprawdza, czy wynik z internetu naprawdę zawiera wpisane słowa.
func matches(b core.Book, q string) bool {
	row := " " + core.Fold(b.Title+" "+b.Author)
	for _, t := range strings.Fields(core.Fold(q)) {
		if !strings.Contains(row, " "+t) {
			return false
		}
	}
	return true
}

// complete zamienia początki słów na całe słowa z najlepszej podpowiedzi ("mróz urw" na "mróz urwisko"),
// bo katalog biblioteki i sklep nie rozumieją urwanych słów.
func complete(q string, best []core.Book) string {
	if len(best) == 0 {
		return q
	}
	words := strings.Fields(best[0].Title + " " + best[0].Author)
	var out []string
	for _, t := range strings.Fields(core.Fold(q)) {
		full := t
		for _, w := range words {
			if strings.HasPrefix(core.Fold(w), t) {
				full = strings.Trim(w, `.,:;!?"„”()`)
				break
			}
		}
		out = append(out, full)
	}
	return strings.Join(out, " ")
}

type liveResult struct {
	Books  []core.Book `json:"books"`
	Failed int         `json:"failed"` // ile źródeł nie odpowiedziało
	Total  int         `json:"total"`
}

func (a *App) searchLive(ctx context.Context, q string) liveResult {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	srcs := []func(context.Context, string) ([]core.Book, error){searchBN, searchApple, searchOL}
	res := make([][]core.Book, len(srcs))
	errs := make([]error, len(srcs))
	full := complete(q, a.idx.Search(q, 1, time.Now().Year()))
	var wg sync.WaitGroup
	for i, f := range srcs {
		term := full
		if i == 2 { // Open Library przyjmuje początki słów
			term = q
		}
		wg.Go(func() { res[i], errs[i] = f(ctx, term) })
	}
	wg.Wait()
	out := liveResult{Books: []core.Book{}, Total: len(srcs)}
	seen := map[string]int{}
	for i, bs := range res {
		if errs[i] != nil {
			out.Failed++
		}
		for _, b := range bs {
			if b.Title == "" || !matches(b, q) {
				continue
			}
			k := core.Key(b.Title, b.Author)
			if j, ok := seen[k]; ok {
				if out.Books[j].Cover == "" {
					out.Books[j].Cover = b.Cover
				}
				core.Merge(&out.Books[j], b)
				continue
			}
			if len(out.Books) < 30 {
				seen[k] = len(out.Books)
				out.Books = append(out.Books, b)
			}
		}
	}
	for i := range out.Books {
		b := &out.Books[i]
		if f, ok := a.idx.Find(b.Title, b.Author); ok {
			// Gatunek z biblioteki jest dokładniejszy niż dział w sklepie z e-bookami.
			if !core.Vague(f.Genre) {
				b.Genre = f.Genre
			}
			core.Merge(b, f)
		}
	}
	return out
}

// ---- nowości z Biblioteki Narodowej ----

type newsFile struct {
	Synced time.Time   `json:"synced"`
	Books  []core.Book `json:"books"`
}

func (a *App) loadNews() newsFile {
	var n newsFile
	if raw, err := os.ReadFile(filepath.Join(a.dir, "nowosci.json")); err == nil {
		json.Unmarshal(raw, &n)
	}
	for i := range n.Books {
		n.Books[i].Pop = 1
	}
	return n
}

// syncNews dopisuje książki skatalogowane od ostatniego pobrania (z trzydniowym zapasem).
func (a *App) syncNews(ctx context.Context, since time.Time) error {
	start := time.Now().UTC()
	from := since.AddDate(0, 0, -3)
	const f = "2006-01-02T15:04:05Z"
	u := bnURL + url.Values{"kind": {"książka"}, "language": {"polski"}, "limit": {"100"},
		"createdDate": {from.UTC().Format(f) + "," + start.Format(f)}}.Encode()
	for page := 0; u != "" && page < 2000; page++ {
		var p bnPage
		if err := getJSON(ctx, u, &p); err != nil {
			return err
		}
		a.idx.Add(p.books(true))
		if len(p.Bibs) < 100 || !strings.HasPrefix(p.NextPage, bnURL) {
			break
		}
		u = p.NextPage
		time.Sleep(150 * time.Millisecond)
	}
	raw, err := json.Marshal(newsFile{start, a.idx.Extra()})
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(a.dir, "nowosci.json"), raw)
}

// ---- okładki ----

func coverHostOK(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" {
		return false
	}
	h := p.Hostname()
	return h == "covers.openlibrary.org" || h == "e-isbn.pl" || h == "books.google.com" || strings.HasSuffix(h, ".mzstatic.com")
}

func imageExt(raw []byte) string {
	switch http.DetectContentType(raw) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	return ""
}

var errNoCover = errors.New("brak okładki")

func (a *App) downloadCover(ctx context.Context, u string) ([]byte, error) {
	if !coverHostOK(u) {
		return nil, errNoCover
	}
	raw, _, err := fetch(ctx, u, 8<<20)
	if err != nil {
		return nil, err
	}
	if len(raw) < 1500 || imageExt(raw) == "" {
		return nil, errNoCover
	}
	return raw, nil
}

var reThumb = regexp.MustCompile(`"thumbnail_url":"([^"]+)"`)

func googleCover(ctx context.Context, isbn string) string {
	raw, _, err := fetch(ctx, googleURL+url.Values{"bibkeys": {"ISBN:" + isbn}, "jscmd": {"viewapi"}}.Encode(), 1<<20)
	if err != nil {
		return ""
	}
	m := reThumb.FindSubmatch(raw)
	if m == nil {
		return ""
	}
	u := string(bytes.ReplaceAll(m[1], []byte(`\u0026`), []byte("&")))
	u = strings.Replace(u, "http://", "https://", 1)
	return strings.Replace(strings.Replace(u, "zoom=5", "zoom=1", 1), "&edge=curl", "", 1)
}

var (
	reOnixCover = regexp.MustCompile(`<ResourceLink>(https://e-isbn\.pl/IsbnWeb/record/show_cover\.(?:jpg|jpeg|png)\?picture_id=\d+)`)
	reVolume    = regexp.MustCompile(`(?i)[.,:]?\s+(?:cz|t|tom|część)\.?\s*[\dIVX/-]+\.?$`)
)

// eisbnCover pyta krajowy rejestr ISBN (otwarte dane Biblioteki Narodowej); okładki dodają tam sami wydawcy.
func eisbnCover(ctx context.Context, isbn string) string {
	if len(isbn) != 13 {
		return ""
	}
	raw, _, err := fetch(ctx, "https://e-isbn.pl/IsbnWeb/api.xml?isbn="+url.QueryEscape(isbn), 1<<20)
	// Przy nieznanym numerze serwis potrafi zwrócić inne książki, więc sprawdzamy, czy to ta.
	if err != nil || !bytes.Contains(raw, []byte("<IDValue>"+isbn+"</IDValue>")) || bytes.Count(raw, []byte("<Product ")) != 1 {
		return ""
	}
	if m := reOnixCover.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

// olOtherEdition szuka książki, której dowolne wydanie nosi ten polski tytuł. Zwraca okładkę dzieła,
// czasem z wydania zagranicznego: to nadal ta sama książka.
func olOtherEdition(ctx context.Context, title, author string) string {
	t, a := core.Fold(title), strings.Fields(core.Fold(author))
	if t == "" || len(a) == 0 {
		return ""
	}
	var r struct {
		Found int `json:"numFound"`
		Docs  []struct {
			Authors []string `json:"author_name"`
			Cover   int      `json:"cover_i"`
		} `json:"docs"`
	}
	q := fmt.Sprintf(`alternative_title:"%s" AND author:"%s"`, t, a[len(a)-1])
	if getJSON(ctx, olURL+url.Values{"q": {q}, "limit": {"5"}, "fields": {"author_name,cover_i"}}.Encode(), &r) != nil {
		return ""
	}
	// Jedno krótkie słowo może być częścią innego tytułu tego autora, więc wtedy wymagamy jednoznacznego wyniku.
	if r.Found > 1 && !strings.Contains(t, " ") {
		return ""
	}
	for _, d := range r.Docs {
		if d.Cover > 0 && slices.ContainsFunc(d.Authors, func(x string) bool { return core.Key("", x) == core.Key("", author) }) {
			return fmt.Sprintf("%sid/%d-L.jpg", olCover, d.Cover)
		}
	}
	return ""
}

// sameBook porównuje luźniej niż Key: sklepy dopisują do tytułu serię lub tom.
func sameBook(aT, aA, bT, bA string) bool {
	last := func(s string) string { return core.Key("", s) }
	if last(aA) != last(bA) {
		return false
	}
	x, y := core.Fold(aT), core.Fold(bT)
	return x == y || strings.HasPrefix(x+" ", y+" ") || strings.HasPrefix(y+" ", x+" ") || strings.HasSuffix(" "+x, " "+y) || strings.HasSuffix(" "+y, " "+x)
}

// findCover próbuje kolejno: wskazany adres, okładki po ISBN, okładki po tytule i autorze.
func (a *App) findCover(ctx context.Context, hint, isbn, title, author string) ([]byte, error) {
	try := func(u string) []byte {
		if u == "" {
			return nil
		}
		raw, _ := a.downloadCover(ctx, u)
		return raw
	}
	if raw := try(hint); raw != nil {
		return raw, nil
	}
	if isbn != "" {
		if raw := try(olCover + "isbn/" + url.PathEscape(isbn) + "-L.jpg?default=false"); raw != nil {
			return raw, nil
		}
		if raw := try(googleCover(ctx, isbn)); raw != nil {
			return raw, nil
		}
	}
	if title == "" {
		return nil, errNoCover
	}
	var netErr error
	byTitle := func(title string) []byte {
		for _, f := range []func(context.Context, string) ([]core.Book, error){searchApple, searchOL} {
			bs, err := f(ctx, title+" "+author)
			if err != nil {
				netErr = err
			}
			// Najpierw dokładnie ten tytuł, dopiero potem tytuły z dopisaną serią.
			for _, exact := range []bool{true, false} {
				for _, b := range bs {
					if b.Cover != "" && (core.Fold(b.Title) == core.Fold(title)) == exact && sameBook(title, author, b.Title, b.Author) {
						if raw := try(b.Cover); raw != nil {
							return raw
						}
					}
				}
			}
		}
		return nil
	}
	if raw := byTitle(title); raw != nil {
		return raw, nil
	}
	if raw := try(eisbnCover(ctx, isbn)); raw != nil {
		return raw, nil
	}
	if raw := try(olOtherEdition(ctx, title, author)); raw != nil {
		return raw, nil
	}
	// Dawne wydania dzielone na tomy: okładka całości jest lepsza niż żadna.
	if whole := reVolume.ReplaceAllString(title, ""); whole != title && len(whole) > 3 {
		if raw := byTitle(whole); raw != nil {
			return raw, nil
		}
	}
	if netErr != nil {
		return nil, netErr
	}
	return nil, errNoCover
}
