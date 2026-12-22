package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestXLSX(t *testing.T) {
	var buf bytes.Buffer
	l := Library{Books: []ReadBook{{Title: "Atomowe nawyki <&> \"x\"", Author: "James Clear", Pages: 284, Date: "2026-12-22"}}}
	if err := writeXLSX(&buf, l); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		r, _ := f.Open()
		raw, _ := io.ReadAll(r)
		d := xml.NewDecoder(bytes.NewReader(raw))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(f.Name, err)
			}
		}
		// Cały tytuł w jednej komórce, data jako prawdziwa data (46378 = 22.12.2026).
		if f.Name == "xl/worksheets/sheet1.xml" && (!strings.Contains(string(raw), "Atomowe nawyki &lt;&amp;&gt;") || !strings.Contains(string(raw), `<c r="A2" s="2"><v>46378</v>`)) {
			t.Fatal(string(raw))
		}
	}
}
