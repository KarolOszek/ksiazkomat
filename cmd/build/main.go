// build zamienia zrzut katalogu Biblioteki Narodowej (.marc, ze standardowego wejścia) na data/books.tsv.gz.
package main

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"sort"

	"ksiazkomat/core"
)

func main() {
	in := bufio.NewReaderSize(os.Stdin, 1<<22)
	works := map[string]*core.Book{}
	votes := map[string]map[string]int{} // gatunek podany w większości wydań wygrywa
	n, kept := 0, 0
	for {
		raw, err := in.ReadBytes(0x1d)
		if len(raw) > 25 {
			n++
			b, ok := core.FromMARC(core.ParseISO2709(raw))
			if ok && b.Lang == "pol" && len(b.Title) < 300 {
				kept++
				b.Pop = 1
				k := core.Key(b.Title, b.Author)
				if !core.Vague(b.Genre) {
					if votes[k] == nil {
						votes[k] = map[string]int{}
					}
					votes[k][b.Genre] += 2
					if b.Genre == "Dla dzieci" || b.Genre == "Młodzieżowe" {
						votes[k][b.Genre]-- // to bywa tylko grupa wiekowa, nie gatunek
					}
				}
				if w := works[k]; w != nil {
					core.Merge(w, b)
				} else {
					works[k] = &b
				}
			}
			if n%200000 == 0 {
				fmt.Fprintln(os.Stderr, n, kept, len(works))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "BŁĄD ODCZYTU:", err)
			os.Exit(1)
		}
	}
	fame := map[string]int{} // ile wydań ma autor
	for k, b := range works {
		best := 0
		for g, c := range votes[k] {
			if c > best || c == best && g < b.Genre {
				best, b.Genre = c, g
			}
		}
		fame[b.Author] += b.Pop
	}
	all := make([]*core.Book, 0, len(works))
	for _, b := range works {
		// Stare, raz wydane druki urzędowe i naukowe tylko spowalniałyby program. Wyszukiwanie na żywo nadal je znajdzie.
		niche := b.Genre == "Inne" || b.Genre == "Podręczniki i nauka"
		if b.Pop == 1 && (b.Year < 1950 || niche && b.Year < 2000 || b.Pages == 0 && b.Year < 2020) {
			continue
		}
		// Nowości znanych autorów mają stać wyżej niż przypadkowe książki o tym samym tytule.
		if b.Author != "" && !niche {
			b.Pop += min(40, fame[b.Author]/10)
		}
		all = append(all, b)
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Pop != b.Pop {
			return a.Pop > b.Pop
		}
		if a.Year != b.Year {
			return a.Year > b.Year
		}
		return a.Title+a.Author < b.Title+b.Author
	})
	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	gz, _ := gzip.NewWriterLevel(f, 9)
	w := bufio.NewWriter(gz)
	for _, b := range all {
		core.WriteRow(w, *b)
	}
	w.Flush()
	gz.Close()
	f.Close()
	fmt.Fprintln(os.Stderr, "rekordy:", n, "polskie:", kept, "tytuły:", len(all))
}
