package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Format is the look of the pages of a book: the paper and the usual paragraph. All lengths are in points.
type Format struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Top    float64 `json:"top"` // the margins
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
	Font   string  `json:"font"` // "" for the one of the app
	Size   float64 `json:"size"`
	Line   float64 `json:"line"`  // times the natural height of a line of the font
	Exact  float64 `json:"exact"` // the height of the lines, instead of Line, when it is not 0
	Align  string  `json:"align"` // "left" or "justify"
	Indent float64 `json:"indent"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	// The pages of the book are those of the imported file, each one a sheet of paper. Otherwise the
	// text goes on from one page to the next.
	Fixed bool `json:"fixed"`
}

func (f Format) valid() bool {
	in := func(v, low, high float64) bool { return v >= low && v <= high }
	return in(f.Width, 150, 2000) && in(f.Height, 150, 3000) &&
		in(f.Top, 0, 700) && in(f.Bottom, 0, 700) && in(f.Left, 0, 700) && in(f.Right, 0, 700) &&
		f.Width-f.Left-f.Right >= 72 && f.Height-f.Top-f.Bottom >= 72 &&
		(f.Font == "" || fontName.MatchString(f.Font)) && in(f.Size, 4, 96) &&
		in(f.Line, 0.5, 5) && (f.Exact == 0 || in(f.Exact, 4, 300)) &&
		(f.Align == "left" || f.Align == "justify") &&
		in(f.Indent, -200, 200) && in(f.Before, 0, 300) && in(f.After, 0, 300)
}

// paraFormat is the look of one paragraph of an imported document, in points like Format.
type paraFormat struct {
	font                              string
	size                              float64
	line, exact                       float64
	align                             string // "left" or "justify": the other two are in para.align
	indent, start, end, before, after float64
}

// usual finds the look most of the text has. Paragraphs then only say how they differ from it.
func usual(paras []para, paper Format) Format {
	fonts, sizes, indents, befores, afters := map[string]int{}, map[float64]int{}, map[float64]int{}, map[float64]int{}, map[float64]int{}
	aligns, lines := map[string]int{}, map[[2]float64]int{}
	for _, p := range paras {
		for _, s := range p.styles {
			fonts[s.font()]++
			sizes[s.size()]++
		}
		if n := len(p.text); p.format != nil && !p.title && p.align == "" {
			indents[p.format.indent] += n
			befores[p.format.before] += n
			afters[p.format.after] += n
			if p.format.align != "" {
				aligns[p.format.align] += n
			}
			lines[[2]float64{p.format.line, p.format.exact}] += n
		}
	}
	paper.Font, paper.Size, paper.Indent = most(fonts, ""), most(sizes, 12), most(indents, 0)
	paper.Before, paper.After, paper.Align = most(befores, 0), most(afters, 0), most(aligns, "left")
	line := most(lines, [2]float64{1, 0})
	paper.Line, paper.Exact = line[0], line[1]
	for _, p := range paras {
		if p.format != nil && p.format.align == "" {
			p.format.align = paper.Align
		}
	}
	return paper
}

func most[K comparable](votes map[K]int, none K) K {
	best, n := none, 0
	for k, v := range votes {
		if v > n {
			best, n = k, v
		}
	}
	return best
}

func points(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) + "pt"
}

// css writes how the paragraph differs from the usual one of the book. The names are ours: only the
// view of the original pages follows them, and reading adapted to the screen has its own look.
// A title always gives its size: one without it was made here, and looks like a title.
func (f *paraFormat) css(book *Format, title bool) string {
	var out []string
	add := func(name string, value, usual float64) {
		if math.Abs(value-usual) >= 0.05 {
			out = append(out, "--"+name+": "+points(value))
		}
	}
	if f.align != book.Align {
		out = append(out, "--align: "+f.align)
	}
	add("indent", f.indent, book.Indent)
	add("start", f.start, 0)
	add("end", f.end, 0)
	add("before", f.before, book.Before)
	add("after", f.after, book.After)
	if f.exact > 0 {
		add("exact", f.exact, book.Exact)
	} else if book.Exact > 0 || math.Abs(f.line-book.Line) >= 0.005 {
		out = append(out, "--line: "+strconv.FormatFloat(math.Round(f.line*1000)/1000, 'f', -1, 64))
	}
	return strings.Join(append(out, letterCSS(f.font, f.size, book.Font, map[bool]float64{false: book.Size}[title])...), "; ")
}

func letterCSS(font string, size float64, usualFont string, usualSize float64) (out []string) {
	if size > 0 && size != usualSize {
		out = append(out, "--size: "+points(size))
	}
	if font != "" && font != usualFont {
		out = append(out, "--font: '"+font+"'")
	}
	return out
}

var (
	fontName    = regexp.MustCompile(`^[\p{L}\p{N} ._+-]{1,60}$`)
	formatValue = regexp.MustCompile(`^(?:--(?:indent|start|end|before|after|size|exact): -?\d{1,4}(?:\.\d{1,2})?pt|--line: \d(?:\.\d{1,3})?|--align: (?:left|justify)|--font: '[\p{L}\p{N} ._+-]{1,60}')$`)
	colon       = regexp.MustCompile(`^\s*([\w-]+)\s*:\s*(.*?)\s*$`)
)

// formatIn keeps from a style attribute what css and letterCSS write.
func formatIn(css string) string {
	var out []string
	for _, part := range strings.Split(css, ";") {
		m := colon.FindStringSubmatch(part)
		if m == nil {
			continue
		}
		part = m[1] + ": " + strings.ReplaceAll(m[2], `"`, "'")
		if formatValue.MatchString(part) {
			out = append(out, part)
		}
	}
	return strings.Join(out, "; ")
}

// The look of a run of letters, "--size: 14pt; --font: 'Arial'", as a style, and back.
var sizeIn, fontIn = regexp.MustCompile(`--size: ([\d.]+)pt`), regexp.MustCompile(`--font: '([^']+)'`)

func (s style) withLetters(css string) style {
	css = formatIn(css)
	if m := sizeIn.FindStringSubmatch(css); m != nil {
		size, _ := strconv.ParseFloat(m[1], 64)
		s = s.withSize(size)
	}
	if m := fontIn.FindStringSubmatch(css); m != nil {
		s = s.withFont(m[1])
	}
	return s
}

// Sizes are kept in half points, as Word does.
func (s style) size() float64 { return float64(s>>sizeShift&0xFFF) / 2 }
func (s style) withSize(size float64) style {
	return s&^(0xFFF<<sizeShift) | style(min(max(math.Round(size*2), 0), 0xFFF))<<sizeShift
}

// Fonts are kept as positions in a list of the names seen since the program started.
var fonts = struct {
	sync.Mutex
	names []string
}{names: []string{""}}

func (s style) font() string {
	fonts.Lock()
	defer fonts.Unlock()
	return fonts.names[s>>fontShift]
}

func (s style) withFont(name string) style {
	s &= 1<<fontShift - 1
	if !fontName.MatchString(name) {
		return s
	}
	fonts.Lock()
	defer fonts.Unlock()
	i := slices.Index(fonts.names, name)
	if i < 0 {
		if len(fonts.names) == 5000 { // no book has that many: do not let the list grow for ever
			return s
		}
		i = len(fonts.names)
		fonts.names = append(fonts.names, name)
	}
	return s | style(i)<<fontShift
}

// letters is the font and the size alone.
func (s style) letters() style { return s &^ (1<<sizeShift - 1) }

// original makes the pages of a document that says how it looks, one for each sheet it had.
func original(paras []para, book *Format) []draft {
	var pages []draft
	var page []para
	flush := func() {
		if len(page) > 0 {
			pages = append(pages, newDraft(page, book))
		}
		page = nil
	}
	for _, p := range paras {
		p.title = p.title || !p.subtitle && !p.continues && isChapterTitle(strings.TrimSpace(p.text))
		if p.newPage {
			flush()
		}
		page = append(page, p)
	}
	flush()
	return pages
}

// estimated cuts in pages a document that does not say where they were.
func estimated(paras []para, book *Format) []draft {
	pitch := book.Size * 1.17 * book.Line
	if book.Exact > 0 {
		pitch = book.Exact
	}
	lines := (book.Height - book.Top - book.Bottom) / pitch
	letters := (book.Width - book.Left - book.Right) / (book.Size * 0.42)
	used := 0.0
	for i := range paras {
		p := &paras[i]
		big := 1.0
		if p.format != nil && p.format.size > 0 {
			big = p.format.size / book.Size
		}
		need := big * (math.Ceil(float64(len([]rune(p.text)))*big/letters+0.01) + float64(strings.Count(p.text, "\n")))
		if p.format != nil {
			need += (p.format.before + p.format.after) / pitch
		}
		title := p.title || isChapterTitle(strings.TrimSpace(p.text))
		if p.newPage || used > 0 && used+need > lines+2 || title && used > lines/2 {
			p.newPage, used = true, 0
		}
		used += need
	}
	return original(paras, book)
}

// plain takes the paper away from a document: its paragraphs flow again, without the empty ones and
// the spaces that only made sense there.
func plain(paras []para) []para {
	b := &builder{}
	for _, p := range paras {
		if p.continues {
			b.write(" ")
		} else {
			b.end()
			b.newPage = b.newPage || p.newPage && !p.newSheet
			b.title, b.subtitle, b.quote, b.align = p.title, p.subtitle, p.quote, p.align
		}
		for i := 0; i < len(p.text); {
			from := i
			for i < len(p.text) && p.styles[i] == p.styles[from] {
				i++
			}
			b.style = p.styles[from] & (1<<sizeShift - 1)
			b.write(p.text[from:i])
		}
	}
	return b.done()
}

// handleSetFormat changes the look of the pages. Without a body, it goes back to that of the imported file.
func (a *App) handleSetFormat(w http.ResponseWriter, r *http.Request) {
	var f *Format
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&f); err != nil {
		writeError(w, 400, "Formato inválido.")
		return
	}
	if f != nil && !f.valid() {
		writeError(w, 400, "As margens e a letra não cabem neste papel.")
		return
	}
	var err error
	if f == nil {
		_, err = a.db.Exec(`UPDATE books SET format = file_format WHERE id = ?`, r.PathValue("book"))
	} else {
		_, err = a.db.Exec(`UPDATE books SET format = ? WHERE id = ?`, formatJSON(f), r.PathValue("book"))
	}
	if err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 200, r.PathValue("book"))
}

func formatJSON(f *Format) string {
	if f == nil {
		return ""
	}
	text, _ := json.Marshal(f)
	return string(text)
}

func parseFormat(text string) (*Format, error) {
	if text == "" {
		return nil, nil
	}
	f := &Format{}
	return f, errors.Join(json.Unmarshal([]byte(text), f))
}
