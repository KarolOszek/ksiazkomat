package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type column struct {
	name  string
	width int
	cell  func(b ReadBook) any // string, int albo time.Time
}

var (
	colTitle  = column{"Tytuł", 42, func(b ReadBook) any { return b.Title }}
	colAuthor = column{"Autor", 28, func(b ReadBook) any { return b.Author }}
	colGenre  = column{"Gatunek", 24, func(b ReadBook) any { return b.Genre }}
	colPages  = column{"Liczba stron", 15, func(b ReadBook) any { return b.Pages }}
	colNote   = column{"Notatka", 40, func(b ReadBook) any { return b.Note }}
	colISBN   = column{"ISBN", 18, func(b ReadBook) any { return b.ISBN }}
	colRating = column{"Ocena", 10, func(b ReadBook) any { return b.Rating }}
	colSeries = column{"Seria", 26, func(b ReadBook) any { return b.Series }}
	colVolume = column{"Tom", 8, func(b ReadBook) any {
		if n := cellInt(b.Volume); strconv.Itoa(n) == b.Volume {
			return n
		}
		return b.Volume
	}}
	colYear = column{"Rok wydania", 15, func(b ReadBook) any { return b.Year }}
	colDate = column{"Data przeczytania", 21, func(b ReadBook) any {
		t, _ := time.Parse("2006-01-02", b.Date)
		if b.NoDay {
			return fmt.Sprintf("%s %d", monthNames[t.Month()-1], t.Year())
		}
		return t
	}}
)

var monthNames = []string{"styczeń", "luty", "marzec", "kwiecień", "maj", "czerwiec", "lipiec", "sierpień", "wrzesień", "październik", "listopad", "grudzień"}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Style komórek: 0 zwykła, 1 nagłówek, 2 data, 3 tekst zawijany.
const xlsxStyles = xmlHead + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd"/></numFmts>` +
	`<fonts count="2"><font><sz val="12"/><name val="Calibri"/></font><font><b/><sz val="12"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font></fonts>` +
	`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF0B4A3F"/></patternFill></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="4"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top"/></xf>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="center"/></xf>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyAlignment="1"><alignment horizontal="left" vertical="top"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

func sheetXML(cols []column, books []ReadBook) string {
	var s strings.Builder
	last := fmt.Sprintf("%c%d", 'A'+len(cols)-1, len(books)+1)
	s.WriteString(xmlHead + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetPr><pageSetUpPr fitToPage="1"/></sheetPr><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>`)
	for i, c := range cols {
		fmt.Fprintf(&s, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, c.width)
	}
	s.WriteString(`</cols><sheetData>`)
	text := func(ref, v string, style int) {
		fmt.Fprintf(&s, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">`, ref, style)
		xml.EscapeText(&s, []byte(v))
		s.WriteString(`</t></is></c>`)
	}
	s.WriteString(`<row r="1" ht="24" customHeight="1">`)
	for i, c := range cols {
		text(fmt.Sprintf("%c1", 'A'+i), c.name, 1)
	}
	s.WriteString(`</row>`)
	for r, b := range books {
		fmt.Fprintf(&s, `<row r="%d">`, r+2)
		for i, c := range cols {
			ref := fmt.Sprintf("%c%d", 'A'+i, r+2)
			switch v := c.cell(b).(type) {
			case string:
				if v != "" {
					text(ref, v, 3)
				}
			case int:
				if v > 0 { // brak liczby stron lub oceny zostaje pustą komórką
					fmt.Fprintf(&s, `<c r="%s" s="0"><v>%d</v></c>`, ref, v)
				}
			case time.Time:
				if !v.IsZero() {
					days := int(v.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
					fmt.Fprintf(&s, `<c r="%s" s="2"><v>%d</v></c>`, ref, days)
				}
			}
		}
		s.WriteString(`</row>`)
	}
	fmt.Fprintf(&s, `</sheetData><autoFilter ref="A1:%s"/><pageMargins left="0.4" right="0.4" top="0.5" bottom="0.5" header="0.3" footer="0.3"/><pageSetup paperSize="9" orientation="landscape" fitToHeight="0"/><ignoredErrors><ignoredError sqref="A1:%s" numberStoredAsText="1"/></ignoredErrors></worksheet>`, last, last)
	return s.String()
}

// writeXLSX tworzy skoroszyt z dwiema kartami. Kolumny są częścią pliku, więc żaden program ich nie pomiesza.
func writeXLSX(w io.Writer, l Library) error {
	read, want := slices.Clone(l.Books), slices.Clone(l.Want)
	slices.SortStableFunc(read, func(a, b ReadBook) int { return strings.Compare(a.Date, b.Date) })
	z := zip.NewWriter(w)
	const pkg = "http://schemas.openxmlformats.org/package/2006/"
	const doc = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const mime = "application/vnd.openxmlformats-officedocument.spreadsheetml."
	for _, f := range [][2]string{
		{"[Content_Types].xml", xmlHead + `<Types xmlns="` + pkg + `content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="` + mime + `sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="` + mime + `worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="` + mime + `worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="` + mime + `styles+xml"/></Types>`},
		{"_rels/.rels", xmlHead + `<Relationships xmlns="` + pkg + `relationships"><Relationship Id="rId1" Type="` + doc + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", xmlHead + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + doc + `"><sheets><sheet name="Przeczytane" sheetId="1" r:id="rId1"/><sheet name="Do przeczytania" sheetId="2" r:id="rId2"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", xmlHead + `<Relationships xmlns="` + pkg + `relationships"><Relationship Id="rId1" Type="` + doc + `/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="` + doc + `/worksheet" Target="worksheets/sheet2.xml"/><Relationship Id="rId3" Type="` + doc + `/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", xlsxStyles},
		{"xl/worksheets/sheet1.xml", sheetXML([]column{colDate, colTitle, colAuthor, colSeries, colVolume, colGenre, colPages, colYear, colRating, colNote, colISBN}, read)},
		{"xl/worksheets/sheet2.xml", sheetXML([]column{colTitle, colAuthor, colSeries, colVolume, colGenre, colPages, colYear, colNote, colISBN}, want)},
	} {
		p, err := z.Create(f[0])
		if err != nil {
			return err
		}
		if _, err := io.WriteString(p, f[1]); err != nil {
			return err
		}
	}
	return z.Close()
}

func (a *App) exportXLSX(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := writeXLSX(&buf, a.snapshot()); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="Ksiazkomat-lista-`+time.Now().Format("2006-01-02")+`.xlsx"`)
	w.Write(buf.Bytes())
}
