package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// openWindow otwiera program w oknie bez paska adresu. Edge jest w każdym Windows 10 i 11.
func openWindow(url, dir string) (*exec.Cmd, error) {
	args := []string{"--app=" + url, "--user-data-dir=" + filepath.Join(dir, "okno"), "--no-first-run",
		"--no-default-browser-check", "--disable-background-mode", "--disable-sync", "--disable-extensions",
		"--start-maximized", "--lang=pl"}
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			p := filepath.Join(base, rel)
			if _, err := os.Stat(p); err == nil {
				c := exec.Command(p, args...)
				if err := c.Start(); err == nil {
					return c, nil
				}
			}
		}
	}
	// Ostatnia deska ratunku: domyślna przeglądarka.
	return nil, openBrowser(url)
}

// openBrowser otwiera stronę w zwykłej przeglądarce użytkownika.
func openBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func showError(msg string) {
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("Książkomat")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
