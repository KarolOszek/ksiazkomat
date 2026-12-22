// Package core: książki, indeks tytułów i rozumienie rekordów Biblioteki Narodowej.
package core

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Fold sprowadza tekst do małych liter bez ogonków; wszystko poza literami i cyframi to spacja.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := true
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		switch r {
		case 'ł':
			r = 'l'
		case 'ø':
			r = 'o'
		case 'đ', 'ð':
			r = 'd'
		case 'ß':
			b.WriteString("ss")
			space = false
			continue
		case 'æ':
			b.WriteString("ae")
			space = false
			continue
		case '\'', '’', 'ʹ', 'ʼ':
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Key łączy różne wydania tej samej książki: tytuł + nazwisko autora.
func Key(title, author string) string {
	a := strings.Fields(Fold(strings.Split(author, ",")[0]))
	last := ""
	if len(a) > 0 {
		last = a[len(a)-1]
	}
	return Fold(title) + "|" + last
}
