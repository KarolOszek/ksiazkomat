package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ksiazkomat/core"
)

var errNotXLSX = errors.New("Nie umiem odczytać tego pliku. Wybierz arkusz Excela z końcówką .xlsx.")

type xlText struct {
	T string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (x xlText) String() string {
	s := x.T
	for _, r := range x.R {
		s += r.T
	}
	return s
}

type xlRow struct {
	N     int
	Cells map[int]string // numer kolumny od 0
}

// readXLSX zwraca wiersze wszystkich kart, w kolejności z arkusza.
func readXLSX(raw []byte) ([][]xlRow, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, errNotXLSX
	}
	read := func(name string, v any) error {
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return xml.NewDecoder(io.LimitReader(f, 64<<20)).Decode(v)
	}
	var wb struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if read("xl/workbook.xml", &wb) != nil || read("xl/_rels/workbook.xml.rels", &rels) != nil {
		return nil, errNotXLSX
	}
	var shared struct {
		SI []xlText `xml:"si"`
	}
	read("xl/sharedStrings.xml", &shared) // arkusz bez tekstów nie ma tego pliku

	var out [][]xlRow
	for _, s := range wb.Sheets {
		target := ""
		for _, r := range rels.R {
			if r.ID == s.RID {
				target = r.Target
			}
		}
		if strings.HasPrefix(target, "/") {
			target = target[1:]
		} else {
			target = path.Join("xl", target)
		}
		var sheet struct {
			Rows []struct {
				R int `xml:"r,attr"`
				C []struct {
					R  string `xml:"r,attr"`
					T  string `xml:"t,attr"`
					V  string `xml:"v"`
					IS xlText `xml:"is"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if read(target, &sheet) != nil {
			continue
		}
		var rows []xlRow
		for i, r := range sheet.Rows {
			row := xlRow{N: max(r.R, i+1), Cells: map[int]string{}}
			col := -1
			for _, c := range r.C {
				n := 0
				for _, ch := range c.R {
					if ch < 'A' || ch > 'Z' || n > 16384 {
						break
					}
					n = n*26 + int(ch-'A'+1)
				}
				if n > 0 {
					col = n - 1
				} else {
					col++
				}
				v := c.V
				switch c.T {
				case "s":
					if k, err := strconv.Atoi(v); err == nil && k >= 0 && k < len(shared.SI) {
						v = shared.SI[k].String()
					}
				case "inlineStr":
					v = c.IS.String()
				}
				if v = strings.TrimSpace(v); v != "" {
					row.Cells[col] = v
				}
			}
			rows = append(rows, row)
		}
		out = append(out, rows)
	}
	return out, nil
}

var monthPrefix = []string{"sty", "lut", "mar", "kwi", "maj", "cze", "lip", "sie", "wrz", "paz", "lis", "gru"}

var reYear = regexp.MustCompile(`\b(19|20)\d\d\b`)

// cellDate rozumie prawdziwą datę Excela, „2026-01-15”, „styczeń”, „styczeń 2025” i numer miesiąca.
func cellDate(v string, year int) (date string, noDay, ok bool) {
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		if f >= 20000 && f < 80000 {
			return time.Date(1899, 12, 30+int(f), 0, 0, 0, 0, time.UTC).Format("2006-01-02"), false, true
		}
		if f >= 1 && f <= 12 && f == math.Trunc(f) {
			return time.Date(year, time.Month(f), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true, true
		}
		return "", false, false
	}
	for _, layout := range []string{"2006-01-02", "02.01.2006", "2.01.2006"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format("2006-01-02"), false, true
		}
	}
	f := core.Fold(v)
	for i, p := range monthPrefix {
		if strings.HasPrefix(f, p) {
			if y, err := strconv.Atoi(reYear.FindString(f)); err == nil {
				year = y
			}
			return time.Date(year, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true, true
		}
	}
	return "", false, false
}

func cellInt(v string) int {
	f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
	if err != nil || f < 0 || f > 1e6 {
		return 0
	}
	return int(math.Round(f))
}

var headers = map[string]string{
	"autor": "author", "tytul": "title", "seria": "series", "tom": "volume", "rok wydania": "year",
	"stron": "pages", "strony": "pages", "liczba stron": "pages", "ilosc stron": "pages",
	"miesiac": "date", "data przeczytania": "date", "data": "date",
	"gatunek": "genre", "ocena": "rating", "notatka": "note", "isbn": "isbn",
}

type skippedRow struct {
	Row int    `json:"row"`
	Why string `json:"why"`
}

// parseList wyciąga książki z pierwszej karty, która ma nagłówek „tytuł”. Wiersze z samymi sumami pomija po cichu.
func parseList(sheets [][]xlRow, year int, today string) ([]ReadBook, []skippedRow, error) {
	for _, rows := range sheets {
		for h := 0; h < len(rows) && h < 15; h++ {
			col := map[string]int{}
			for i, v := range rows[h].Cells {
				if k, ok := headers[core.Fold(v)]; ok {
					col[k] = i
				}
			}
			if _, ok := col["title"]; !ok {
				continue
			}
			if _, ok := col["date"]; !ok {
				return nil, nil, errors.New("W arkuszu brakuje kolumny „miesiąc”.")
			}
			var books []ReadBook
			skipped := []skippedRow{}
			last := "" // pusty miesiąc bierzemy z wiersza wyżej, do najbliższej przerwy lub sumy
			for _, r := range rows[h+1:] {
				get := func(k string) string {
					if i, ok := col[k]; ok {
						return r.Cells[i]
					}
					return ""
				}
				b := ReadBook{Title: get("title"), Author: get("author"), Series: get("series"), Volume: get("volume"),
					Year: cellInt(get("year")), Pages: cellInt(get("pages")), Genre: get("genre"), Rating: cellInt(get("rating")),
					Note: get("note"), ISBN: get("isbn")}
				if b.Title == "" {
					last = ""
					if b.Author != "" {
						skipped = append(skipped, skippedRow{r.N, b.Author + ": brak tytułu"})
					}
					continue
				}
				v := get("date")
				if v == "" {
					v = last
				}
				last = v
				var ok bool
				if b.Date, b.NoDay, ok = cellDate(v, year); !ok {
					skipped = append(skipped, skippedRow{r.N, b.Title + ": nie wiem, z którego miesiąca"})
					continue
				}
				if b.Date > today {
					skipped = append(skipped, skippedRow{r.N, b.Title + ": miesiąc z przyszłości"})
					continue
				}
				if b.Pages > 20000 {
					b.Pages = 0
				}
				b.Rating = min(5, b.Rating)
				books = append(books, b)
			}
			return books, skipped, nil
		}
	}
	return nil, nil, errors.New("Nie widzę w arkuszu nagłówków. W pierwszym wierszu powinny być między innymi „autor”, „tytuł” i „miesiąc”.")
}

// newOnes odrzuca książki, które już są na liście pod tym samym miesiącem.
func newOnes(have, in []ReadBook) []ReadBook {
	key := func(b ReadBook) string { return core.Key(b.Title, b.Author) + "|" + b.Date[:7] }
	count := map[string]int{}
	for _, b := range have {
		count[key(b)]++
	}
	out := []ReadBook{}
	for _, b := range in {
		if k := key(b); count[k] > 0 {
			count[k]--
		} else {
			out = append(out, b)
		}
	}
	return out
}

// guessGenre szuka tytułu w bazie programu, bo w arkuszu gatunku nie ma.
func (a *App) guessGenre(b ReadBook) string {
	// „Seria. Tytuł” i „Tytuł. Podtytuł” baza często zna tylko z jednym z tych członów.
	titles := []string{b.Title}
	if first, rest, ok := strings.Cut(b.Title, ". "); ok {
		titles = append(titles, rest, first)
	}
	for _, title := range titles {
		b.Title = title
		for _, x := range a.idx.Search(title+" "+b.Author, 30, time.Now().Year()) {
			if x.Genre != "" && x.Genre != "Inne" && sameBook(b.Title, b.Author, x.Title, x.Author) {
				return x.Genre
			}
		}
	}
	return "Inne"
}

// importList: ?dry=1 tylko pokazuje, co zostałoby dodane.
func (a *App) importList(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
	if err != nil {
		fail(w, errNotXLSX)
		return
	}
	sheets, err := readXLSX(raw)
	if err != nil {
		fail(w, err)
		return
	}
	now := time.Now()
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	if year < 1900 || year > now.Year() {
		year = now.Year()
	}
	found, skipped, err := parseList(sheets, year, now.Format("2006-01-02"))
	if err != nil {
		fail(w, err)
		return
	}
	fresh := newOnes(a.snapshot().Books, found)
	months, pages := [12]int{}, 0
	for _, b := range fresh {
		m, _ := strconv.Atoi(b.Date[5:7])
		months[m-1]++
		pages += b.Pages
	}
	res := map[string]any{"found": len(found), "new": len(fresh), "pages": pages, "months": months, "skipped": skipped}
	if r.URL.Query().Get("dry") != "" || len(fresh) == 0 {
		reply(w, res)
		return
	}
	a.mu.Lock()
	ready := a.ready
	a.mu.Unlock()
	if !ready {
		fail(w, errors.New("Program jeszcze wczytuje bazę tytułów. Spróbuj za kilka sekund."))
		return
	}
	for i := range fresh {
		if fresh[i].Genre == "" {
			fresh[i].Genre = a.guessGenre(fresh[i])
		}
	}
	os.WriteFile(filepath.Join(a.dir, "przed-wczytaniem-excela.json"), a.store.JSON(), 0o644)
	ids := []string{}
	err = a.store.update(func(l *Library) error {
		added := now.UnixMilli()
		for i, b := range newOnes(l.Books, fresh) {
			b.ID, b.Added = a.store.newID(), added+int64(i)
			ids = append(ids, b.ID)
			l.Books = append(l.Books, b)
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	a.retryCovers()
	res["ids"] = ids
	reply(w, res)
}

// undoImport zdejmuje naraz wszystko, co dodało jedno wczytanie.
func (a *App) undoImport(w http.ResponseWriter, r *http.Request) {
	var ids []string
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&ids); err != nil {
		fail(w, err)
		return
	}
	err := a.store.update(func(l *Library) error {
		l.Books = slices.DeleteFunc(l.Books, func(b ReadBook) bool { return slices.Contains(ids, b.ID) })
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	a.library(w)
}
