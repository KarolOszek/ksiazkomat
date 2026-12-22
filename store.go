package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

// ReadBook to jedna przeczytana książka na liście użytkownika.
type ReadBook struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Genre  string `json:"genre"`
	Pages  int    `json:"pages"`
	Year   int    `json:"year,omitempty"`
	ISBN   string `json:"isbn,omitempty"`
	Series string `json:"series,omitempty"`
	Volume string `json:"volume,omitempty"` // tom w serii
	Date   string `json:"date"`             // RRRR-MM-DD
	NoDay  bool   `json:"noDay,omitempty"`  // znany tylko miesiąc; Date ma wtedy dzień 01
	Rating int    `json:"rating,omitempty"`
	Note   string `json:"note,omitempty"`
	Cover  string `json:"cover,omitempty"` // nazwa pliku w folderze okładek
	Added  int64  `json:"added"`
}

type Library struct {
	Books    []ReadBook     `json:"books"`
	Want     []ReadBook     `json:"want"` // do przeczytania, bez daty
	Goals    map[string]int `json:"goals"`
	TextSize int            `json:"textSize"`
}

type Store struct {
	mu   sync.Mutex
	dir  string
	lib  Library
	last int64
}

func validBook(b *ReadBook) error {
	if _, err := time.Parse("2006-01-02", b.Date); err != nil {
		return errors.New("Podaj poprawną datę.")
	}
	if b.NoDay {
		b.Date = b.Date[:8] + "01"
	}
	return validWant(b)
}

// validWant sprawdza książkę bez daty przeczytania.
func validWant(b *ReadBook) error {
	if b.Title == "" {
		return errors.New("Wpisz tytuł książki.")
	}
	if b.Pages < 0 || b.Pages > 20000 {
		return errors.New("Liczba stron musi być od 0 do 20000.")
	}
	b.Rating = max(0, min(5, b.Rating))
	return nil
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	s.lib.Goals = map[string]int{}
	if err := os.MkdirAll(filepath.Join(dir, "okladki"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "kopie"), 0o755); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.lib); err != nil {
		// Nigdy nie nadpisujemy uszkodzonego pliku: odkładamy go i bierzemy ostatnią dobrą kopię.
		os.Rename(s.path(), s.path()+".uszkodzony-"+time.Now().Format("20060102-150405"))
		s.lib = Library{Goals: map[string]int{}}
		copies, _ := filepath.Glob(filepath.Join(dir, "kopie", "*.json"))
		sort.Sort(sort.Reverse(sort.StringSlice(copies)))
		for _, c := range copies {
			var l Library
			if raw, err := os.ReadFile(c); err == nil && json.Unmarshal(raw, &l) == nil {
				s.lib = l
				break
			}
		}
	}
	if s.lib.Goals == nil {
		s.lib.Goals = map[string]int{}
	}
	return s, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "ksiazki.json") }

func writeAtomic(path string, raw []byte) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// save zapisuje bibliotekę i jedną kopię na dzień (zostaje 30 ostatnich).
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.lib, "", " ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.path(), raw); err != nil {
		return err
	}
	kopie := filepath.Join(s.dir, "kopie")
	os.WriteFile(filepath.Join(kopie, time.Now().Format("2006-01-02")+".json"), raw, 0o644)
	old, _ := filepath.Glob(filepath.Join(kopie, "*.json"))
	sort.Strings(old)
	for len(old) > 30 {
		os.Remove(old[0])
		old = old[1:]
	}
	return nil
}

// update wykonuje zmianę i zapisuje; gdy zapis się nie uda, cofa zmianę w pamięci.
func (s *Store) update(fn func(l *Library) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, _ := json.Marshal(s.lib)
	err := fn(&s.lib)
	if err == nil {
		if err = s.save(); err != nil {
			err = fmt.Errorf("Nie udało się zapisać na dysku: %w", err)
		}
	}
	if err != nil {
		s.lib = Library{}
		json.Unmarshal(before, &s.lib)
	}
	return err
}

func (s *Store) newID() string {
	s.last = max(s.last+1, time.Now().UnixMicro())
	return fmt.Sprintf("k%d", s.last)
}

func (s *Store) JSON() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.lib
	if l.Books == nil {
		l.Books = []ReadBook{}
	}
	if l.Want == nil {
		l.Want = []ReadBook{}
	}
	raw, _ := json.Marshal(l)
	return raw
}

func (l *Library) find(id string) *ReadBook {
	for i := range l.Books {
		if l.Books[i].ID == id {
			return &l.Books[i]
		}
	}
	return l.findWant(id)
}

func (l *Library) findWant(id string) *ReadBook {
	for i := range l.Want {
		if l.Want[i].ID == id {
			return &l.Want[i]
		}
	}
	return nil
}

// take wyjmuje książkę z podanej listy.
func take(list *[]ReadBook, id string) (ReadBook, bool) {
	for i, b := range *list {
		if b.ID == id {
			*list = slices.Delete(*list, i, i+1)
			return b, true
		}
	}
	return ReadBook{}, false
}
