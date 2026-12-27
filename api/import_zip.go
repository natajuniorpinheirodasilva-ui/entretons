package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// Text inside one zip entry may not unpack past this, so a small file cannot exhaust the memory.
const maxEntryBytes = 128 << 20

// readZipped reads the formats that are zip files inside: docx, odt and epub.
func readZipped(data []byte) ([]para, *Format, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, err
	}
	for _, f := range z.File {
		switch f.Name {
		case "word/document.xml":
			return readDOCX(z)
		case "content.xml":
			return readODT(z)
		case "META-INF/container.xml":
			return withoutPaper(readEPUB(z))
		}
	}
	return nil, nil, errUnsupported
}

func readEntry(z *zip.Reader, name string) ([]byte, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxEntryBytes+1))
	if err == nil && len(data) > maxEntryBytes {
		err = importError("Este arquivo é grande demais para importar.")
	}
	return data, err
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// walkXML calls start (which returns false to skip an element with all its content), end and text in order.
func walkXML(data []byte, start func(xml.StartElement) bool, end func(string), text func(string)) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = charset.NewReaderLabel
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if !start(t) {
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			end(t.Name.Local)
		case xml.CharData:
			text(string(t))
		}
	}
}

func isOn(v string) bool { return v != "0" && v != "false" && v != "off" }

// look is the formatting a document style, or a piece of text, gives. Flags outside "defined" are inherited.
type look struct {
	defined, on style
	align       string // "", "left", "center", "right" or "justify"
	parent      string
	font        string
	sized       uint16 // which of the sizes are defined
	sizes       [measures]float64
}

// Measures of the text and of the paragraph, in points except for the first ones.
const (
	lineTimes = iota // height of the lines, times the natural one
	together         // 1: no space between paragraphs of the same style
	letterSize
	lineExact
	firstIndent
	startIndent
	endIndent
	spaceBefore
	spaceAfter
	measures
)

func (l *look) measure(which int, value float64) {
	l.sized |= 1 << which
	l.sizes[which] = value
}

func (l *look) set(flag style, on bool) {
	l.defined |= flag
	l.on.set(flag, on)
}

// over applies l on top of what it inherits.
func (l look) over(base look) look {
	base.on = base.on&^l.defined | l.on
	base.defined |= l.defined
	if l.align != "" {
		base.align = l.align
	}
	if l.font != "" {
		base.font = l.font
	}
	for i, v := range l.sizes {
		if l.sized>>i&1 != 0 {
			base.measure(i, v)
		}
	}
	return base
}

func resolve(looks map[string]look, name string) look {
	var chain []look
	for len(chain) < 20 { // a broken file could go in circles
		l, ok := looks[name]
		if !ok {
			break
		}
		chain = append(chain, l)
		name = l.parent
	}
	var out look
	for _, l := range slices.Backward(chain) {
		out = l.over(out)
	}
	return out
}

// letters is the look of a piece of text.
func (l look) letters() style {
	return l.on.withSize(l.sizes[letterSize]).withFont(l.font)
}

// paragraph gives the paragraph being written its look: l, and mark for the letters of an empty one.
func (b *builder) paragraph(l, mark look) {
	b.setAlign(l.align)
	// The size most of its text has, which gives the height of its lines.
	votes := map[style]int{}
	for _, s := range b.bytes {
		votes[s.letters()]++
	}
	usual := most(votes, mark.letters().letters())
	b.format = paraFormat{font: usual.font(), size: usual.size(), line: l.sizes[lineTimes], exact: l.sizes[lineExact], align: "left",
		indent: l.sizes[firstIndent], start: l.sizes[startIndent], end: l.sizes[endIndent],
		before: l.sizes[spaceBefore], after: l.sizes[spaceAfter]}
	if l.align == "justify" {
		b.format.align = "justify"
	}
	b.together = l.sizes[together] != 0
}

func (b *builder) setAlign(align string) {
	if align == "left" || align == "justify" {
		align = ""
	}
	b.align = align
}

// docxProperty reads one formatting element, wherever it appears.
func docxProperty(l *look, t xml.StartElement) {
	on := isOn(attr(t, "val"))
	switch t.Name.Local {
	case "b":
		l.set(bold, on)
	case "i":
		l.set(italic, on)
	case "strike", "dstrike":
		l.set(strike, on)
	case "u":
		l.set(underline, attr(t, "val") != "none")
	case "jc":
		switch attr(t, "val") {
		case "center":
			l.align = "center"
		case "right", "end":
			l.align = "right"
		case "both", "distribute":
			l.align = "justify"
		default:
			l.align = "left"
		}
	case "sz":
		if v, ok := twentieths(t, "val"); ok {
			l.measure(letterSize, v*10)
		}
	case "contextualSpacing":
		l.measure(together, map[bool]float64{true: 1}[on])
	case "ind":
		for _, name := range []string{"left", "start"} {
			if v, ok := twentieths(t, name); ok {
				l.measure(startIndent, v)
			}
		}
		for _, name := range []string{"right", "end"} {
			if v, ok := twentieths(t, name); ok {
				l.measure(endIndent, v)
			}
		}
		if v, ok := twentieths(t, "firstLine"); ok {
			l.measure(firstIndent, v)
		}
		if v, ok := twentieths(t, "hanging"); ok {
			l.measure(firstIndent, -v)
		}
	case "spacing":
		if v, ok := twentieths(t, "before"); ok {
			l.measure(spaceBefore, v)
		}
		if v, ok := twentieths(t, "after"); ok {
			l.measure(spaceAfter, v)
		}
		if v, ok := twentieths(t, "line"); ok && v > 0 {
			switch rule := attr(t, "lineRule"); {
			case rule == "exact", rule == "atLeast" && v > 16: // smaller ones rarely matter
				l.measure(lineExact, v)
			case rule == "atLeast":
				l.measure(lineTimes, 1)
				l.measure(lineExact, 0)
			default:
				l.measure(lineTimes, v/12)
				l.measure(lineExact, 0)
			}
		}
	}
}

// twentieths reads a measure in twentieths of a point.
func twentieths(t xml.StartElement, name string) (float64, bool) {
	v, err := strconv.ParseFloat(attr(t, name), 64)
	return v / 20, err == nil && v > -20000 && v < 60000
}

// docxFonts gives the names of the fonts of the theme, "minor" for text and "major" for titles.
func docxFonts(z *zip.Reader) map[string]string {
	names := map[string]string{}
	theme, err := readEntry(z, "word/theme/theme1.xml")
	if err != nil {
		return names
	}
	part := ""
	walkXML(theme, func(t xml.StartElement) bool {
		switch t.Name.Local {
		case "minorFont":
			part = "minor"
		case "majorFont":
			part = "major"
		case "latin":
			if part != "" && names[part] == "" {
				names[part] = attr(t, "typeface")
			}
		}
		return true
	}, func(name string) {
		if name == "minorFont" || name == "majorFont" {
			part = ""
		}
	}, func(string) {})
	return names
}

func readDOCX(z *zip.Reader) ([]para, *Format, error) {
	doc, err := readEntry(z, "word/document.xml")
	if err != nil {
		return nil, nil, err
	}
	theme := docxFonts(z)
	property := func(l *look, t xml.StartElement) {
		if t.Name.Local == "rFonts" {
			if name := theme[attr(t, "asciiTheme")[:min(5, len(attr(t, "asciiTheme")))]]; name != "" {
				l.font = name
			} else if name := attr(t, "ascii"); name != "" {
				l.font = name
			}
		}
		docxProperty(l, t)
	}
	// What Word does when the file does not say.
	defaults := look{font: "Times New Roman"}
	defaults.measure(lineTimes, 1)
	defaults.measure(letterSize, 10)
	// Style ids are translated ("Ttulo1"), names are not ("heading 1").
	level := map[string]string{}
	looks := map[string]look{}
	normal := "" // the style of paragraphs that name none
	if styles, err := readEntry(z, "word/styles.xml"); err == nil {
		id := ""
		inDefaults := false
		var cur look
		walkXML(styles, func(t xml.StartElement) bool {
			switch t.Name.Local {
			case "tblStylePr":
				return false
			case "docDefaults":
				inDefaults = true
			case "style":
				id, cur = attr(t, "styleId"), look{}
				if attr(t, "type") == "paragraph" && attr(t, "default") != "" && isOn(attr(t, "default")) {
					normal = id
				}
			case "name":
				level[id] = strings.ToLower(attr(t, "val"))
			case "basedOn":
				cur.parent = attr(t, "val")
			}
			if inDefaults {
				property(&defaults, t)
			} else {
				property(&cur, t)
			}
			return true
		}, func(name string) {
			if name == "style" {
				looks[id] = cur
			}
			inDefaults = inDefaults && name != "docDefaults"
		}, func(string) {})
	}

	paper := Format{Width: 595.3, Height: 841.9, Top: 70.85, Right: 85.05, Bottom: 70.85, Left: 85.05}
	b := &builder{paper: true}
	inText, inPPr, inMark := false, false, false
	var paraStyle string
	var paraLook, runLook, markLook look // set directly on the paragraph, on the run and on the end of the paragraph
	styleLook := func() look { return resolve(looks, paraStyle).over(defaults) }
	var runStyle string
	newParagraph := func() { paraStyle, paraLook, markLook = normal, look{}, look{} }
	newParagraph()
	tabs := 0 // at the start of the paragraph, where they make an indent
	sheets := false
	err = walkXML(doc, func(t xml.StartElement) bool {
		switch t.Name.Local {
		case "del", "moveFrom", "Fallback": // tracked deletions, and copies of content for old Word versions
			return false
		case "pPrChange", "rPrChange": // the formatting before a tracked change
			return false
		case "pPr":
			inPPr = true
		case "rPr":
			inMark = inPPr // there it formats the paragraph mark, not the text
		case "r":
			runStyle, runLook = "", look{}
		case "rStyle":
			runStyle = attr(t, "val")
		case "t":
			inText = true
			b.style = runLook.over(resolve(looks, runStyle).over(styleLook())).letters()
		case "tab":
			if !inPPr && b.cur.Len() == 0 {
				tabs++
			} else if !inPPr {
				b.write(" ")
			}
		case "noBreakHyphen":
			b.write("-")
		case "br", "cr":
			if attr(t, "type") == "page" {
				b.sheet(true)
			} else {
				b.write("\n")
			}
		case "lastRenderedPageBreak": // where Word itself ended the page
			sheets = true
			b.sheet(false)
		case "pgSz":
			if w, ok := twentieths(t, "w"); ok {
				paper.Width = w
			}
			if h, ok := twentieths(t, "h"); ok {
				paper.Height = h
			}
		case "pgMar":
			for name, side := range map[string]*float64{"top": &paper.Top, "right": &paper.Right, "bottom": &paper.Bottom, "left": &paper.Left} {
				if v, ok := twentieths(t, name); ok {
					*side = math.Abs(v)
				}
			}
			if v, ok := twentieths(t, "gutter"); ok {
				paper.Left += v
			}
		case "pStyle":
			paraStyle = attr(t, "val")
		case "pageBreakBefore":
			b.newPage = b.newPage || isOn(attr(t, "val"))
		default:
			if inMark {
				property(&markLook, t)
			} else if inPPr {
				property(&paraLook, t)
			} else {
				property(&runLook, t)
			}
		}
		return true
	}, func(name string) {
		switch name {
		case "t":
			inText = false
		case "rPr":
			inMark = false
		case "pPr":
			inPPr = false
		case "p":
			switch name := level[paraStyle]; {
			case name == "heading 1":
				b.title = true
			case strings.HasPrefix(name, "heading "):
				b.subtitle = true
			case name == "quote" || name == "intense quote":
				b.quote = true
			}
			l := paraLook.over(styleLook())
			b.paragraph(l, markLook.over(l))
			b.format.indent += 35.4 * float64(tabs)
			b.name = paraStyle
			b.end()
			tabs = 0
			newParagraph()
		}
	}, func(s string) {
		if inText {
			b.write(s)
		}
	})
	paras := b.done()
	paper.Fixed = sheets
	return onPaper(paras, paper, err)
}

func onPaper(paras []para, paper Format, err error) ([]para, *Format, error) {
	paper = usual(paras, paper)
	if err != nil || !paper.valid() {
		return plain(paras), nil, err
	}
	return paras, &paper, nil
}

// readODTStyles collects the styles of a part of the file, and which of them start a new page.
func readODTStyles(looks map[string]look, breaks map[string]bool, fonts map[string]string) func(xml.StartElement) {
	name := ""
	return func(t xml.StartElement) {
		switch t.Name.Local {
		case "font-face":
			fonts[attr(t, "name")] = strings.Trim(attr(t, "font-family"), "'")
			return
		case "default-style": // what the others start from
			if name = ""; attr(t, "family") == "paragraph" {
				name = odtDefaults
				looks[name] = look{}
			}
			return
		case "style":
			name = attr(t, "name")
			looks[name] = look{parent: attr(t, "parent-style-name")}
			return
		case "paragraph-properties", "text-properties":
		default:
			return
		}
		l, ok := looks[name]
		if !ok {
			return // the defaults of something else
		}
		for _, a := range t.Attr {
			switch a.Name.Local {
			case "break-before":
				if a.Value == "page" {
					breaks[name] = true
				}
			case "text-align":
				l.align = "left"
				if a.Value == "center" {
					l.align = "center"
				} else if a.Value == "end" || a.Value == "right" {
					l.align = "right"
				} else if a.Value == "justify" {
					l.align = "justify"
				}
			case "font-size":
				if v, ok := odtLength(a.Value); ok {
					l.measure(letterSize, v)
				}
			case "font-name":
				l.font = fonts[a.Value]
			case "font-family":
				l.font = strings.Trim(a.Value, "'")
			case "text-indent":
				if v, ok := odtLength(a.Value); ok {
					l.measure(firstIndent, v)
				}
			case "margin-left":
				if v, ok := odtLength(a.Value); ok {
					l.measure(startIndent, v)
				}
			case "margin-right":
				if v, ok := odtLength(a.Value); ok {
					l.measure(endIndent, v)
				}
			case "margin-top":
				if v, ok := odtLength(a.Value); ok {
					l.measure(spaceBefore, v)
				}
			case "margin-bottom":
				if v, ok := odtLength(a.Value); ok {
					l.measure(spaceAfter, v)
				}
			case "contextual-spacing":
				l.measure(together, map[bool]float64{true: 1}[isOn(a.Value)])
			case "line-height":
				if percent, err := strconv.ParseFloat(strings.TrimSuffix(a.Value, "%"), 64); err == nil && percent > 0 {
					l.measure(lineTimes, percent/100)
					l.measure(lineExact, 0)
				} else if v, ok := odtLength(a.Value); ok && v > 0 {
					l.measure(lineExact, v)
				} else {
					l.measure(lineTimes, 1)
					l.measure(lineExact, 0)
				}
			case "font-weight":
				l.set(bold, isBold(a.Value))
			case "font-style":
				l.set(italic, a.Value == "italic" || a.Value == "oblique")
			case "text-underline-style":
				l.set(underline, a.Value != "none")
			case "text-line-through-style":
				l.set(strike, a.Value != "none")
			}
		}
		looks[name] = l
	}
}

const odtDefaults = "\x00default"

// odtLength reads "1.25cm" in points.
func odtLength(text string) (float64, bool) {
	for unit, size := range map[string]float64{"pt": 1, "in": 72, "cm": 72 / 2.54, "mm": 7.2 / 2.54, "pc": 12} {
		if number, ok := strings.CutSuffix(text, unit); ok {
			v, err := strconv.ParseFloat(number, 64)
			return v * size, err == nil && math.Abs(v*size) < 3000
		}
	}
	return 0, false
}

func isBold(weight string) bool {
	n, err := strconv.Atoi(weight)
	return weight == "bold" || weight == "bolder" || err == nil && n >= 600
}

func readODT(z *zip.Reader) ([]para, *Format, error) {
	doc, err := readEntry(z, "content.xml")
	if err != nil {
		return nil, nil, err
	}
	looks, breaks, fonts := map[string]look{}, map[string]bool{}, map[string]string{}
	paper := Format{Width: 595.3, Height: 841.9, Top: 56.7, Right: 56.7, Bottom: 56.7, Left: 56.7}
	readPaper := func(t xml.StartElement) {
		for name, side := range map[string]*float64{"page-width": &paper.Width, "page-height": &paper.Height, "margin-top": &paper.Top,
			"margin-right": &paper.Right, "margin-bottom": &paper.Bottom, "margin-left": &paper.Left} {
			if v, ok := odtLength(attr(t, name)); ok {
				*side = v
			}
		}
	}
	// The layout of the pages is that of the "Standard" one or, without it, of the first.
	layouts, layout := map[string]xml.StartElement{}, ""
	if named, err := readEntry(z, "styles.xml"); err == nil {
		style := readODTStyles(looks, breaks, fonts)
		name := ""
		walkXML(named, func(t xml.StartElement) bool {
			style(t)
			switch t.Name.Local {
			case "page-layout":
				name = attr(t, "name")
			case "page-layout-properties":
				layouts[name] = t.Copy()
			case "master-page":
				if layout == "" || attr(t, "name") == "Standard" {
					layout = attr(t, "page-layout-name")
				}
			}
			return true
		}, func(string) {}, func(string) {})
	}
	readPaper(layouts[layout])
	defaults := looks[odtDefaults]
	if defaults.font == "" {
		defaults.font = "Times New Roman"
	}
	for which, value := range map[int]float64{letterSize: 12, lineTimes: 1} {
		if defaults.sized>>which&1 == 0 {
			defaults.measure(which, value)
		}
	}
	automatic := readODTStyles(looks, breaks, fonts)
	b := &builder{paper: true}
	sheets := false
	var open []look // the paragraph and the spans around the text being read
	var enter = func(t xml.StartElement) {
		l := resolve(looks, attr(t, "style-name"))
		if len(open) > 0 {
			l = l.over(open[len(open)-1])
		} else {
			l = l.over(defaults)
		}
		open = append(open, l)
		b.style = l.letters()
	}
	paragraphs := 0 // open ones: a text box holds paragraphs inside another
	err = walkXML(doc, func(t xml.StartElement) bool {
		automatic(t)
		switch t.Name.Local {
		case "annotation", "note", "tracked-changes":
			return false
		case "p", "h":
			paragraphs++
			name := attr(t, "style-name")
			if t.Name.Local == "h" && attr(t, "outline-level") == "1" {
				b.title = true
			}
			if breaks[name] {
				b.newPage, b.newSheet = true, false
			}
			b.subtitle = t.Name.Local == "h" && !b.title
			for style := name; style != "" && !b.quote && looks[style].parent != style; style = looks[style].parent {
				b.quote = style == "Quote" || style == "Quotations" || style == "Intense_20_Quote"
			}
			enter(t)
		case "span":
			enter(t)
		case "s":
			n, _ := strconv.Atoi(attr(t, "c"))
			b.write(strings.Repeat(" ", min(max(n, 1), 100)))
		case "tab":
			b.write(" ")
		case "line-break":
			b.write("\n")
		case "soft-page-break": // where the program that saved it ended the page
			sheets = true
			b.sheet(false)
		}
		return true
	}, func(name string) {
		switch name {
		case "p", "h":
			paragraphs--
			l := defaults
			if len(open) > 0 {
				l = open[len(open)-1]
			}
			b.paragraph(l, l)
			b.end()
		case "span":
		default:
			return
		}
		if len(open) > 0 {
			open = open[:len(open)-1]
		}
		if b.style = 0; len(open) > 0 {
			b.style = open[len(open)-1].letters()
		}
	}, func(s string) {
		if paragraphs > 0 {
			b.write(strings.ReplaceAll(s, "\n", " "))
		}
	})
	paras := b.done()
	paper.Fixed = sheets
	return onPaper(paras, paper, err)
}

func readEPUB(z *zip.Reader) ([]para, error) {
	container, err := readEntry(z, "META-INF/container.xml")
	if err != nil {
		return nil, err
	}
	var c struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(container, &c); err != nil {
		return nil, err
	}
	if len(c.Rootfiles) == 0 {
		return nil, errBroken
	}
	opfPath := c.Rootfiles[0].Path
	opf, err := readEntry(z, opfPath)
	if err != nil {
		return nil, err
	}
	var book struct {
		Items []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			ID     string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"spine>itemref"`
	}
	if err := xml.Unmarshal(opf, &book); err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, it := range book.Items {
		if slices.Contains(strings.Fields(it.Properties), "nav") {
			continue
		}
		href, err := url.PathUnescape(it.Href)
		if err != nil {
			href = it.Href
		}
		files[it.ID] = path.Join(path.Dir(opfPath), href)
	}
	looks := map[string]look{}
	for _, it := range book.Items {
		if strings.HasSuffix(strings.ToLower(it.Href), ".css") {
			if css, err := readEntry(z, files[it.ID]); err == nil {
				readCSS(looks, string(css))
			}
		}
	}
	b := &builder{}
	for _, ref := range book.Spine {
		name, ok := files[ref.ID]
		if !ok || ref.Linear == "no" {
			continue
		}
		chapter, err := readEntry(z, name)
		if err != nil {
			return nil, fmt.Errorf("epub chapter: %w (DRM or missing file)", err)
		}
		b.pageBreak()
		if err := readHTML(b, bytes.NewReader(chapter), "application/xhtml+xml", looks); err != nil {
			return nil, err
		}
	}
	return b.done(), nil
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRule    = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	cssClass   = regexp.MustCompile(`^[\w-]*\.([\w-]+)$`)
)

// readCSS keeps what simple class rules (".it", "span.it") say about formatting: ebooks rarely use <i>.
func readCSS(looks map[string]look, css string) {
	for _, rule := range cssRule.FindAllStringSubmatch(cssComment.ReplaceAllString(css, ""), -1) {
		for selector := range strings.SplitSeq(rule[1], ",") {
			if m := cssClass.FindStringSubmatch(strings.TrimSpace(selector)); m != nil {
				looks[m[1]] = cssLook(rule[2]).over(looks[m[1]])
			}
		}
	}
}

func cssLook(css string) (l look) {
	for declaration := range strings.SplitSeq(strings.ToLower(css), ";") {
		name, value, _ := strings.Cut(declaration, ":")
		value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important"))
		switch strings.TrimSpace(name) {
		case "font-style":
			l.set(italic, value == "italic" || value == "oblique")
		case "font-weight":
			l.set(bold, isBold(value))
		case "text-decoration", "text-decoration-line":
			l.set(underline, strings.Contains(value, "underline"))
			l.set(strike, strings.Contains(value, "line-through"))
		case "text-align":
			l.align = "left"
			if value == "center" || value == "right" {
				l.align = value
			}
		}
	}
	return l
}

func readHTML(b *builder, r io.Reader, contentType string, classes map[string]look) error {
	utf8, err := charset.NewReader(r, contentType)
	if err != nil {
		return err
	}
	root, err := html.Parse(utf8)
	if err != nil {
		return err
	}
	var walk func(n *html.Node, outer look, quote bool)
	walk = func(n *html.Node, outer look, quote bool) {
		cur := outer
		block := false
		switch n.Type {
		case html.TextNode:
			b.style = cur.on
			b.write(strings.NewReplacer("\n", " ", "\r", " ").Replace(n.Data))
		case html.ElementNode:
			cur.on |= tagStyle(n.DataAtom)
			for class := range strings.FieldsSeq(htmlAttr(n, "class")) {
				cur = classes[class].over(cur)
			}
			if align := htmlAttr(n, "align"); align != "" {
				cur = cssLook("text-align:" + align).over(cur)
			}
			cur = cssLook(htmlAttr(n, "style")).over(cur)
			title, subtitle := false, false
			switch n.DataAtom {
			case atom.Head, atom.Script, atom.Style, atom.Template, atom.Svg:
				return
			case atom.Br:
				b.write("\n")
			case atom.Center:
				cur.align = "center"
				block = true
			case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
				b.end()
				// Ebooks often title chapters with a smaller heading, at the top of the chapter's file.
				title = n.DataAtom == atom.H1 || b.newPage && (n.DataAtom == atom.H2 || n.DataAtom == atom.H3)
				if title {
					b.newPage = true
				}
				subtitle = !title
				block = true
			case atom.Blockquote:
				quote = true
				block = true
			case atom.P, atom.Div, atom.Li, atom.Pre,
				atom.Section, atom.Article, atom.Header, atom.Footer, atom.Tr, atom.Dt, atom.Dd, atom.Figure, atom.Table:
				block = true
			case atom.Hr:
				b.end()
				b.write("***")
				block = true
			}
			if block {
				b.end()
				b.title, b.subtitle = title, subtitle
			}
		}
		if block {
			b.quote = quote
			b.setAlign(cur.align)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, cur, quote)
		}
		if block {
			b.end()
			// Text may go on in the element around this one.
			b.quote = quote
			b.setAlign(outer.align)
		}
	}
	walk(root, look{}, false)
	b.end()
	return nil
}

var styleTag = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>`)

func readStyleTags(page []byte) map[string]look {
	looks := map[string]look{}
	for _, m := range styleTag.FindAllSubmatch(page, -1) {
		readCSS(looks, string(m[1]))
	}
	return looks
}
