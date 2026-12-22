package core

import "strings"

// Genres to lista gatunków widoczna w programie. Kolejność jest zapisana w indeksie, nowe dopisujemy na końcu.
var Genres = []string{
	"Inne", "Powieść", "Opowiadania", "Kryminał", "Thriller", "Sensacja", "Horror", "Fantasy",
	"Science fiction", "Romans", "Powieść obyczajowa", "Powieść historyczna", "Powieść przygodowa",
	"Dla dzieci", "Młodzieżowe", "Komiks", "Poezja", "Dramat", "Biografia i wspomnienia", "Reportaż",
	"Historia", "Popularnonaukowe", "Poradnik", "Psychologia", "Biznes", "Religia i duchowość",
	"Kulinaria", "Podróże", "Sztuka i albumy", "Humor", "Eseje i felietony", "Podręczniki i nauka", "Zdrowie", "Literatura faktu",
}

// Wzorce od najbardziej do najmniej szczegółowych. Pierwszy pasujący wygrywa.
var genreRules = []struct {
	genre string
	keys  []string
}{
	{"Komiks", []string{"komiks", "manga", "powiesc graficzna", "comics", "graphic novel"}},
	{"Horror", []string{"horror", "powiesc grozy", "ghost stor"}},
	{"Science fiction", []string{"science fiction", "fantastycznonaukow", "fantastyczno naukow"}},
	{"Fantasy", []string{"fantasy", "fantastyka", "basn magiczna", "fantastyczna", "romantasy"}},
	{"Science fiction", []string{"sci fi", "dystopi", "cyberpunk", "postapokal"}},
	{"Kryminał", []string{"krymina", "detektyw", "detective", "crime", "myster"}},
	{"Thriller", []string{"thriller", "suspense"}},
	{"Sensacja", []string{"sensacj", "sensacyjn", "szpiegowsk"}},
	{"Romans", []string{"romans", "erotyczn", "erotyk", "erotica", "romance", "love stor", "harlequin"}},
	{"Powieść historyczna", []string{"powiesc historyczn", "historical fiction", "powiesc wojenn"}},
	{"Powieść przygodowa", []string{"przygod", "western", "action adventure", "adventure stor", "powiesc podroznicz"}},
	{"Powieść obyczajowa", []string{"obyczajow", "psychologiczn powiesc", "powiesc psychologiczn", "saga rodzinna", "family saga", "domestic fiction", "women fiction"}},
	{"Młodzieżowe", []string{"mlodziez", "young adult", "teen"}},
	{"Dla dzieci", []string{"dziecie", "dla dzieci", "dzieci", "bajk", "basn", "children", "kids", "juvenile", "picture book", "ksiazka obrazkowa", "ksiazki obrazkowe"}},
	{"Poezja", []string{"poez", "wiersz", "poemat", "poetry"}},
	{"Dramat", []string{"dramat", "drama", "komedia", "tragedia", "plays"}},
	{"Reportaż", []string{"reportaz", "true crime", "publicystyk", "wywiad", "journalis"}},
	{"Biografia i wspomnienia", []string{"biogra", "wspomn", "pamietnik", "dziennik", "autobiogra", "memoir", "listy", "korespondencj"}},
	{"Eseje i felietony", []string{"esej", "felieton", "essay"}},
	{"Humor", []string{"humor", "satyr", "dowcip", "anegdot"}},
	{"Opowiadania", []string{"opowiada", "nowel", "short stor"}},
	{"Kulinaria", []string{"kucharsk", "kulinar", "przepisy kul", "cookbook", "cooking", "food wine"}},
	{"Podróże", []string{"przewodnik turyst", "podroznicz", "relacja z podroz", "travel"}},
	{"Powieść", []string{"powies", "novel", "fiction literature", "literary", "proza", "classics", "fiction"}},
	{"Religia i duchowość", []string{"modlit", "religi", "kazani", "homili", "rekolekc", "rozwazania", "duchow", "spiritual", "katech"}},
	{"Psychologia", []string{"psycholog", "self help", "self improvement"}},
	{"Biznes", []string{"biznes", "business", "finanse", "ekonomi"}},
	{"Zdrowie", []string{"zdrowi", "health", "medycyn", "medical"}},
	{"Poradnik", []string{"poradnik", "how to"}},
	{"Sztuka i albumy", []string{"album", "katalog wystawy", "sztuk", "arts"}},
	{"Popularnonaukowe", []string{"popularnonauk", "science nature", "nature", "popular science"}},
	{"Podręczniki i nauka", []string{"podreczn", "monografi", "prac nauk", "praca nauk", "praca zbior", "publikacja nauk", "slownik", "encyklopedi", "materialy", "cwiczen", "textbook", "skrypt", "konferenc"}},
	{"Historia", []string{"histori", "history", "zrodla histor", "kronik"}},
	{"Literatura faktu", []string{"opracowani", "literatura faktu", "nonfiction", "non fiction"}},
}

var genreIdx = func() map[string]int {
	m := map[string]int{}
	for i, g := range Genres {
		m[g] = i
	}
	return m
}()

// GenreIndex zwraca numer gatunku (0 = Inne).
func GenreIndex(g string) int { return genreIdx[g] }

// MapGenre wybiera jeden, najbardziej mówiący gatunek z haseł katalogowych.
func MapGenre(raw []string) string {
	fs := make([]string, len(raw))
	for i, r := range raw {
		fs[i] = " " + Fold(r)
	}
	for _, rule := range genreRules {
		for _, k := range rule.keys {
			for _, f := range fs {
				if strings.Contains(f, " "+k) {
					return rule.genre
				}
			}
		}
	}
	return "Inne"
}

// Vague mówi, czy gatunek jest ogólnikowy i warto go zastąpić dokładniejszym z innego wydania.
func Vague(g string) bool {
	return g == "" || g == "Inne" || g == "Powieść" || g == "Podręczniki i nauka" || g == "Opowiadania" || g == "Literatura faktu"
}
