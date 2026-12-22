//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

func openWindow(url, dir string) (*exec.Cmd, error) {
	c := exec.Command("xdg-open", url)
	return c, c.Start()
}

func openBrowser(url string) error { return exec.Command("xdg-open", url).Start() }

func showError(msg string) { fmt.Fprintln(os.Stderr, msg) }
