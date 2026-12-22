package core

import (
	"regexp"
	"strconv"
	"strings"
)

type Sub struct{ Code, Val string }
type Field struct {
	Tag  string
	Data string
	Subs []Sub
}
type Record []Field

func (f Field) get(code string) string {
	for _, s := range f.Subs {
		if s.Code == code {
			return s.Val
		}
	}
	return ""
}

// ParseISO2709 czyta jeden rekord z pliku .marc.
func ParseISO2709(b []byte) Record {
	if len(b) < 25 {
		return nil
	}
	base, err := strconv.Atoi(string(b[12:17]))
	if err != nil || base > len(b) || base < 25 {
		return nil
	}
	var rec Record
	dir := b[24 : base-1]
	for i := 0; i+12 <= len(dir); i += 12 {
		n, e1 := strconv.Atoi(string(dir[i+3 : i+7]))
		st, e2 := strconv.Atoi(string(dir[i+7 : i+12]))
		if e1 != nil || e2 != nil || n < 1 || base+st+n > len(b) {
			continue
		}
		f := Field{Tag: string(dir[i : i+3])}
		data := string(b[base+st : base+st+n-1])
		if f.Tag < "010" {
			f.Data = data
		} else {
			for _, p := range strings.Split(data, "\x1f")[1:] {
				if len(p) > 1 {
					f.Subs = append(f.Subs, Sub{p[:1], p[1:]})
				}
			}
		}
		rec = append(rec, f)
	}
	return rec
}

// Book to książka z katalogu.
type Book struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	Genre  string `json:"genre"`
	Pages  int    `json:"pages"`
	Year   int    `json:"year"`
	ISBN   string `json:"isbn"`
	Cover  string `json:"cover,omitempty"`
	Pop    int    `json:"-"`
	Lang   string `json:"-"`
}

var (
	reSpace  = regexp.MustCompile(`\s+`)
	rePages  = regexp.MustCompile(`(\d{1,5})(?:\s*,?\s*\[[^\]]*\])*\s*,?\s*(?:s\b|str|p\.|pages)`)
	reBrPage = regexp.MustCompile(`\[(\d{1,4})\]\s*(?:s\b|str)`)
	reISBN   = regexp.MustCompile(`^[\d-]{9,17}[\dXx]?`)
	reDates  = regexp.MustCompile(`\s*\([^)]*\)`)
)

func clean(s string) string {
	s = strings.NewReplacer("\u0098", "", "\u009c", "", "¬", "", "[", "", "]", "", "\t", " ", "\n", " ", " !", "!", " ?", "?").Replace(s)
	s = reSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), " /:;,=+"))
}

// ParsePages wyciąga liczbę stron z opisu takiego jak "431, [1] strona ;" albo "XIV, 399 stron".
func ParsePages(s string) int {
	best := 0
	for _, m := range rePages.FindAllStringSubmatch(s, -1) {
		if n, _ := strconv.Atoi(m[1]); n > best && n <= 5000 {
			best = n
		}
	}
	if best == 0 {
		if m := reBrPage.FindStringSubmatch(s); m != nil {
			best, _ = strconv.Atoi(m[1])
		}
	}
	return best
}

func flipName(f Field) string {
	a := strings.TrimRight(clean(reDates.ReplaceAllString(f.get("a"), "")), ".,")
	if num := clean(f.get("b")); num != "" {
		a += " " + num
	}
	if i := strings.Index(a, ","); i > 0 {
		first := strings.TrimSpace(a[i+1:])
		// Skróty imion (np. "J. K.") tracą kropkę przy czyszczeniu.
		if n := len(first); n > 0 && (n == 1 || first[n-2] == ' ') {
			first += "."
		}
		a = strings.TrimSpace(first + " " + a[:i])
	}
	return a
}

// FromMARC zamienia rekord biblioteczny na książkę; ok=false, gdy brak tytułu.
func FromMARC(rec Record) (b Book, ok bool) {
	var genres, forms, audience []string
	var other string
	for _, f := range rec {
		switch f.Tag {
		case "008":
			if len(f.Data) >= 38 {
				b.Year, _ = strconv.Atoi(f.Data[7:11])
				b.Lang = f.Data[35:38]
			}
		case "020":
			if b.ISBN == "" {
				if m := reISBN.FindString(strings.TrimSpace(f.get("a"))); m != "" {
					m = strings.ToUpper(strings.ReplaceAll(m, "-", ""))
					if len(m) == 10 || len(m) == 13 {
						b.ISBN = m
					}
				}
			}
		case "100":
			b.Author = flipName(f)
		case "700":
			role := Fold(f.get("e") + " " + f.get("4"))
			if other == "" && f.get("t") == "" && (strings.Contains(role, "autor") || strings.Contains(role, "aut")) {
				other = flipName(f)
			}
		case "245":
			if b.Title != "" {
				continue
			}
			for _, s := range f.Subs {
				switch s.Code {
				case "a", "n", "p":
					v := s.Val
					if i := strings.Index(v, " = "); i > 0 {
						v = v[:i]
					}
					v = clean(v)
					if v == "" {
						continue
					}
					if b.Title == "" {
						b.Title = v
					} else if s.Code == "p" && strings.HasSuffix(b.Title, ".") {
						b.Title += " " + v
					} else {
						b.Title = strings.TrimRight(b.Title, ".") + ". " + v
						if s.Code == "n" {
							b.Title = strings.TrimRight(b.Title, ".") + "."
						}
					}
				}
			}
			b.Title = strings.TrimRight(b.Title, " .,")
		case "300":
			if b.Pages == 0 {
				var p []string
				for _, s := range f.Subs {
					if s.Code == "a" {
						p = append(p, s.Val)
					}
				}
				b.Pages = ParsePages(strings.Join(p, " "))
			}
		case "655":
			genres = append(genres, f.get("a"))
		case "380":
			forms = append(forms, f.get("a"))
		case "385":
			audience = append(audience, f.get("a"))
		}
	}
	if b.Author == "" {
		b.Author = other
	}
	b.Genre = MapGenre(genres)
	if Vague(b.Genre) {
		for _, a := range audience {
			switch f := Fold(a); {
			case strings.Contains(f, "mlodziez"):
				b.Genre = "Młodzieżowe"
			case strings.Contains(f, "dziec"), strings.Contains(f, "przedszkol"):
				b.Genre = "Dla dzieci"
			}
		}
	}
	if b.Genre == "Inne" {
		b.Genre = MapGenre(forms)
	}
	return b, b.Title != ""
}

// FromJSON zamienia pole "marc" z odpowiedzi API na rekord.
func FromJSON(fields []map[string]any) Record {
	var rec Record
	for _, m := range fields {
		for tag, v := range m {
			switch x := v.(type) {
			case string:
				rec = append(rec, Field{Tag: tag, Data: x})
			case map[string]any:
				f := Field{Tag: tag}
				subs, _ := x["subfields"].([]any)
				for _, s := range subs {
					sm, _ := s.(map[string]any)
					for c, val := range sm {
						if str, ok := val.(string); ok {
							f.Subs = append(f.Subs, Sub{c, str})
						}
					}
				}
				rec = append(rec, f)
			}
		}
	}
	return rec
}
