package main

import (
	"os"
	"strings"
	"testing"

	"ksiazkomat/core"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v1.10.0", "1.9.9", true}, {"v1.0.0", "1.0.0", false}, {"v0.9.0", "1.0.0", false}, {"beta", "1.0.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestPages(t *testing.T) {
	for s, want := range map[string]int{"431, [1] strona ;": 431, "XIV, 399 stron. ;": 399, "2 t. w 1 wol. (615 s.) :": 615,
		"[24] s. :": 24, "156, [4] s. ;": 156, "317, [3] s., [4] s. tabl :": 317, "107, [2] s., [1] k. tabl. :": 107, "3 płyty": 0} {
		if g := core.ParsePages(s); g != want {
			t.Errorf("%q: %d, chcę %d", s, g, want)
		}
	}
}

func TestGenre(t *testing.T) {
	for want, raw := range map[string][]string{"Fantasy": {"Powieść", "Fantasy"}, "Kryminał": {"Novels", "Kryminał", "Powieść"},
		"Powieść": {"Powieść polska"}, "Powieść obyczajowa": {"Powieść obyczajowa"}, "Dla dzieci": {"Literatura dziecięca polska"}} {
		if g := core.MapGenre(raw); g != want {
			t.Errorf("%v: %s", raw, g)
		}
	}
}

func TestSearch(t *testing.T) {
	var x core.Index
	x.Load(strings.NewReader("Ostatnie życzenie\tAndrzej Sapkowski\t7\t332\t2014\t\t30\nLalka\tBolesław Prus\t1\t812\t2020\t\t90\nŻywa lalka\tMary Engels\t9\t188\t1993\t\t1\n"))
	for q, want := range map[string]string{"zycz": "Ostatnie życzenie", "sapkow ost": "Ostatnie życzenie", "lal": "Lalka", "PRUS": "Lalka", "żywa": "Żywa lalka"} {
		if r := x.Search(q, 5, 2026); len(r) == 0 || r[0].Title != want {
			t.Errorf("%s: %v", q, r)
		}
	}
	if r := x.Search("niedzwiedz", 5, 2026); len(r) != 0 {
		t.Error(r)
	}
}

func TestStoreRecovers(t *testing.T) {
	d := t.TempDir()
	s, err := OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	s.update(func(l *Library) error {
		l.Books = append(l.Books, ReadBook{ID: "k1", Title: "Lalka", Date: "2026-12-01"})
		return nil
	})
	os.WriteFile(s.path(), []byte("{zepsute"), 0o644)
	if s, err = OpenStore(d); err != nil || len(s.lib.Books) != 1 {
		t.Fatal("kopia nie została odczytana", err)
	}
}
