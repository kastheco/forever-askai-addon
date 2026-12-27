package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf16"
)

// Answers get into the game as fonts (Font.lua has the other half). The client reads a
// font file from disk the first time an addon uses it, and an addon can measure how wide
// a character is: the file holds two characters per byte, each as wide as its half of the
// byte. Those sixteen widths are far enough apart to survive scaling and rounding.
//
// The client only finds files that were there when it started, and reads each just once
// until it's restarted, so there are many and the addon goes through them in order. It
// says which one it's at with every question.
const (
	fontCount  = 4096 // COUNT in Font.lua
	fontWindow = 512  // how many the addon may go through while it waits for one answer
	fontBytes  = 2048 // in each, always: every file has the same size
	fontHeader = 10
	fontFirst  = 0xE000 // the character for the first byte
)

func fontFile(addons string, i int) string {
	return filepath.Join(addons, "AskAI", "Fonts", fmt.Sprintf("%04d.ttf", i+1))
}

// installFonts adds the files that are missing, empty, and returns how many.
func installFonts(addons string) (added int, err error) {
	if err := os.MkdirAll(filepath.Join(addons, "AskAI", "Fonts"), 0o755); err != nil {
		return 0, err
	}
	var missing []string
	for i := range fontCount {
		if _, err := os.Stat(fontFile(addons, i)); err != nil {
			missing = append(missing, fontFile(addons, i))
		}
	}
	return len(missing), writeFonts(missing, makeFont(fontParts("")[0]))
}

// publishFonts puts text in every file the addon may read next, from the one it was at.
// Long text is spread over neighbours: the addon needs a run of them to have it all.
func publishFonts(addons string, at int, text string) error {
	parts := fontParts(text)
	files := make([][]string, len(parts))
	for i := range fontWindow {
		files[i%len(parts)] = append(files[i%len(parts)], fontFile(addons, (at+i)%fontCount))
	}
	for i, part := range parts {
		if err := writeFonts(files[i], makeFont(part)); err != nil {
			return err
		}
	}
	return nil
}

// fontParts splits text over as many files as it takes. Each starts with "AQ", its
// length, its number, how many there are and the checksum of the whole text.
func fontParts(text string) [][]byte {
	const room = fontBytes - fontHeader
	count := max(1, (len(text)+room-1)/room)
	parts := make([][]byte, count)
	for i := range parts {
		chunk := text[i*room : min(len(text), (i+1)*room)]
		b := append(make([]byte, 0, fontBytes), 'A', 'Q')
		b = binary.BigEndian.AppendUint16(b, uint16(len(chunk)))
		b = append(b, byte(i), byte(count))
		b = binary.BigEndian.AppendUint32(b, adler32.Checksum([]byte(text)))
		parts[i] = append(b, chunk...)
	}
	return parts
}

// writeFonts replaces the files whole, all with the same data. They're links to one
// file where the disk can do that, 500 at most: Windows stops at 1024.
func writeFonts(files []string, data []byte) error {
	for batch := range slices.Chunk(files, 500) {
		seed := batch[0] + ".seed"
		if err := os.WriteFile(seed, data, 0o644); err != nil {
			return err
		}
		written := false
		var failed error
		for _, file := range batch {
			tmp := file + ".tmp"
			os.Remove(tmp)
			err := os.Link(seed, tmp)
			if err != nil {
				err = os.WriteFile(tmp, data, 0o644)
			}
			if err == nil {
				err = os.Rename(tmp, file)
			}
			// Windows may refuse for one the game has open, which it's done with anyway.
			if err != nil {
				os.Remove(tmp)
				failed = errors.Join(failed, err)
				continue
			}
			written = true
		}
		os.Remove(seed)
		if !written {
			return failed
		}
	}
	return nil
}

// makeFont builds a TrueType font for one part.
func makeFont(part []byte) []byte {
	// Glyphs: 0 for a missing character, 1 the space, then one per value, 2 to 17.
	const glyphs, em = 18, 1024
	glyph := func(value byte) int { return 2 + int(value) }
	advance := func(value int) int { return (2 + value) * 128 } // 8 pixels a step at size 64

	var outline, glyf, loca, hmtx table
	outline.u16(1, 0, 0, 64, 512, 3, 0) // a small box: one contour, its bounds, its last point
	outline = append(outline, 1, 1, 1, 1)
	outline.u16(0, 0, 64, 0, 0, 512, 0, -512, 0)
	for i := range glyphs {
		loca.u32(uint32(len(glyf)))
		switch i {
		case 0:
			hmtx.u16(512, 0)
			glyf = append(glyf, outline...)
		case 1:
			hmtx.u16(256, 0)
		default:
			hmtx.u16(advance(i-2), 0)
			glyf = append(glyf, outline...)
		}
	}
	loca.u32(uint32(len(glyf)))

	var cmap table
	const latin, characters = '~' - ' ' + 1, 2 * fontBytes
	cmap.u16(0, 1, 3, 1, 0, 12)
	cmap.u16(4, 16+8*3+2*(latin+characters), 0, 2*3, 4, 1, 2)
	cmap.u16('~', fontFirst+characters-1, 0xFFFF, 0) // where each range ends
	cmap.u16(' ', fontFirst, 0xFFFF)                 // and starts
	cmap.u16(0, 0, 1)
	cmap.u16(2*3, 2*2+2*latin, 0) // from here to its glyphs below
	for c := ' '; c <= '~'; c++ {
		switch c {
		case ' ':
			cmap.u16(1)
		case '!': // the addon measures these two to know what 0 and 15 look like
			cmap.u16(glyph(0))
		case '"':
			cmap.u16(glyph(15))
		default:
			cmap.u16(glyph(1))
		}
	}
	data := make([]byte, fontBytes)
	copy(data, part)
	for _, b := range data {
		cmap.u16(glyph(b>>4), glyph(b&15))
	}

	var head, hhea, maxp, os2, post table
	head.u32(0x00010000, 0x00010000, 0, 0x5F0F3CF5)
	head.u16(1, em, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 64, 512, 0, 8, 2, 1, 0)
	hhea.u32(0x00010000)
	hhea.u16(800, -224, 0, advance(15), 0, 0, 64, 1, 0, 0, 0, 0, 0, 0, 0, glyphs)
	maxp.u32(0x00010000)
	maxp.u16(glyphs, 4, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)
	os2.u16(3, advance(8), 400, 5, 0, 512, 512, 0, 128, 512, 512, 0, 256, 50, 256, 0)
	os2 = append(os2, make([]byte, 10)...)
	os2.u32(1, 1<<28, 0, 0) // Latin, private use
	os2 = append(os2, "ASKA"...)
	os2.u16(0x40, ' ', fontFirst+characters-1, 800, -224, 0, 800, 224)
	os2.u32(1, 0)
	os2.u16(512, 512, 0, ' ', 1)
	post.u32(0x00030000, 0, 0, 0, 0, 0, 0, 0)

	tables := []struct {
		tag  string
		data table
	}{
		{"OS/2", os2}, {"cmap", cmap}, {"glyf", glyf}, {"head", head}, {"hhea", hhea},
		{"hmtx", hmtx}, {"loca", loca}, {"maxp", maxp},
		{"name", names(fmt.Sprintf("AskAI%08x", adler32.Checksum(part)))}, {"post", post},
	}
	var font, body table
	font.u32(0x00010000)
	font.u16(len(tables), 128, 3, 32)
	start, headAt := 12+16*len(tables), 0
	for _, t := range tables {
		if t.tag == "head" {
			headAt = start + len(body)
		}
		font = append(font, t.tag...)
		size := len(t.data)
		for len(t.data)%4 != 0 {
			t.data = append(t.data, 0)
		}
		font.u32(t.data.sum(), uint32(start+len(body)), uint32(size))
		body = append(body, t.data...)
	}
	font = append(font, body...)
	binary.BigEndian.PutUint32(font[headAt+8:], 0xB1B0AFBA-font.sum())
	return font
}

func names(family string) table {
	values := []struct {
		id   int
		text string
	}{{1, family}, {2, "Regular"}, {3, family}, {4, family}, {5, "Version 1.0"}, {6, family}}
	var t, text table
	t.u16(0, len(values), 6+12*len(values))
	for _, v := range values {
		encoded := utf16.Encode([]rune(v.text))
		t.u16(3, 1, 0x409, v.id, 2*len(encoded), len(text))
		for _, c := range encoded {
			text.u16(int(c))
		}
	}
	return append(t, text...)
}

// table is a font table being written.
type table []byte

func (t *table) u16(values ...int) {
	for _, v := range values {
		*t = binary.BigEndian.AppendUint16(*t, uint16(v))
	}
}

func (t *table) u32(values ...uint32) {
	for _, v := range values {
		*t = binary.BigEndian.AppendUint32(*t, v)
	}
}

func (t table) sum() (sum uint32) {
	for i := 0; i < len(t); i += 4 {
		sum += binary.BigEndian.Uint32(t[i:])
	}
	return sum
}
