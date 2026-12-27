package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// style is the formatting of one byte of text: a flag for each kind and, in the upper bits, the id of
// the sound effect that plays there, the size of the letter and its font (see format.go).
type style uint64

const (
	bold style = 1 << iota
	italic
	underline
	strike
	soundLoops // the effect repeats while these words are on the screen
)

const (
	soundShift = 8
	sizeShift  = 32
	fontShift  = 44
)

func (s style) sound() int { return int(s >> soundShift & (1<<(sizeShift-soundShift) - 1)) }

func (s *style) set(flag style, on bool) {
	if *s &^= flag; on {
		*s |= flag
	}
}

// Pages are stored as HTML with only these tags: p, h2 (chapter title), h3, blockquote, hr (scene break),
// strong, em, u, s, br, span data-sound where a sound effect plays, and span style for letters of another
// size or font. The style attributes hold the alignment and what format.go writes. Everything that reaches the database is written by the functions in this file.
var inlineTags = []struct {
	flag style
	tag  string
}{{bold, "strong"}, {italic, "em"}, {underline, "u"}, {strike, "s"}}

var escapeText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\n", "<br>")

// writeStyled leaves out the size and font given as the usual ones.
func writeStyled(out *strings.Builder, text string, styles []style, usual style) {
	usualFont, usualSize := usual.font(), usual.size()
	at := func(i int) style {
		if i < len(styles) {
			return styles[i]
		}
		return 0
	}
	for from := 0; from < len(text); {
		to := from + 1
		for to < len(text) && at(to) == at(from) {
			to++
		}
		if id := at(from).sound(); id > 0 {
			out.WriteString(`<span data-sound="` + strconv.Itoa(id) + `"`)
			if at(from)&soundLoops != 0 {
				out.WriteString(` data-loop="true"`)
			}
			out.WriteString(">")
		}
		letters := ""
		if look := at(from).letters(); look != 0 && look != usual.letters() {
			letters = strings.Join(letterCSS(look.font(), look.size(), usualFont, usualSize), "; ")
		}
		if letters != "" {
			out.WriteString(`<span style="` + letters + `">`)
		}
		for _, t := range inlineTags {
			if at(from)&t.flag != 0 {
				out.WriteString("<" + t.tag + ">")
			}
		}
		out.WriteString(escapeText.Replace(text[from:to]))
		for i := len(inlineTags) - 1; i >= 0; i-- {
			if at(from)&inlineTags[i].flag != 0 {
				out.WriteString("</" + inlineTags[i].tag + ">")
			}
		}
		if letters != "" {
			out.WriteString("</span>")
		}
		if at(from).sound() > 0 {
			out.WriteString("</span>")
		}
		from = to
	}
}

// A line with only a few ornaments separates two scenes.
var sceneBreak = regexp.MustCompile(`^(?:(?:[*⁂•~#]\s*){1,9}|(?:[-–—_]\s*){3,})$`)

// html writes the paragraph, with its look on paper if the format of the book is given.
func (p para) html(book *Format) string {
	if p.format == nil && sceneBreak.MatchString(p.text) {
		return "<hr>"
	}
	open, end := "<p", "</p>"
	switch {
	case p.title:
		open, end = "<h2", "</h2>"
	case p.subtitle:
		open, end = "<h3", "</h3>"
	case p.quote:
		open, end = "<blockquote><p", "</p></blockquote>"
	}
	var out strings.Builder
	format, usual := "", style(0)
	if p.format != nil {
		format = p.format.css(book, p.title || p.subtitle)
		usual = usual.withFont(p.format.font).withSize(p.format.size)
	}
	out.WriteString(open + blockAttrs(p.align, format, p.continues) + ">")
	styles := p.styles
	if p.format == nil && (p.title || p.subtitle) { // headings are already bold
		styles = make([]style, len(p.styles))
		for i, s := range p.styles {
			styles[i] = s &^ bold
		}
	}
	writeStyled(&out, p.text, styles, usual)
	out.WriteString(end)
	return out.String()
}

func blockAttrs(align, format string, continues bool) string {
	if align != "" {
		align = "text-align: " + align
		if format != "" {
			align += "; "
		}
	}
	attrs := ""
	if align+format != "" {
		attrs = ` style="` + align + format + `"`
	}
	if continues {
		attrs += ` data-continues="true"`
	}
	return attrs
}

// textToHTML gives the pages written before there was formatting their present form.
func textToHTML(text, chapter string) string {
	var out strings.Builder
	for i, block := range manyBlanks.Split(strings.Trim(text, "\n"), -1) {
		if strings.TrimSpace(block) != "" {
			name := strings.TrimSpace(block)
			out.WriteString(para{text: block, title: i == 0 && (name == chapter || isChapterTitle(name))}.html(nil))
		}
	}
	return out.String()
}

var alignment = regexp.MustCompile(`(?i)text-align:\s*(center|right)`)

func alignOf(css string) string {
	if m := alignment.FindStringSubmatch(css); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

func htmlAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// cleanHTML rewrites what the editor sends with the allowed tags only, and returns its plain text too.
func cleanHTML(source string) (clean, plain string, err error) {
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", "", err
	}
	var out strings.Builder
	var texts []string
	var cur strings.Builder
	var styles []style
	var walk func(n *html.Node, s style)
	children := func(n *html.Node, s style) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, s)
		}
	}
	write := func(text string, s style) {
		cur.WriteString(text)
		for range len(text) {
			styles = append(styles, s)
		}
	}
	block := func(tag, attrs string, inside func()) {
		inside()
		out.WriteString("<" + tag + attrs + ">")
		writeStyled(&out, cur.String(), styles, 0)
		out.WriteString("</" + tag + ">")
		texts = append(texts, cur.String())
		cur.Reset()
		styles = styles[:0]
	}
	// Text outside any block, which the editor never sends.
	loose := func() {
		if strings.TrimSpace(cur.String()) != "" {
			block("p", "", func() {})
		}
		cur.Reset()
		styles = styles[:0]
	}
	walk = func(n *html.Node, s style) {
		if n.Type == html.TextNode {
			write(strings.ReplaceAll(n.Data, "\n", " "), s)
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		switch n.DataAtom {
		case atom.Script, atom.Style, atom.Template, atom.Svg, atom.Math, atom.Iframe, atom.Noscript, atom.Textarea, atom.Title:
			return
		case atom.P, atom.H2, atom.H3:
			loose()
			attrs := blockAttrs(alignOf(htmlAttr(n, "style")), formatIn(htmlAttr(n, "style")), n.DataAtom == atom.P && htmlAttr(n, "data-continues") == "true")
			block(n.Data, attrs, func() { children(n, s) })
		case atom.Blockquote:
			loose()
			out.WriteString("<blockquote>")
			children(n, s)
			loose()
			out.WriteString("</blockquote>")
		case atom.Hr:
			loose()
			out.WriteString("<hr>")
			texts = append(texts, "***")
		case atom.Br:
			write("\n", s)
		case atom.Span:
			if id, err := strconv.Atoi(htmlAttr(n, "data-sound")); err == nil && id > 0 && id < 1<<(sizeShift-soundShift) {
				s = s&^((1<<(sizeShift-soundShift)-1)<<soundShift)&^soundLoops | style(id)<<soundShift
				s.set(soundLoops, htmlAttr(n, "data-loop") == "true")
			}
			children(n, s.withLetters(htmlAttr(n, "style")))
		default:
			children(n, s|tagStyle(n.DataAtom))
		}
	}
	for _, n := range nodes {
		walk(n, 0)
	}
	loose()
	return out.String(), strings.TrimSpace(strings.Join(texts, "\n\n")), nil
}

func tagStyle(tag atom.Atom) style {
	switch tag {
	case atom.B, atom.Strong:
		return bold
	case atom.I, atom.Em, atom.Cite, atom.Dfn, atom.Var:
		return italic
	case atom.U, atom.Ins:
		return underline
	case atom.S, atom.Strike, atom.Del:
		return strike
	}
	return 0
}

// tidy collapses the spaces of each line and drops the empty lines around the text, keeping each letter's style.
func tidy(text string, styles []style) (string, []style) {
	var out strings.Builder
	var kept []style
	space := -1 // position of a space not written yet
	lineStart := true
	for i, r := range text {
		if r == '\n' {
			if out.Len() > 0 {
				out.WriteByte('\n')
				kept = append(kept, 0)
			}
			space, lineStart = -1, true
			continue
		}
		if unicode.IsSpace(r) {
			if space < 0 {
				space = i
			}
			continue
		}
		if space >= 0 && !lineStart {
			out.WriteByte(' ')
			kept = append(kept, styles[space])
		}
		space, lineStart = -1, false
		out.WriteRune(r)
		for range utf8.RuneLen(r) {
			kept = append(kept, styles[i])
		}
	}
	tidied := strings.TrimRight(out.String(), "\n")
	return tidied, kept[:len(tidied)]
}
