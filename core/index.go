package core

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Index trzyma tytuły w dwóch zwartych blokach pamięci: do wyświetlania i do szukania.
type Index struct {
	mu    sync.RWMutex
	rows  []byte   // wiersze TSV
	fold  []byte   // "\n tytuł \x01 autor "
	rowAt []uint32 // początek wiersza w rows
	folAt []uint32 // początek wiersza w fold
	extra []extraRow
	byKey map[string]int
}

type extraRow struct {
	b    Book
	fold string
}

// Merge łączy dwa wydania tej samej książki w jeden wpis.
func Merge(a *Book, b Book) {
	a.Pop += b.Pop
	newer := b.Year > a.Year && b.Year < 2100
	if a.Pages == 0 || (newer && b.Pages > 0) {
		a.Pages = b.Pages
	}
	if a.ISBN == "" || (newer && b.ISBN != "") {
		a.ISBN = b.ISBN
	}
	if newer {
		a.Year = b.Year
	}
	if a.Author == "" {
		a.Author = b.Author
	}
	if Vague(a.Genre) && !Vague(b.Genre) || a.Genre == "Inne" {
		a.Genre = b.Genre
	}
}

// WriteRow zapisuje książkę jako wiersz indeksu.
func WriteRow(w io.Writer, b Book) {
	fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%s\t%d\n", b.Title, b.Author, GenreIndex(b.Genre), b.Pages, b.Year, b.ISBN, b.Pop)
}

func parseRow(line []byte) Book {
	p := strings.Split(string(line), "\t")
	if len(p) < 7 {
		return Book{}
	}
	g, _ := strconv.Atoi(p[2])
	b := Book{Title: p[0], Author: p[1], ISBN: p[5]}
	if g >= 0 && g < len(Genres) {
		b.Genre = Genres[g]
	}
	b.Pages, _ = strconv.Atoi(p[3])
	b.Year, _ = strconv.Atoi(p[4])
	b.Pop, _ = strconv.Atoi(p[6])
	return b
}

// Load wczytuje indeks posortowany od najpopularniejszych.
func (x *Index) Load(r io.Reader) error {
	var rows, fold bytes.Buffer
	var rowAt, folAt []uint32
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Bytes()
		i := bytes.IndexByte(l, '\t')
		if i < 0 {
			continue
		}
		j := bytes.IndexByte(l[i+1:], '\t')
		if j < 0 {
			continue
		}
		rowAt = append(rowAt, uint32(rows.Len()))
		folAt = append(folAt, uint32(fold.Len()))
		rows.Write(l)
		rows.WriteByte('\n')
		fold.WriteString(foldRow(string(l[:i]), string(l[i+1:i+1+j])))
	}
	x.mu.Lock()
	x.rows, x.fold, x.rowAt, x.folAt = bytes.Clone(rows.Bytes()), bytes.Clone(fold.Bytes()), rowAt, folAt
	x.mu.Unlock()
	return sc.Err()
}

func foldRow(title, author string) string {
	return "\n " + Fold(title) + " \x01 " + Fold(author) + " "
}

// Add dokłada nowości pobrane z internetu.
func (x *Index) Add(bs []Book) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.byKey == nil {
		x.byKey = map[string]int{}
	}
	for _, b := range bs {
		k := Key(b.Title, b.Author)
		if i, ok := x.byKey[k]; ok {
			Merge(&x.extra[i].b, b)
			continue
		}
		x.byKey[k] = len(x.extra)
		x.extra = append(x.extra, extraRow{b, foldRow(b.Title, b.Author)})
	}
}

// Extra zwraca pobrane nowości do zapisania na dysku.
func (x *Index) Extra() []Book {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]Book, len(x.extra))
	for i, e := range x.extra {
		out[i] = e.b
	}
	return out
}

func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.rowAt) + len(x.extra)
}

func (x *Index) row(i int) Book {
	s := x.rows[x.rowAt[i]:]
	return parseRow(s[:bytes.IndexByte(s, '\n')])
}

type hit struct {
	b     Book
	score int
}

func score(row string, toks []string, phrase string, b Book, thisYear int) int {
	title, _, _ := strings.Cut(row, "\x01")
	title = strings.TrimSpace(title)
	s := 0
	inTitle, whole := 0, 0
	for _, t := range toks {
		if strings.Contains(" "+title, " "+t) {
			inTitle++
		}
		if strings.Contains(row, " "+t+" ") {
			whole++
		}
	}
	switch {
	case title == phrase:
		s += 60
	case strings.HasPrefix(title, phrase):
		s += 45
	case inTitle == len(toks):
		s += 15
	case inTitle == 0: // samo nazwisko autora
		s += 35
	default: // tytuł razem z autorem
		s += 30
	}
	s += 6 * whole
	// Wpisane dokładnie nazwisko albo imię i nazwisko: najpierw książki tej osoby.
	if _, author, _ := strings.Cut(row, "\x01"); author != "" {
		if author = strings.TrimSpace(author); author == phrase || strings.HasSuffix(author, " "+phrase) {
			s += 20
		}
	}
	// Popularność: liczba wydań w katalogu, w skali logarytmicznej.
	for p := b.Pop; p > 1; p /= 2 {
		s += 8
	}
	if b.Year >= thisYear-2 {
		s += 8
	}
	if b.Year >= thisYear {
		s += 6
	}
	if b.Pages == 0 {
		s -= 12
	}
	if b.Author == "" {
		s -= 10
	}
	if b.Genre == "Podręczniki i nauka" || b.Genre == "Inne" {
		s -= 8
	}
	return s
}

// Search szuka po początkach słów, w dowolnej kolejności, bez względu na ogonki.
func (x *Index) Search(q string, limit, thisYear int) []Book {
	phrase := Fold(q)
	toks := strings.Fields(phrase)
	if len(toks) == 0 || len(phrase) < 2 {
		return nil
	}
	pats := make([]string, len(toks))
	long := 0
	for i, t := range toks {
		pats[i] = " " + t
		if len(t) > len(toks[long]) {
			long = i
		}
	}
	match := func(row string) bool {
		for _, p := range pats {
			if !strings.Contains(row, p) {
				return false
			}
		}
		return true
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	var hits []hit
	for i := len(x.extra) - 1; i >= 0; i-- {
		if e := &x.extra[i]; match(e.fold) {
			hits = append(hits, hit{e.b, score(e.fold, toks, phrase, e.b, thisYear)})
		}
	}
	pat := []byte(pats[long])
	// Indeks jest posortowany od najpopularniejszych, więc po tylu trafieniach reszta nie zmieni czołówki.
	const enough = 1500
	n := 0
	for pos := 0; pos < len(x.fold) && n < enough; {
		k := bytes.Index(x.fold[pos:], pat)
		if k < 0 {
			break
		}
		at := uint32(pos + k)
		i := sort.Search(len(x.folAt), func(i int) bool { return x.folAt[i] > at }) - 1
		end := len(x.fold)
		if i+1 < len(x.folAt) {
			end = int(x.folAt[i+1])
		}
		row := string(x.fold[x.folAt[i]:end])
		if match(row) {
			b := x.row(i)
			hits = append(hits, hit{b, score(row, toks, phrase, b, thisYear)})
			n++
		}
		pos = end
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	seen := map[string]int{}
	var out []Book
	for _, h := range hits {
		k := Key(h.b.Title, h.b.Author)
		if i, ok := seen[k]; ok {
			Merge(&out[i], h.b)
			continue
		}
		if len(out) >= limit {
			break
		}
		seen[k] = len(out)
		out = append(out, h.b)
	}
	return out
}

// Find szuka dokładnie tej książki, żeby uzupełnić brakujące strony i gatunek.
func (x *Index) Find(title, author string) (Book, bool) {
	k := Key(title, author)
	for _, b := range x.Search(title+" "+author, 20, 0) {
		if Key(b.Title, b.Author) == k {
			return b, true
		}
	}
	return Book{}, false
}
