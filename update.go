package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// version i repo ustawia kompilacja (-ldflags "-X main.version=1.2.3").
var (
	version = "0.0.0"
	repo    = "KarolOszek/ksiazkomat"
	apiBase = "https://api.github.com/repos/"
)

const assetName = "Ksiazkomat.exe"

type release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	url     string
	sha     string
	size    int64
}

var reVer = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// newer porównuje wersje liczbowo, więc 1.10.0 jest nowsze niż 1.9.0.
func newer(a, b string) bool {
	x, y := reVer.FindStringSubmatch(a), reVer.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// checkUpdate pyta GitHuba o najnowsze wydanie; nil oznacza, że mamy aktualne.
func checkUpdate(ctx context.Context) (*release, error) {
	var r struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	raw, _, err := fetch(ctx, apiBase+repo+"/releases/latest", 5<<20)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if !newer(r.Tag, version) {
		return nil, nil
	}
	for _, x := range r.Assets {
		if sha, ok := strings.CutPrefix(x.Digest, "sha256:"); x.Name == assetName && ok {
			return &release{strings.TrimPrefix(r.Tag, "v"), r.Body, x.URL, sha, x.Size}, nil
		}
	}
	return nil, errors.New("wydanie bez pliku programu")
}

func (a *App) watchUpdates() {
	exe, _ := os.Executable()
	clean := func() (left int) {
		old, _ := filepath.Glob(exe + ".stary*")
		for _, f := range old {
			if os.Remove(f) != nil {
				left++ // poprzednia wersja albo okno pokazu jeszcze działa
			}
		}
		return left
	}
	for range 10 {
		if clean() == 0 {
			break
		}
		time.Sleep(time.Second)
	}
	for {
		clean()
		wait := 6 * time.Hour
		if a.findUpdate(context.Background()) != nil {
			wait = 10 * time.Minute
		}
		time.Sleep(wait)
	}
}

func (a *App) findUpdate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, err := checkUpdate(ctx)
	if err != nil {
		log.Println("aktualizacja:", err)
		return err
	}
	a.mu.Lock()
	a.update = r
	a.mu.Unlock()
	if r != nil {
		a.send("status")
	}
	return nil
}

// install pobiera nową wersję, sprawdza sumę kontrolną, podmienia plik programu i uruchamia go na tym samym adresie.
func (a *App) install(ctx context.Context) error {
	a.mu.Lock()
	r, busy := a.update, a.updating
	if r != nil && !busy {
		a.updating = true
	}
	a.mu.Unlock()
	if r == nil {
		return errors.New("Masz już najnowszą wersję.")
	}
	if busy {
		return errors.New("Aktualizacja już trwa.")
	}
	done := false
	defer func() {
		if !done {
			a.mu.Lock()
			a.updating = false
			a.mu.Unlock()
		}
	}()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", r.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Ksiazkomat/"+version)
	res, err := (&http.Client{Timeout: 15 * time.Minute}).Do(req)
	if err != nil {
		return errors.New("Nie udało się pobrać aktualizacji. Sprawdź internet i spróbuj ponownie.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New("Nie udało się pobrać aktualizacji (" + res.Status + ").")
	}
	f, err := os.OpenFile(exe+".nowy", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return errors.New("Nie mogę zapisać nowej wersji obok programu. Przenieś Ksiazkomat.exe na przykład do Dokumentów i spróbuj ponownie.")
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(res.Body, 500<<20))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil || n != r.size || hex.EncodeToString(sum.Sum(nil)) != r.sha {
		os.Remove(exe + ".nowy")
		return errors.New("Pobrany plik był niepełny, więc nic nie zmieniłem. Spróbuj ponownie.")
	}
	old := fmt.Sprintf("%s.stary%d", exe, time.Now().Unix())
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(exe+".nowy", exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	_, port, _ := strings.Cut(a.addr, ":")
	c := exec.Command(exe, "-dane", a.dir, "-port", port, "-po-aktualizacji")
	if err := c.Start(); err != nil {
		os.Rename(exe, exe+".nowy")
		os.Rename(old, exe)
		os.Remove(exe + ".nowy")
		return errors.New("Nowa wersja się nie uruchomiła, zostaje poprzednia.")
	}
	done = true
	return nil
}
