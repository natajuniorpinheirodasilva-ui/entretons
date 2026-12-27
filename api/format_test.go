package main

import (
	"archive/zip"
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

func docx(body string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, text := range map[string]string{
		"word/document.xml": `<w:document xmlns:w="w"><w:body>` + body + `<w:sectPr><w:pgSz w:w="8000" w:h="12000"/><w:pgMar w:top="1000" w:right="1000" w:bottom="1000" w:left="1000"/></w:sectPr></w:body></w:document>`,
		"word/styles.xml": `<w:styles xmlns:w="w"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:asciiTheme="minorHAnsi"/><w:sz w:val="22"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
			`<w:style w:type="paragraph" w:default="1" w:styleId="N"><w:name w:val="Normal"/><w:pPr><w:spacing w:after="0" w:line="360" w:lineRule="auto"/></w:pPr><w:rPr><w:sz w:val="24"/></w:rPr></w:style></w:styles>`,
		"word/theme/theme1.xml": `<a:theme xmlns:a="a"><a:majorFont><a:latin typeface="Calibri Light"/></a:majorFont><a:minorFont><a:latin typeface="Garamond"/></a:minorFont></a:theme>`,
	} {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.Close()
	return buf.Bytes()
}

// The paper, the paragraphs and the ends of the pages come as Word left them.
func TestPaper(t *testing.T) {
	const long = "Era uma vez um reino onde ninguém dormia e todos sabiam o motivo."
	paras, paper, err := readDocument("a.docx", docx(
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:sz w:val="56"/></w:rPr><w:t>Capítulo 1</w:t></w:r></w:p><w:p/>`+
			`<w:p><w:pPr><w:ind w:firstLine="720"/><w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:sz w:val="40"/></w:rPr><w:t>E</w:t></w:r><w:r><w:t xml:space="preserve">ra  um guar</w:t></w:r><w:r><w:lastRenderedPageBreak/><w:t>da-chuva azul.</w:t></w:r></w:p>`+
			strings.Repeat(`<w:p><w:r><w:t>`+long+`</w:t></w:r></w:p>`, 3)+
			`<w:p><w:r><w:br w:type="page"/></w:r></w:p><w:p><w:r><w:lastRenderedPageBreak/><w:t>***</w:t></w:r></w:p>`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Format{Width: 400, Height: 600, Top: 50, Right: 50, Bottom: 50, Left: 50, Font: "Garamond", Size: 12, Line: 1.5, Align: "left", Fixed: true}); *paper != want {
		t.Errorf("paper:\n got %+v\nwant %+v", *paper, want)
	}
	got := draftsFor(paras, paper, paper)
	want := []string{
		`<h2 style="text-align: center; --size: 28pt">Capítulo 1</h2><p></p><p style="--align: justify; --indent: 36pt"><span style="--size: 20pt">E</span>ra  um guarda-chuva</p>`,
		`<p style="--align: justify; --indent: 36pt" data-continues="true">azul.</p>` + strings.Repeat("<p>"+long+"</p>", 3) + "<p></p>",
		"<p>***</p>",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d pages: %q", len(got), got)
	}
	for i := range want {
		if got[i].html != want[i] {
			t.Errorf("page %d:\n got %s\nwant %s", i+1, got[i].html, want[i])
		}
		if clean, text, _ := cleanHTML(got[i].html); clean != got[i].html || text != strings.TrimSpace(got[i].text) {
			t.Errorf("page %d changes when saved: %s", i+1, clean)
		}
	}
	// In a book without paper, the same document is only its text.
	joined := ""
	for _, p := range plain(paras) {
		joined += p.html(nil)
	}
	if want := `<p style="text-align: center">Capítulo 1</p><p>Era um guarda-chuva azul.</p>` + strings.Repeat("<p>"+long+"</p>", 3) + "<hr>"; joined != want {
		t.Errorf("plain:\n got %s\nwant %s", joined, want)
	}
}

func TestFormatIn(t *testing.T) {
	for in, want := range map[string]string{
		`text-align: center; --size:14pt;--font: "Book Antiqua"; color: red`: "--size: 14pt; --font: 'Book Antiqua'",
		`--font: 'a\'b'; --size: url(x); --line: 1.5; --evil: 1pt`:           "--line: 1.5",
	} {
		if got := formatIn(in); got != want {
			t.Errorf("%s: got %q", in, got)
		}
	}
}

func TestPDFFont(t *testing.T) {
	for in, want := range map[string]string{"ABCDEF+Garamond-Bold": "Garamond", "TimesNewRomanPS-BoldItalicMT": "Times New Roman", "ArialMT": "Arial", "Calibri,Bold": "Calibri", "BookAntiqua": "Book Antiqua", "BCDEEE+Georgia": "Georgia"} {
		if got := pdfFont(in); got != want {
			t.Errorf("%s: got %q", in, got)
		}
	}
}

// Reading the same book saved by Word as docx, odt and pdf gives the same paper and pages.
func TestSamePaper(t *testing.T) {
	first := func(s string) string { return regexp.MustCompile(`\s+`).Split(s, 2)[0] }
	var pages []string
	for _, ext := range []string{"pdf", "docx", "odt"} {
		data, err := os.ReadFile("testdata/livro." + ext)
		if err != nil {
			t.Fatal(err)
		}
		paras, paper, err := readDocument("livro."+ext, data)
		if err != nil || paper == nil {
			t.Fatal(ext, err)
		}
		t.Logf("%s %+v", ext, *paper)
		var starts []string
		for _, d := range draftsFor(paras, paper, paper) {
			starts = append(starts, first(d.text))
		}
		t.Log(ext, len(starts), starts)
		if ext == "pdf" {
			pages = starts
		} else if paper.Fixed && strings.Join(pages, " ") != strings.Join(starts, " ") {
			t.Errorf("%s starts its pages with %q, the PDF with %q", ext, starts, pages)
		}
	}
}
