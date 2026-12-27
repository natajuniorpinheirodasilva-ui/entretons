package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func read(t *testing.T, name string, data []byte) []string {
	t.Helper()
	paras, paper, err := readDocument(name, data)
	if paper != nil {
		paras = plain(paras)
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range paras {
		out = append(out, p.text)
	}
	return out
}

// testdata holds one story saved by Word in every format: they must all come out the same.
func TestWordFormats(t *testing.T) {
	const long = "O reino acordava devagar, e ninguém na praça parecia ter pressa de abrir as janelas, porque a manhã ainda guardava o frio da noite e o cheiro de lenha molhada que descia das montanhas mais distantes. "
	want := []string{"Capítulo 1"}
	for i := 1; i <= 14; i++ {
		want = append(want, fmt.Sprintf("P%d. %sFim%d.", i, strings.Repeat(long, 3), i), fmt.Sprintf("— Fala curta %d, disse a avó.", i))
	}
	want = append(want, "Verso um\nVerso dois", "Depois da quebra. “Aspas” e 🐉 dragão.", "A Batalha", "Texto da batalha.")

	for _, ext := range []string{"docx", "doc", "odt", "rtf", "html", "pdf"} {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", "livro."+ext))
			if err != nil {
				t.Fatal(err)
			}
			got := read(t, "livro."+ext, data)
			expected := slices.Clone(want)
			if ext == "pdf" { // Word stretches the first verse to the margin, hiding the line break
				i := slices.Index(expected, "Verso um\nVerso dois")
				expected[i] = "Verso um Verso dois"
				expected[i+1] = "Depois da quebra. “Aspas” e dragão." // PDFs draw emoji as pictures
			}
			for i := range max(len(got), len(expected)) {
				g, w := "<nothing>", "<nothing>"
				if i < len(got) {
					g = got[i]
				}
				if i < len(expected) {
					w = expected[i]
				}
				if g != w {
					t.Fatalf("paragraph %d:\n got %q\nwant %q", i, g, w)
				}
			}
			// Heading styles are not read from .doc or PDF.
			if ext != "doc" && ext != "pdf" {
				paras, paper, _ := readDocument("livro."+ext, data)
				pages := draftsFor(paras, nil, paper)
				if last := pages[len(pages)-1]; (last != draft{"<h2>A Batalha</h2><p>Texto da batalha.</p>", "A Batalha\n\nTexto da batalha."}) {
					t.Errorf("chapter should start a page, last page is %q", last)
				}
			}
		})
	}
}

// The same formatted story, saved by Word in every format.
func TestFormatting(t *testing.T) {
	const line = "<p>Ela disse <strong>nunca</strong> e pensou <em>talvez um dia</em>, com %s e %s pressa <strong><em>de voltar</em></strong>.</p>"
	all := fmt.Sprintf(line, "<u>muita</u>", "<s>pouca</s>")
	const title, subtitle = "<h2>A Ponte</h2>", "<h3>Uma parte menor</h3>"
	const aligned = `<p style="text-align: center">No centro.</p><p style="text-align: right">Na direita.</p><hr>`
	const unaligned = "<p>No centro.</p><p>Na direita.</p><hr>"
	for ext, want := range map[string]string{
		"docx": title + all + aligned + subtitle + "<p>Fim.</p>",
		"odt":  title + all + aligned + subtitle + "<p>Fim.</p>",
		"rtf":  title + all + aligned + subtitle + "<p>Fim.</p>",
		"html": title + all + aligned + subtitle + "<p>Fim.</p>",
		// These two do not say what is a heading, and .doc not even how a paragraph is aligned.
		"doc": "<p>A Ponte</p>" + all + unaligned + "<p>Uma parte menor</p><p>Fim.</p>",
		// Lines under and through the text are drawings in a PDF.
		"pdf": "<p>A Ponte</p>" + fmt.Sprintf(line, "muita", "pouca") + aligned + "<p>Uma parte menor</p><p>Fim.</p>",
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "formato."+ext))
		if err != nil {
			t.Fatal(err)
		}
		paras, paper, err := readDocument("formato."+ext, data)
		if err != nil {
			t.Fatal(err)
		}
		if paper != nil {
			paras = plain(paras)
		}
		got := ""
		for _, p := range paras {
			got += p.html(nil)
		}
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", ext, got, want)
		}
	}
}

func TestMarkdown(t *testing.T) {
	for in, want := range map[string]string{
		"a *b* **c** ***d*** _e_ __f__": "<p>a <em>b</em> <strong>c</strong> <strong><em>d</em></strong> <em>e</em> <strong>f</strong></p>",
		"**um *dois* três**":            "<p><strong>um </strong><strong><em>dois</em></strong><strong> três</strong></p>",
		"2 * 3, nome_do_arquivo, a*":    "<p>2 * 3, nome_do_arquivo, a*</p>",
		`\*literal\*`:                   "<p>*literal*</p>",
		"* * *":                         "<hr>",
		"> citado":                      "<blockquote><p>citado</p></blockquote>",
		"# Um\n## Dois":                 "<h2>Um</h2><h3>Dois</h3>",
	} {
		got := ""
		for _, p := range readText([]byte(in), true) {
			got += p.html(nil)
		}
		if got != want {
			t.Errorf("%q:\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestCleanHTML(t *testing.T) {
	for in, want := range map[string][2]string{
		`<h2>T &amp; x</h2><p style="text-align: center; color: red" onclick="x()">a <b>b</b><br>c</p><p></p><hr>`: {
			`<h2>T &amp; x</h2><p style="text-align: center">a <strong>b</strong><br>c</p><p></p><hr>`, "T & x\n\na b\nc\n\n\n\n***"},
		`<img src=x onerror=alert(1)><script>alert(1)</script>solto<p>&lt;script&gt;<a href="javascript:x">y</a></p>`: {
			`<p>solto</p><p>&lt;script&gt;y</p>`, "solto\n\n<script>y"},
		`<p>A <strong><span data-sound="12">por</span></strong><span data-loop="true" data-sound="7" onclick="x">ta</span> <span data-sound="x">b</span></p>`: {
			`<p>A <span data-sound="12"><strong>por</strong></span><span data-sound="7" data-loop="true">ta</span> b</p>`, "A porta b"},
		`<blockquote><p>um</p><p data-continues="true">dois</p></blockquote>`: {
			`<blockquote><p>um</p><p data-continues="true">dois</p></blockquote>`, "um\n\ndois"},
	} {
		clean, plain, err := cleanHTML(in)
		if err != nil || clean != want[0] || plain != want[1] {
			t.Errorf("%s:\n got %s %q %v\nwant %s %q", in, clean, plain, err, want[0], want[1])
		}
		if again, _, _ := cleanHTML(clean); again != clean {
			t.Errorf("cleaning twice changed %s to %s", clean, again)
		}
	}
}

func TestRejects(t *testing.T) {
	locked, err := os.ReadFile("testdata/senha.docx")
	if err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile("testdata/livro.doc")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data []byte
		want error // nil: any error
	}{
		"senha.docx":  {locked, errProtected},
		"foto.jpg":    {[]byte("\xFF\xD8\xFF"), errUnsupported},
		"falso.docx":  {[]byte("nada"), errBroken},
		"cortado.doc": {whole[:len(whole)/3], nil},
		"ruim.pdf":    {[]byte("%PDF-1.4 lixo"), nil},
	} {
		if paras, _, err := readDocument(name, c.data); err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: got %d paragraphs, error %v", name, len(paras), err)
		}
	}
}

func TestEPUB(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range [][2]string{
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/b.opf"/></rootfiles></container>`},
		{"OEBPS/b.opf", `<package xmlns="http://www.idpf.org/2007/opf"><manifest><item id="n" href="nav.xhtml" properties="nav"/><item id="c" href="s.css"/><item id="b" href="cap%202.xhtml"/><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="n"/><itemref idref="a"/><itemref idref="b"/></spine></package>`},
		{"OEBPS/s.css", `/* x */ p.meio, .outra { text-align:center } .f{font-weight: 700}`},
		{"OEBPS/nav.xhtml", `<html><body><p>sumário</p></body></html>`},
		{"OEBPS/a.xhtml", `<?xml version="1.0"?><html><head><title>x</title></head><body><div><p>Era  uma
vez, <i>ação</i>.</p><p class="meio">Fim &amp; <span class="f">início</span><br/>novo</p></div></body></html>`},
		{"OEBPS/cap 2.xhtml", `<html><body><h2>Dois</h2><p>Texto</p></body></html>`},
	} {
		w, _ := z.Create(f[0])
		w.Write([]byte(f[1]))
	}
	z.Close()
	paras, _, err := readDocument("x.epub", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := paginate(paras); !slices.Equal(got, []draft{
		{"<p>Era uma vez, <em>ação</em>.</p><p style=\"text-align: center\">Fim &amp; <strong>início</strong><br>novo</p>", "Era uma vez, ação.\n\nFim & início\nnovo"},
		{"<h2>Dois</h2><p>Texto</p>", "Dois\n\nTexto"},
	}) {
		t.Errorf("got %q", got)
	}
}

func TestText(t *testing.T) {
	wrapped := "Era uma vez um reino muito distante, onde as pessoas\nacordavam cedo e dormiam tarde, sem nunca reclamar\ndo frio.\n\nOutro parágrafo."
	if got := read(t, "a.txt", []byte(wrapped)); len(got) != 2 || strings.Contains(got[0], "\n") {
		t.Errorf("wrapped lines not joined: %q", got)
	}
	if got := read(t, "a.txt", []byte("A\xE7\xE3o")); got[0] != "Ação" {
		t.Errorf("old encoding: %q", got)
	}
	if got := read(t, "a.md", []byte("# Um\nTexto **forte**.\n\n## Dois")); !slices.Equal(got, []string{"Um", "Texto forte.", "Dois"}) {
		t.Errorf("markdown: %q", got)
	}
}

// Splitting into pages must never lose or reorder a word.
func TestPaginateKeepsEverything(t *testing.T) {
	var paras []para
	for i := range 200 {
		paras = append(paras, para{text: strings.TrimSpace(strings.Repeat(fmt.Sprintf("palavra%d, ação. ", i), i*3%170+1))})
	}
	paras = append(paras, para{text: strings.Repeat("ã", 5000)})
	pages := paginate(paras)
	var in, out strings.Builder
	for _, p := range paras {
		in.WriteString(strings.Join(strings.Fields(p.text), ""))
	}
	for i, p := range pages {
		out.WriteString(strings.Join(strings.Fields(p.text), ""))
		n := 0
		for _, block := range strings.Split(p.text, "\n\n") {
			n += countLines(block)
		}
		if n > pageLines {
			t.Errorf("page %d has %d lines", i, n)
		}
	}
	if in.String() != out.String() {
		t.Error("text changed")
	}
}

func TestChapterTitle(t *testing.T) {
	for text, want := range map[string]bool{
		"Capítulo 3": true, "CAPÍTULO III — A Ponte": true, "Prólogo": true, "Capítulo Um: Neve": true,
		"Parte dele queria ficar.": false, "parte": false, "Parte II": true, "Parte um: O Vale": true, "Capítulos longos cansam.": false,
	} {
		if isChapterTitle(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}
