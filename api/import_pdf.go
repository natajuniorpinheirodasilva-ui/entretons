package main

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/klippa-app/go-pdfium"
	pdferrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
)

// PDFium runs as WebAssembly, so no C compiler is needed. Starting it takes a moment: done on first use.
var pdfPool = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{MinIdle: 0, MaxIdle: 1, MaxTotal: 2})
})

type pdfGlyph struct {
	text                     string
	style                    style
	left, right, top, bottom float64
}

type pdfLine struct {
	text                     string
	styles                   []style // one per byte of text
	left, right, top, bottom float64 // in points, y grows downwards
	base                     float64 // where the letters stand
	firstWord                float64 // width of the first word
	hyphen                   bool    // ends in a word cut by the line break
}

type pdfPage struct {
	lines         []pdfLine
	width, height float64
}

func readPDF(data []byte) ([]para, *Format, error) {
	pool, err := pdfPool()
	if err != nil {
		return nil, nil, err
	}
	pdf, err := pool.GetInstance(time.Minute)
	if err != nil {
		return nil, nil, err
	}
	defer pdf.Close()
	doc, err := pdf.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdferrors.ErrPassword) {
		return nil, nil, errProtected
	}
	if err != nil {
		return nil, nil, err
	}
	count, err := pdf.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return nil, nil, err
	}
	pages := make([]pdfPage, count.PageCount)
	for i := range pages {
		ref := requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}
		size, err := pdf.GetPageSize(&requests.GetPageSize{Page: ref})
		if err != nil {
			return nil, nil, err
		}
		text, err := pdf.GetPageTextStructured(&requests.GetPageTextStructured{Page: ref, Mode: requests.GetPageTextStructuredModeChars, CollectFontInformation: true})
		if err != nil {
			return nil, nil, err
		}
		pages[i].width, pages[i].height = size.Width, size.Height
		var glyphs []pdfGlyph
		endLine := func(hyphen bool) {
			if line, ok := newPDFLine(glyphs, hyphen); ok {
				pages[i].lines = append(pages[i].lines, line)
			}
			glyphs = glyphs[:0]
		}
		for _, c := range text.Chars {
			switch c.Text {
			case "\r", "\x00", "":
			case "\n":
				endLine(false)
			case "\x02", "\uFFFE": // PDFium's mark for a hyphen at the end of a line
				glyphs = append(glyphs, pdfGlyph{"-", pdfStyle(c), c.PointPosition.Left, c.PointPosition.Right, size.Height - c.PointPosition.Top, size.Height - c.PointPosition.Bottom})
				endLine(true)
			default:
				glyphs = append(glyphs, pdfGlyph{c.Text, pdfStyle(c), c.PointPosition.Left, c.PointPosition.Right, size.Height - c.PointPosition.Top, size.Height - c.PointPosition.Bottom})
			}
		}
		endLine(false)
	}
	paras, paper := joinPDFLines(pages)
	return onPaper(paras, paper, nil)
}

// pdfStyle goes by the name of the font ("Garamond-BoldItalic"): a PDF does not say it any other way.
func pdfStyle(c *responses.GetPageTextStructuredChar) (s style) {
	if c.FontInformation == nil {
		return 0
	}
	name := strings.ToLower(c.FontInformation.Name)
	s.set(bold, strings.Contains(name, "bold") || strings.Contains(name, "black") || strings.Contains(name, "heavy"))
	s.set(italic, strings.Contains(name, "italic") || strings.Contains(name, "oblique"))
	size := c.FontInformation.Size
	if size*2 != math.Trunc(size*2) { // it is rounded to pixels too: 11.25 is 11
		size = math.Round(size)
	}
	return s.withSize(size).withFont(pdfFont(c.FontInformation.Name))
}

var (
	subset    = regexp.MustCompile(`^[A-Z]{6}\+`)
	fontLook  = regexp.MustCompile(`(?i)[-, ]*(ps)?(mt)?[-, ]*(bold|black|heavy|semi|demi|italic|oblique|regular|roman|normal|medium|light|book)*(ps)?(mt)?$`)
	wordStart = regexp.MustCompile(`([\p{Ll}])(\p{Lu})`)
)

// pdfFont finds the name people know: "ABCDEF+TimesNewRomanPS-BoldMT" is "Times New Roman".
func pdfFont(name string) string {
	name = subset.ReplaceAllString(name, "")
	if short := fontLook.ReplaceAllString(name, ""); short != "" {
		name = short
	}
	return wordStart.ReplaceAllString(name, "$1 $2")
}

func newPDFLine(glyphs []pdfGlyph, hyphen bool) (line pdfLine, ok bool) {
	line = pdfLine{left: math.Inf(1), top: math.Inf(1), hyphen: hyphen}
	for _, g := range glyphs {
		if strings.TrimSpace(g.text) != "" {
			line.left, line.right = min(line.left, g.left), max(line.right, g.right)
			line.top, line.bottom = min(line.top, g.top), max(line.bottom, g.bottom)
		}
	}
	var bases []float64
	for _, g := range glyphs {
		if strings.Contains("aeimnorsuvxzAEFHILMNT", g.text) {
			bases = append(bases, g.bottom)
		}
	}
	if line.base = line.bottom; len(bases) > 0 {
		line.base = percentile(bases, 0.5)
	}
	var spaces []float64
	for i := 1; i < len(glyphs)-1; i++ {
		if glyphs[i].text == " " {
			spaces = append(spaces, glyphs[i+1].left-glyphs[i-1].right)
		}
	}
	space := percentile(spaces, 0.5)
	var text strings.Builder
	write := func(s string, look style) {
		text.WriteString(s)
		for range len(s) {
			line.styles = append(line.styles, look)
		}
	}
	var prev *pdfGlyph // nil after a space
	for i := range glyphs {
		g := &glyphs[i]
		if strings.TrimSpace(g.text) == "" {
			write(" ", g.style)
			prev = nil
			continue
		}
		// PDFium sometimes misses a space; a gap as wide as the others in the line gives it away.
		if prev != nil && space > 0 && isWordGlyph(prev.text) && isWordGlyph(g.text) && g.left-prev.right > 0.95*space {
			write(" ", g.style)
		}
		write(g.text, g.style)
		if !strings.Contains(strings.TrimSpace(text.String()), " ") {
			line.firstWord = g.right - line.left
		}
		prev = g
	}
	line.text = strings.TrimSpace(text.String())
	start := strings.Index(text.String(), line.text)
	line.styles = line.styles[start : start+len(line.text)]
	return line, line.text != ""
}

func isWordGlyph(s string) bool { return unicode.IsLetter([]rune(s)[0]) }

var (
	pageNumber = regexp.MustCompile(`(?i)^[-–—\s]*(p[áa]g(ina|\.)?\s*|page\s*)?(\d{1,4}|[ivxlc]{1,7})(\s*(/|de|of)\s*\d{1,4})?[-–—\s]*$`)
	digits     = regexp.MustCompile(`\d+`)
)

// dropMargins removes page numbers and running headers: lines near the edge that repeat across pages.
func dropMargins(pages []pdfPage) {
	atEdge := func(p pdfPage, l pdfLine) bool { return l.bottom < p.height*0.12 || l.top > p.height*0.88 }
	key := func(l pdfLine) string { return strings.TrimSpace(digits.ReplaceAllString(l.text, "")) }
	seen := map[string]int{}
	for _, p := range pages {
		for _, l := range p.lines {
			if atEdge(p, l) {
				seen[key(l)]++
			}
		}
	}
	for i, p := range pages {
		pages[i].lines = slices.DeleteFunc(p.lines, func(l pdfLine) bool {
			return atEdge(p, l) && (pageNumber.MatchString(l.text) || seen[key(l)] >= 3)
		})
	}
}

// joinPDFLines rebuilds paragraphs. A PDF only stores lines at positions, so this reads the layout.
func joinPDFLines(pages []pdfPage) ([]para, Format) {
	dropMargins(pages)

	var widths, gaps []float64
	lefts := make([]float64, len(pages))
	for i, p := range pages {
		if len(p.lines) == 0 {
			continue
		}
		votes := map[float64]int{}
		right := 0.0
		for j, l := range p.lines {
			votes[math.Round(l.left/2)*2]++
			right = max(right, l.right)
			if j > 0 && l.base > p.lines[j-1].base {
				gaps = append(gaps, l.base-p.lines[j-1].base)
			}
		}
		best := 0
		for left, n := range votes {
			if n > best || n == best && left < lefts[i] {
				best, lefts[i] = n, left
			}
		}
		widths = append(widths, right-lefts[i])
	}
	width, leading := percentile(widths, 0.9), percentile(gaps, 0.5)
	// Positions come rounded to pixels: the average of the usual gaps is closer to the truth.
	sum, n := 0.0, 0.0
	for _, gap := range gaps {
		if math.Abs(gap-leading) < 0.08*leading {
			sum, n = sum+gap, n+1
		}
	}
	if n > 0 {
		leading = sum / n
	}

	b := &builder{paper: true}
	paper := pdfPaper(pages, lefts, width)
	// The lines of each paragraph say how it looks once it is over.
	var lines []pdfLine
	gap := 0.0 // from the line before it, 0 at the top of a page
	var spaces []pdfSpace
	end := func() {
		inner := 0.0
		for i := 1; i < len(lines); i++ {
			if d := lines[i].base - lines[i-1].base; d > 0 { // not the next page
				inner = d
				if i > 1 {
					break
				}
			}
		}
		b.pdfParagraph(lines, width)
		b.end()
		if n := len(b.paras); n > 0 {
			spaces = append(spaces, pdfSpace{b.paras[n-1].format, gap, inner})
		}
		lines = lines[:0]
	}
	var prev *pdfLine
	prevPage := 0
	for i := range pages {
		for j := range pages[i].lines {
			l := &pages[i].lines[j]
			if prev == nil {
				b.writeLine(l)
				lines = append(lines, l.from(lefts[i]))
				prev, prevPage = l, i
				continue
			}
			free := lefts[prevPage] + width - prev.right
			indent, prevIndent := l.left-lefts[i], prev.left-lefts[prevPage]
			slack := 0.3 * leading
			breaks := !prev.hyphen && (l.firstWord+slack < free || // it would have fit above, so the break is on purpose
				// Two indented lines in a row: one-line paragraphs, or a quote that goes on.
				indent > 0.6*leading && (indent-prevIndent > 0.4*leading || sentenceEnd.MatchString(prev.text)) ||
				i == prevPage && l.base-prev.base > 1.45*leading)
			switch {
			case breaks:
				end()
				if gap = 0; i == prevPage {
					gap = l.base - prev.base
				} else {
					// A page left mostly empty is the end of a chapter.
					b.newPage, b.newSheet = true, prev.bottom >= pages[prevPage].height*0.6
				}
				b.writeLine(l)
			default:
				joinLine(b, l, i != prevPage)
			}
			lines = append(lines, l.from(lefts[i]))
			prev, prevPage = l, i
		}
	}
	end()
	setPDFSpaces(spaces, leading)
	return b.done(), paper
}

// pdfSpace is what the page shows of the heights in a paragraph: gap from the line above it, and inner
// between its own lines, 0 when it has only one.
type pdfSpace struct {
	format     *paraFormat
	gap, inner float64
}

// setPDFSpaces tells the height of the lines from the space between paragraphs. One with a single line
// is taken to have the lines of its neighbours.
func setPDFSpaces(spaces []pdfSpace, leading float64) {
	last := 0.0
	for i := range spaces {
		if spaces[i].inner > 0 {
			last = spaces[i].inner
		} else {
			spaces[i].inner = last
		}
	}
	for i := len(spaces) - 1; i >= 0; i-- {
		s := &spaces[i]
		if s.inner == 0 {
			s.inner = last
		}
		if s.inner == 0 {
			s.inner = leading
		}
		last = s.inner
		if s.format.exact = math.Round(s.inner*4) / 4; s.format.size > s.inner {
			s.format.exact = s.format.size * 1.2
		}
	}
	for i, s := range spaces {
		if s.gap > 0 && i > 0 {
			s.format.before = max(0, math.Round((s.gap-(s.format.exact+spaces[i-1].format.exact)/2)*2)/2)
			if s.format.before < 1 {
				s.format.before = 0
			}
		}
	}
}

// from measures the line from the margin of its page.
func (l pdfLine) from(left float64) pdfLine {
	l.left, l.right = l.left-left, l.right-left
	return l
}

func pdfPaper(pages []pdfPage, lefts []float64, width float64) Format {
	var widths, heights, tops, bottoms, margins []float64
	for i, p := range pages {
		if len(p.lines) == 0 {
			continue
		}
		widths, heights, margins = append(widths, p.width), append(heights, p.height), append(margins, lefts[i])
		tops = append(tops, p.lines[0].top)
		bottoms = append(bottoms, p.height-p.lines[len(p.lines)-1].bottom)
	}
	f := Format{Width: percentile(widths, 0.5), Height: percentile(heights, 0.5), Left: percentile(margins, 0.5), Fixed: true}
	f.Top, f.Bottom = max(0, percentile(tops, 0.05)-3), max(0, percentile(bottoms, 0.05)-5)
	f.Right = max(0, f.Width-f.Left-width)
	return f
}

// pdfParagraph finds out how the paragraph being written looks from where its lines are.
func (b *builder) pdfParagraph(lines []pdfLine, width float64) {
	if len(lines) == 0 {
		return
	}
	votes := map[style]int{}
	for _, s := range b.bytes {
		votes[s.letters()]++
	}
	usual := most(votes, 0)
	f := paraFormat{font: usual.font(), size: usual.size(), line: 1, align: "left"}
	centered, full, right := true, true, true
	for i, l := range lines {
		free := width - l.right
		centered = centered && math.Abs(l.left-free) < 6 && l.left > 12
		right = right && math.Abs(free) < 2.5 && l.left > 0.3*width
		full = full && (i == len(lines)-1 || math.Abs(free) < 2.5)
	}
	switch first := lines[0]; {
	case centered:
		b.align = "center"
	case right:
		b.align = "right"
	case len(lines) == 1:
		f.indent = max(0, first.left)
		f.align = "" // cannot tell
	default:
		f.start = max(0, lines[1].left)
		f.indent = first.left - f.start
		if full {
			f.align = "justify"
		}
	}
	round := func(v *float64) {
		if *v = math.Round(*v*2) / 2; math.Abs(*v) < 2 {
			*v = 0
		}
	}
	round(&f.indent)
	round(&f.start)
	b.format = f
}

var (
	sentenceEnd  = regexp.MustCompile(`[.!?…:]["”»’)]*$`)
	pronoun      = regexp.MustCompile(`^lhes?\b`)
	pronounAfter = regexp.MustCompile(`[áâéêíóôú]-$`)
	pronounLo    = regexp.MustCompile(`^l[oa]s?\b`)
)

// joinLine continues a paragraph, undoing hyphenation: "cami-" + "nho" is "caminho", but "disse-" + "lhe" keeps its hyphen.
// newSheet says that the line is on another page.
func joinLine(b *builder, line *pdfLine, newSheet bool) {
	next := line.text
	text := b.cur.String()
	before := []rune(strings.TrimSuffix(text, "-"))
	first := []rune(next)[0]
	switch {
	case !strings.HasSuffix(text, "-") || len(before) == 0 || !unicode.IsLetter(before[len(before)-1]):
		b.write(" ")
	case unicode.IsLower(first) && !pronoun.MatchString(next) && !(pronounAfter.MatchString(text) && pronounLo.MatchString(next)):
		b.cur.Reset()
		b.cur.WriteString(string(before))
		b.bytes = b.bytes[:b.cur.Len()]
	}
	if newSheet {
		b.sheet(false) // after the word, when the end of the page cuts it
	}
	b.writeLine(line)
}

func (b *builder) writeLine(l *pdfLine) {
	b.cur.WriteString(l.text)
	b.bytes = append(b.bytes, l.styles...)
	b.style = l.styles[len(l.styles)-1] // for the space before the next line
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[int(p*float64(len(values)-1))]
}
