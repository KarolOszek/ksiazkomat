package main

import "testing"

func TestImportList(t *testing.T) {
	row := func(n int, v ...string) xlRow {
		r := xlRow{N: n, Cells: map[int]string{}}
		for i, x := range v {
			if x != "" {
				r.Cells[i] = x
			}
		}
		return r
	}
	sheet := []xlRow{
		row(1, "autor", "tytuł", "seria", "tom", "rok wydania", "stron", "miesiąc", "audiobook"),
		row(2, "Magda Knedler", "Północne siostry", "Ścieżki nadziei", "2", "2025", "416", "styczeń", "tak"),
		row(3, "Lew Tołstoj", "Anna Karenina", "", "", "2024", "904", ""),
		row(4, "", "", "", "", "2", "1320"),
		row(5, "SenLiYu", "Alchemised", "", "", "2025", "992", "Luty "),
		row(6, "Ktoś", "Bez miesiąca", "", "", "", "", "kiedyś"),
	}
	books, skipped, err := parseList([][]xlRow{sheet}, 2026, "2026-12-22")
	if err != nil || len(books) != 3 || len(skipped) != 1 || skipped[0].Row != 6 {
		t.Fatal(err, books, skipped)
	}
	b := books[0]
	if b.Series != "Ścieżki nadziei" || b.Volume != "2" || b.Year != 2025 || b.Pages != 416 || b.Date != "2026-01-01" || !b.NoDay {
		t.Fatal(b)
	}
	if books[1].Date != "2026-01-01" || books[2].Date != "2026-02-01" {
		t.Fatal(books)
	}
	if n := newOnes(books[:2], books); len(n) != 1 || n[0].Title != "Alchemised" {
		t.Fatal(n)
	}
	// Własny eksport też da się wczytać.
	for v, want := range map[string]string{"styczeń 2025": "2025-01-01", "46378": "2026-12-22", "3": "2026-03-01", "maja": "2026-05-01"} {
		if d, _, ok := cellDate(v, 2026); !ok || d != want {
			t.Fatal(v, d)
		}
	}
}
