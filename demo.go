package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Pokaz działa na osobnym folderze i za każdym razem zaczyna od nowa. Prawdziwej listy nie dotyka.
var demoBooks = []struct {
	title, author, genre string
	pages                int
	isbn                 string
	daysAgo, rating      int
}{
	{"Kasprowy", "Remigiusz Mróz", "Kryminał", 507, "9788384411957", 1, 4},
	{"Dom dzienny, dom nocny", "Olga Tokarczuk", "Powieść", 389, "9788308090138", 5, 5},
	{"Lśnienie", "Stephen King", "Horror", 514, "9788383910734", 9, 5},
	{"Urwisko", "Remigiusz Mróz", "Kryminał", 458, "9788384412404", 14, 4},
	{"Rozdroże kruków", "Andrzej Sapkowski", "Fantasy", 292, "9788375782073", 26, 4},
	{"Rok 1984", "George Orwell", "Science fiction", 372, "9788384412480", 38, 5},
	{"Labirynt", "Remigiusz Mróz", "Kryminał", 523, "9788384029558", 47, 3},
	{"Harry Potter i Kamień Filozoficzny", "J. K. Rowling", "Fantasy", 333, "9788382659719", 61, 5},
	{"Morderstwo w Orient Expressie", "Agatha Christie", "Kryminał", 269, "9788327165022", 75, 5},
	{"Cesarz", "Ryszard Kapuściński", "Reportaż", 167, "9788307036526", 92, 4},
	{"Dziewczyna z pociągu", "Paula Hawkins", "Thriller", 326, "9788368350319", 104, 3},
	{"Harry Potter i Komnata Tajemnic", "J. K. Rowling", "Fantasy", 358, "", 121, 5},
	{"Solaris", "Stanisław Lem", "Science fiction", 284, "9788308088180", 139, 4},
	{"Lalka", "Bolesław Prus", "Powieść obyczajowa", 730, "9788382411782", 160, 5},
	{"Prawiek i inne czasy", "Olga Tokarczuk", "Powieść", 301, "", 178, 5},
	{"Zbrodnia i kara", "Fiodor Dostojewski", "Powieść", 590, "9788383878331", 199, 4},
	{"Krew elfów", "Andrzej Sapkowski", "Fantasy", 339, "", 223, 4},
	{"Kasacja", "Remigiusz Mróz", "Kryminał", 493, "9788367891516", 240, 4},
	{"Chłopki", "Joanna Kuciel-Frydryszak", "Literatura faktu", 491, "9788367859134", 262, 5},
	{"Sapiens", "Yuval Noah Harari", "Literatura faktu", 544, "9788308083697", 291, 4},
	{"Ostatnie życzenie", "Andrzej Sapkowski", "Fantasy", 330, "", 318, 5},
	{"Karaibska tajemnica", "Agatha Christie", "Kryminał", 216, "", 340, 4},
	{"Mały Książę", "Antoine de Saint-Exupéry", "Dla dzieci", 82, "9788384257500", 377, 5},
	{"Quo vadis", "Henryk Sienkiewicz", "Powieść historyczna", 559, "9788366382961", 402, 4},
	{"Diuna", "Frank Herbert", "Science fiction", 784, "", 431, 5},
	{"Czas pogardy", "Andrzej Sapkowski", "Fantasy", 367, "", 466, 4},
	{"Wielka czwórka", "Agatha Christie", "Kryminał", 205, "", 498, 3},
	{"W pustyni i w puszczy", "Henryk Sienkiewicz", "Dla dzieci", 314, "", 540, 4},
	{"Czuły narrator", "Olga Tokarczuk", "Eseje i felietony", 292, "9788308074947", 601, 4},
	{"Central Park", "Guillaume Musso", "Thriller", 350, "", 668, 3},
	{"Bieguni", "Olga Tokarczuk", "Powieść", 450, "9788308085325", 742, 5},
	{"Zemsta", "Aleksander Fredro", "Dramat", 203, "9788366729032", 799, 4},
}

func seedDemo(dir string) error {
	os.RemoveAll(filepath.Join(dir, "kopie"))
	os.Remove(filepath.Join(dir, "ksiazki.json"))
	s, err := OpenStore(dir)
	if err != nil {
		return err
	}
	return s.update(func(l *Library) error {
		now := time.Now()
		l.Goals[fmt.Sprint(now.Year())] = 30
		for i, d := range demoBooks {
			b := ReadBook{ID: fmt.Sprintf("k%d", 1000+i), Title: d.title, Author: d.author, Genre: d.genre, Pages: d.pages, ISBN: d.isbn,
				Rating: d.rating, Date: now.AddDate(0, 0, -d.daysAgo).Format("2006-01-02"), Added: int64(len(demoBooks) - i)}
			// Okładki pobrane przy poprzednim pokazie.
			if have, _ := filepath.Glob(filepath.Join(dir, "okladki", b.ID+"-*")); len(have) > 0 {
				b.Cover = filepath.Base(have[0])
			}
			l.Books = append(l.Books, b)
		}
		for i, d := range []ReadBook{
			{Title: "Księgi Jakubowe", Author: "Olga Tokarczuk", Genre: "Powieść historyczna", Pages: 912},
			{Title: "Pani Jeziora", Author: "Andrzej Sapkowski", Genre: "Fantasy", Pages: 520},
			{Title: "Hobbit", Author: "J. R. R. Tolkien", Genre: "Fantasy", Pages: 348},
			{Title: "Bezprawie", Author: "Remigiusz Mróz", Genre: "Kryminał", Pages: 493},
		} {
			d.ID, d.Added = fmt.Sprintf("k%d", 2000+i), int64(i)
			if have, _ := filepath.Glob(filepath.Join(dir, "okladki", d.ID+"-*")); len(have) > 0 {
				d.Cover = filepath.Base(have[0])
			}
			l.Want = append(l.Want, d)
		}
		return nil
	})
}

func (a *App) startDemo() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command(exe, "-pokaz", "-dane", a.dir).Start()
}
