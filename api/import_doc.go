package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
	"golang.org/x/text/encoding/charmap"
)

// readDOC reads the text of a Word 97-2003 file. Offsets are from Microsoft's [MS-DOC] specification.
func readDOC(data []byte) ([]para, error) {
	ole, err := mscfb.New(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	streams := map[string][]byte{}
	for e, err := ole.Next(); err == nil; e, err = ole.Next() {
		switch e.Name {
		case "WordDocument", "0Table", "1Table":
			if streams[e.Name], err = io.ReadAll(e); err != nil {
				return nil, err
			}
		case "EncryptedPackage": // a docx with a password
			return nil, errProtected
		}
	}
	word := streams["WordDocument"]
	if word == nil {
		return nil, errUnsupported // another Office file, such as .xls
	}
	if len(word) < 0x1AA {
		return nil, errBroken
	}
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	flags := u16(word[0x0A:])
	if flags&0x0100 != 0 {
		return nil, errProtected
	}
	if u16(word[2:]) < 0xC1 {
		return nil, importError("Este .doc é de um Word muito antigo. Abra no Word, salve como .docx e importe de novo.")
	}
	table := streams["0Table"]
	if flags&0x0200 != 0 {
		table = streams["1Table"]
	}

	// The piece table says where each run of text is stored. Slicing past the end panics, which
	// readDocument reports as a broken file.
	clx := table[u32(word[0x1A2:]):][:u32(word[0x1A6:])]
	for len(clx) > 0 && clx[0] == 1 { // formatting blocks come first
		clx = clx[3+int(u16(clx[1:])):]
	}
	if len(clx) < 5 || clx[0] != 2 {
		return nil, errors.New("doc: piece table not found")
	}
	pieces := clx[5:][:u32(clx[1:])]
	n := (len(pieces) - 4) / 12
	var units []uint16
	var offsets []uint32 // where each unit is stored, which is how formatting refers to it
	for i := range n {
		count := int(u32(pieces[4*i+4:]) - u32(pieces[4*i:]))
		fc := u32(pieces[4*(n+1)+8*i+2:])
		if fc&(1<<30) != 0 { // one byte per character
			fc = (fc &^ (1 << 30)) / 2
			for j, c := range word[fc:][:count] {
				units = append(units, uint16(charmap.Windows1252.DecodeByte(c)))
				offsets = append(offsets, fc+uint32(j))
			}
			continue
		}
		raw := word[fc:][:count*2]
		for j := range count {
			units = append(units, u16(raw[j*2:]))
			offsets = append(offsets, fc+uint32(j*2))
		}
	}
	// The body comes first; footnotes, headers and comments follow it.
	units = units[:min(len(units), int(u32(word[0x4C:])))]

	runs := docRuns(word, table[u32(word[0xFA:]):][:u32(word[0xFE:])])
	b := &builder{}
	at := 0           // position in units of the character being read
	var fields []bool // open fields; true while inside the code, before the visible result
	for _, r := range utf16.Decode(units) {
		b.style = 0
		if i := sort.Search(len(runs), func(i int) bool { return runs[i].end > offsets[at] }); i < len(runs) && runs[i].start <= offsets[at] {
			b.style = runs[i].style
		}
		at += max(utf16.RuneLen(r), 1)
		switch r {
		case 0x13:
			fields = append(fields, true)
			continue
		case 0x14, 0x15:
			if len(fields) > 0 {
				if fields[len(fields)-1] = false; r == 0x15 {
					fields = fields[:len(fields)-1]
				}
			}
			continue
		}
		hidden := false
		for _, code := range fields {
			hidden = hidden || code
		}
		if hidden {
			continue
		}
		switch r {
		case '\r', 0x07:
			b.end()
		case '\f':
			b.pageBreak()
		case 0x0B:
			b.write("\n")
		case '\t':
			b.write(" ")
		case 0x1E:
			b.write("-")
		default:
			if r >= ' ' {
				b.write(string(r))
			}
		}
	}
	return b.done(), nil
}

// docRun is a stretch of the file whose characters share the formatting set directly on them.
type docRun struct {
	start, end uint32
	style      style
}

// docRuns reads the character formatting. The table lists 512-byte pages, each with a list of runs.
func docRuns(word, table []byte) (runs []docRun) {
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	n := (len(table) - 4) / 8
	for i := range max(n, 0) {
		page := word[u32(table[4*(n+1)+4*i:])*512:][:512]
		count := int(page[511])
		for j := range count {
			run := docRun{start: u32(page[4*j:]), end: u32(page[4*j+4:])}
			if at := int(page[4*(count+1)+j]) * 2; at > 0 {
				props := page[at+1:][:page[at]]
				for len(props) > 2 {
					code, value := u16(props), props[2]
					size := [8]int{1, 1, 2, 4, 2, 2, 0, 3}[code>>13]
					if size == 0 {
						size = 1 + int(value)
					}
					// 0 and 1 are off and on; 0x81 is the opposite of the paragraph's style.
					on := value == 1 || value == 0x81
					switch code {
					case 0x0835:
						run.style.set(bold, on)
					case 0x0836:
						run.style.set(italic, on)
					case 0x0837:
						run.style.set(strike, on)
					case 0x2A3E:
						run.style.set(underline, value != 0)
					}
					props = props[min(2+size, len(props)):]
				}
			}
			runs = append(runs, run)
		}
	}
	return runs
}
