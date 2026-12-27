package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// para is one paragraph of an imported document. It may hold line breaks (verses, letters).
type para struct {
	text      string
	styles    []style // one per byte of text
	newPage   bool    // starts a new page: a page break or a chapter title in the source
	title     bool    // marked as a chapter title in the source
	subtitle  bool    // a smaller heading
	quote     bool
	align     string      // "center", "right" or "" for the usual
	continues bool        // the rest of a paragraph cut by the end of the previous page
	newSheet  bool        // newPage only because the paper was full
	format    *paraFormat // nil when the source does not say how it looks on paper
	name      string      // of its style in the source
	together  bool        // no space between it and others of the same style
}

// draft is an imported page before it is stored.
type draft struct{ html, text string }

// builder collects paragraphs while a format reader walks its document.
type builder struct {
	paras []para
	cur   strings.Builder
	bytes []style // styles of cur
	style style   // of what is written next
	// About the paragraph being written.
	newPage, newSheet, title, subtitle, quote bool
	align                                     string
	format                                    paraFormat
	name                                      string
	together                                  bool
	// For documents that say how they look on paper: everything is kept, even spaces and empty paragraphs.
	paper bool
	cuts  []cut
}

// cut is a place in the paragraph being written where a page ends.
type cut struct {
	at   int
	hard bool // by a page break, and not because the paper was full
}

// sheet ends the page here, in a document read with its paper.
func (b *builder) sheet(hard bool) {
	at := b.cur.Len()
	if at == 0 && !hard {
		// Word marks the new page after a page break too.
		if !b.newPage && len(b.paras) > 0 && len(b.cuts) == 0 {
			b.newPage, b.newSheet = true, true
		}
		return
	}
	if n := len(b.cuts); n > 0 && b.cuts[n-1].at == at && !hard {
		return
	}
	b.cuts = append(b.cuts, cut{at, hard})
}

// endOnPaper adds the paragraph as it is, in pieces if pages end inside it.
func (b *builder) endOnPaper() {
	text, styles := b.cur.String(), b.bytes
	format := b.format
	p := para{newPage: b.newPage, newSheet: b.newSheet, title: b.title, subtitle: b.subtitle, quote: b.quote,
		align: b.align, format: &format, name: b.name, together: b.together}
	from := 0
	for _, c := range b.cuts {
		at := c.at
		if !c.hard { // never in the middle of a word
			for at < len(text) && at > 0 && text[at] != ' ' && text[at-1] != ' ' && text[at-1] != '\n' {
				at++
			}
			if strings.TrimSpace(text[at:]) == "" || at <= from {
				continue
			}
		}
		head := p
		head.text = strings.TrimRight(text[from:at], " \n")
		head.styles = styles[from:][:len(head.text)]
		b.paras = append(b.paras, head)
		for !c.hard && text[at] == ' ' {
			at++
		}
		p.newPage, p.newSheet, p.continues, from = true, !c.hard, !c.hard, at
	}
	p.text, p.styles = strings.TrimRight(text[from:], " \n"), styles[from:]
	p.styles = p.styles[:len(p.text)]
	b.newPage, b.newSheet = false, false
	if p.text == "" && p.newPage && len(b.cuts) > 0 {
		b.newPage = true // nothing after the page break: the next paragraph starts the page
	} else {
		b.paras = append(b.paras, p)
	}
	b.cur.Reset()
	b.bytes, b.cuts = nil, nil
	b.title, b.subtitle, b.quote, b.align = false, false, false, ""
	b.format, b.name, b.together = paraFormat{}, "", false
}

func (b *builder) write(s string) {
	b.cur.WriteString(s)
	for range len(s) {
		b.bytes = append(b.bytes, b.style)
	}
}

func (b *builder) end() {
	if b.paper {
		b.endOnPaper()
		return
	}
	text, styles := tidy(b.cur.String(), b.bytes)
	b.cur.Reset()
	b.bytes = nil
	// A blank line made with two line breaks separates paragraphs too.
	for text != "" {
		part, rest, _ := strings.Cut(text, "\n\n")
		b.paras = append(b.paras, para{text: part, styles: styles[:len(part)], newPage: b.newPage,
			title: b.title, subtitle: b.subtitle, quote: b.quote, align: b.align})
		b.newPage = false
		text = strings.TrimLeft(rest, "\n")
		styles = styles[len(styles)-len(text):]
	}
	b.title, b.subtitle, b.quote, b.align = false, false, false, ""
}

func (b *builder) pageBreak() {
	b.end()
	b.newPage = true
}

// chapter marks what is written next as the title of a chapter.
func (b *builder) chapter() {
	b.pageBreak()
	b.title = true
}

func (b *builder) done() []para {
	if !b.paper || b.cur.Len() > 0 {
		b.end()
	}
	// Word leaves out the space between paragraphs of the same style when their style says so.
	for i := 1; i < len(b.paras); i++ {
		if p, next := &b.paras[i-1], &b.paras[i]; p.format != nil && p.name == next.name {
			if p.together {
				p.format.after = 0
			}
			if next.together {
				next.format.before = 0
			}
		}
	}
	return b.paras
}

// How much text fits a page sheet, from .sheet and .prose in globals.css.
const (
	pageLines = 27
	lineChars = 55
)

// "Parte" and "part" are also everyday words, so those need a number after them.
var chapterTitle = regexp.MustCompile(`(?i)^((cap[íi]tulo|chapter|pr[óo]logo|prologue|ep[íi]logo|epilogue)|` +
	`(parte|part)\s+(\d+|[ivx]+|uma?|dois|duas|tr[êe]s|quatro|cinco|one|two|three|four|five))([\s:.–—-].*)?$`)

func isChapterTitle(text string) bool {
	return utf8.RuneCountInString(text) <= 60 && !strings.HasSuffix(text, ",") && chapterTitle.MatchString(text) &&
		(strings.ContainsAny(text[:1], "CPE") || strings.ToUpper(text) == text)
}

func newDraft(page []para, book *Format) (d draft) {
	for i, p := range page {
		if i > 0 {
			d.text += "\n\n"
		}
		d.html += p.html(book)
		d.text += p.text
	}
	return d
}

func paginate(paras []para) []draft {
	var pages []draft
	var page []para
	used := 0
	flush := func() {
		if len(page) > 0 {
			pages = append(pages, newDraft(page, nil))
		}
		page, used = nil, 0
	}
	afterTitle := false
	for _, p := range paras {
		p.title = p.title || !p.subtitle && isChapterTitle(p.text)
		// Titles in a row (part + chapter, a table of contents) stay together.
		if p.newPage || p.title && !afterTitle {
			flush()
		}
		afterTitle = p.title
		for {
			margin := p.margin()
			need := countLines(p.text) + margin
			if used+need <= pageLines {
				page = append(page, p)
				used += need
				break
			}
			// Keep paragraphs whole, unless that would leave a big hole at the end of the page.
			if used >= pageLines*2/3 {
				flush()
				continue
			}
			head, tail := splitText(p.text, pageLines-used-margin)
			first := p
			first.text, first.styles = head, p.styles[:min(len(head), len(p.styles))]
			page = append(page, first)
			flush()
			p.styles = p.styles[max(0, len(p.styles)-len(tail)):]
			p.text, p.continues = tail, !p.title && !p.subtitle && !p.quote
		}
	}
	flush()
	return pages
}

// margin is how many lines of blank space the paragraph brings with it.
func (p para) margin() int {
	switch {
	case p.title:
		return 4
	case p.subtitle, p.quote, sceneBreak.MatchString(p.text):
		return 2
	}
	return 0
}

// wrap returns where each line of text starts when it is broken between words, as the browser does.
func wrap(text string) []int {
	starts := []int{0}
	column, wordStart, wordLen := 0, 0, 0
	for i, r := range text {
		switch r {
		case '\n':
			starts = append(starts, i+1)
			column, wordStart, wordLen = 0, i+1, 0
			continue
		case ' ':
			column++
			wordStart, wordLen = i+1, 0
			continue
		}
		if column >= lineChars {
			if wordLen >= lineChars { // one endless word
				wordStart, wordLen = i, 0
			}
			starts = append(starts, wordStart)
			column = wordLen
		}
		column++
		wordLen++
	}
	return starts
}

func countLines(text string) int { return len(wrap(text)) }

// splitText cuts text so the head fits in the given lines: after a sentence if possible, else between words.
func splitText(text string, lines int) (head, tail string) {
	starts := wrap(text)
	if len(starts) <= lines {
		return text, ""
	}
	limit := starts[lines]
	fits := text[:limit]
	cut := -1
	for _, end := range []string{". ", "! ", "? ", "… ", ".” ", "\n"} {
		if i := strings.LastIndex(fits, end); i >= 0 {
			cut = max(cut, i+len(end))
		}
	}
	if cut < limit/2 {
		cut = strings.LastIndexAny(fits, " \n") + 1
	}
	if cut <= 0 {
		cut = limit // one endless word
	}
	return strings.TrimSpace(text[:cut]), strings.TrimSpace(text[cut:])
}
