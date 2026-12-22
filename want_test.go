package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"ksiazkomat/core"
)

func call(t *testing.T, a *App, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	return w
}

func testApp(t *testing.T) *App {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &App{dir: s.dir, store: s, idx: &core.Index{}, clients: map[chan string]bool{}}
}

func TestWant(t *testing.T) {
	a := testApp(t)
	// Okładka jest już znana, więc test nie sięga do internetu.
	w := call(t, a, "POST", "/api/want", []byte(`{"title":"Hobbit","author":"J. R. R. Tolkien","pages":348,"cover":"k1-a.jpg","date":"2020-01-01"}`))
	var b ReadBook
	json.Unmarshal(w.Body.Bytes(), &b)
	if w.Code != 200 || b.Date != "" || len(a.snapshot().Want) != 1 {
		t.Fatal(w.Body)
	}
	if call(t, a, "POST", "/api/want/"+b.ID+"/read?date=zla", nil).Code == 200 || len(a.snapshot().Want) != 1 || len(a.snapshot().Books) != 0 {
		t.Fatal("zła data nie może ruszyć list")
	}
	b.Pages = 350
	raw, _ := json.Marshal(b)
	if w := call(t, a, "PUT", "/api/books/"+b.ID, raw); w.Code != 200 || a.snapshot().Want[0].Pages != 350 {
		t.Fatal("edycja", w.Body)
	}
	backup := call(t, a, "GET", "/api/backup.json", nil).Body.Bytes()
	call(t, a, "POST", "/api/want/"+b.ID+"/read?date=2026-12-22", nil)
	if l := a.snapshot(); len(l.Want) != 0 || len(l.Books) != 1 || l.Books[0].Date != "2026-12-22" || l.Books[0].Cover != "k1-a.jpg" {
		t.Fatal("przeczytana", l)
	}
	call(t, a, "POST", "/api/books/"+b.ID+"/unread", nil)
	if l := a.snapshot(); len(l.Want) != 1 || len(l.Books) != 0 {
		t.Fatal("cofnięcie", l)
	}
	fresh := testApp(t)
	if w := call(t, fresh, "POST", "/api/restore", backup); w.Code != 200 || len(fresh.snapshot().Want) != 1 {
		t.Fatal("kopia", w.Body)
	}
	call(t, a, "DELETE", "/api/want/"+b.ID, nil)
	if len(a.snapshot().Want) != 0 {
		t.Fatal("usuwanie")
	}
}
