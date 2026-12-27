package main

import (
	"bytes"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	utf16text "golang.org/x/text/encoding/unicode"
)

func decodeText(data []byte) string {
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		if out, err := utf16text.UTF16(utf16text.LittleEndian, utf16text.UseBOM).NewDecoder().Bytes(data); err == nil {
			return string(out)
		}
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if utf8.Valid(data) {
		return string(data)
	}
	out, _ := charmap.Windows1252.NewDecoder().Bytes(data) // old Notepad files
	return string(out)
}

var (
	mdHeading  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*$`)
	manyBlanks = regexp.MustCompile(`\n[ \t]*\n\s*`)
)

func readText(data []byte, markdown bool) []para {
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x00", "").Replace(decodeText(data))
	b := &builder{}
	for i, chunk := range strings.Split(text, "\f") {
		if i > 0 {
			b.pageBreak()
		}
		for _, block := range manyBlanks.Split(chunk, -1) {
			lines := strings.Split(strings.Trim(block, "\n"), "\n")
			if markdown {
				for len(lines) > 0 {
					m := mdHeading.FindStringSubmatch(strings.TrimSpace(lines[0]))
					if m == nil {
						break
					}
					if len(m[1]) == 1 {
						b.chapter()
					}
					b.subtitle = len(m[1]) > 1
					writeMarkdown(b, m[2])
					b.end()
					lines = lines[1:]
				}
				for i, l := range lines {
					if quoted, ok := strings.CutPrefix(strings.TrimSpace(l), ">"); ok {
						b.quote = true
						lines[i] = strings.TrimSpace(quoted)
					}
				}
			}
			writeBlock(b, lines, markdown)
		}
	}
	return b.done()
}

// writeBlock decides what the line breaks between two blank lines mean.
func writeBlock(b *builder, lines []string, markdown bool) {
	write := b.write
	if markdown {
		write = func(s string) { writeMarkdown(b, s) }
	}
	longest, wrapped := 0, true
	for i, l := range lines {
		n := utf8.RuneCountInString(strings.TrimSpace(l))
		longest = max(longest, n)
		if i < len(lines)-1 && n < 45 {
			wrapped = false
		}
	}
	switch {
	case wrapped && longest <= 100: // one paragraph wrapped at a fixed width
		write(strings.Join(lines, " "))
	case longest < 45 && len(lines) <= pageLines: // verses
		write(strings.Join(lines, "\n"))
	default: // one paragraph per line
		for _, l := range lines {
			write(l)
			b.end()
		}
	}
	b.end()
}

// writeMarkdown writes text with its *italic* and **bold** marks turned into formatting.
func writeMarkdown(b *builder, text string) {
	if sceneBreak.MatchString(strings.TrimSpace(text)) {
		b.write(text)
		return
	}
	flags := map[int]style{1: italic, 2: bold, 3: bold | italic}
	var open []string
	for i := 0; i < len(text); {
		c := text[i]
		if c == '\\' && i+1 < len(text) && strings.IndexByte("\\*_#`>~-[]()!", text[i+1]) >= 0 {
			b.write(text[i+1 : i+2])
			i += 2
			continue
		}
		if c != '*' && c != '_' {
			n := max(strings.IndexAny(text[i+1:], "\\*_"), -1)
			if n < 0 {
				n = len(text) - i - 1
			}
			b.write(text[i : i+1+n])
			i += 1 + n
			continue
		}
		mark := text[i : i+len(text[i:])-len(strings.TrimLeft(text[i:], string(c)))]
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(mark):])
		i += len(mark)
		wordBefore := i > len(mark) && !unicode.IsSpace(before)
		wordAfter := i < len(text) && !unicode.IsSpace(after)
		inWord := c == '_' && isWordRune(before) && isWordRune(after) // snake_case
		switch {
		case flags[len(mark)] == 0 || inWord:
			b.write(mark)
		case wordBefore && len(open) > 0 && open[len(open)-1] == mark:
			b.style &^= flags[len(mark)]
			open = open[:len(open)-1]
		case wordAfter && strings.Contains(text[i:], mark):
			b.style |= flags[len(mark)]
			open = append(open, mark)
		default:
			b.write(mark)
		}
	}
	b.style = 0
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

var rtfSkipped = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "pict": true, "object": true, "fldinst": true,
	"header": true, "headerl": true, "headerr": true, "headerf": true, "footer": true, "footerl": true, "footerr": true, "footerf": true,
	"footnote": true, "annotation": true, "listtext": true, "pntext": true, "nonshppict": true, "deleted": true,
}

var rtfStyles = map[string]style{"b": bold, "i": italic, "ul": underline, "uld": underline, "uldb": underline, "ulw": underline, "strike": strike}

var rtfText = map[string]string{
	"tab": " ", "line": "\n", "emdash": "—", "endash": "–", "lquote": "‘", "rquote": "’",
	"ldblquote": "“", "rdblquote": "”", "bullet": "•", "emspace": " ", "enspace": " ", "qmspace": " ",
}

var rtfCodepages = map[int]*charmap.Charmap{
	1250: charmap.Windows1250, 1251: charmap.Windows1251, 1253: charmap.Windows1253, 1254: charmap.Windows1254, 10000: charmap.Macintosh,
}

func readRTF(data []byte) ([]para, error) {
	type group struct {
		skip  bool
		uc    int // how many fallback characters follow each \u
		style style
		align string
		level int // of the heading, 0 for none
	}
	b := &builder{}
	cur := group{uc: 1}
	var stack []group
	codepage := charmap.Windows1252
	fallback := 0 // fallback characters still to ignore
	var high rune // first half of a surrogate pair
	endPara := func() {
		b.title = cur.level == 1
		b.newPage = b.newPage || b.title
		b.subtitle = cur.level > 1
		b.align = cur.align
		b.end()
	}
	write := func(s string) {
		if fallback > 0 {
			fallback--
			return
		}
		if !cur.skip {
			b.style = cur.style
			b.write(s)
		}
	}
	for i := 0; i < len(data); {
		c := data[i]
		i++
		switch c {
		case '{':
			stack = append(stack, cur)
			fallback = 0
			continue
		case '}':
			if len(stack) > 0 {
				cur, stack = stack[len(stack)-1], stack[:len(stack)-1]
			}
			fallback = 0
			continue
		case '\r', '\n', 0:
			continue
		default:
			write(string(codepage.DecodeByte(c)))
			continue
		case '\\':
		}
		if i >= len(data) {
			break
		}
		if c = data[i]; !isLetter(c) {
			i++
			switch c {
			case '\'':
				if i+2 <= len(data) {
					if v, err := hex.DecodeString(string(data[i : i+2])); err == nil {
						write(string(codepage.DecodeByte(v[0])))
					}
					i += 2
				}
			case '*':
				cur.skip = true
			case '~':
				write(" ")
			case '_':
				write("-")
			case '\\', '{', '}':
				write(string(rune(c)))
			case '\r', '\n':
				if !cur.skip {
					endPara()
				}
			}
			continue
		}
		start := i
		for i < len(data) && isLetter(data[i]) {
			i++
		}
		word := string(data[start:i])
		start = i
		if i < len(data) && data[i] == '-' {
			i++
		}
		for i < len(data) && data[i] >= '0' && data[i] <= '9' {
			i++
		}
		arg, argErr := strconv.Atoi(string(data[start:i]))
		if i < len(data) && data[i] == ' ' {
			i++
		}

		switch {
		case rtfSkipped[word]:
			cur.skip = true
		case word == "bin" && argErr == nil:
			i += max(arg, 0)
		case word == "uc" && argErr == nil:
			cur.uc = arg
		case word == "ansicpg":
			if cp := rtfCodepages[arg]; cp != nil {
				codepage = cp
			}
		case word == "u" && argErr == nil:
			fallback = 0
			r := rune(uint16(arg))
			switch {
			case utf16.IsSurrogate(r) && high == 0:
				high = r
			case high != 0:
				write(string(utf16.DecodeRune(high, r)))
				high = 0
			default:
				write(string(r))
			}
			fallback = cur.uc
		case cur.skip:
		case rtfText[word] != "":
			write(rtfText[word])
		case word == "par" || word == "cell" || word == "row":
			endPara()
		case word == "page" || word == "sect":
			b.pageBreak()
		case word == "pagebb" && (argErr != nil || arg != 0):
			b.newPage = true
		case word == "outlinelevel" && argErr == nil:
			if cur.level = arg + 1; cur.level > 6 { // 9 is body text
				cur.level = 0
			}
		case word == "pard":
			cur.align, cur.level = "", 0
		case word == "qc":
			cur.align = "center"
		case word == "qr":
			cur.align = "right"
		case word == "ql" || word == "qj":
			cur.align = ""
		case word == "plain":
			cur.style = 0
		case word == "ulnone":
			cur.style.set(underline, false)
		case rtfStyles[word] != 0:
			cur.style.set(rtfStyles[word], argErr != nil || arg != 0)
		}
	}
	return b.done(), nil
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
