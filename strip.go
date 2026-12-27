package main

import (
	"encoding/binary"
	"errors"
	"hash/adler32"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// The addon draws a question as a block of square cells in the top-left corner
// and takes a screenshot (addon/AskAI/Strip.lua). Row 0 is a ruler of alternating
// lit and dark cells: it gives the real cell size, which isn't always a whole
// number of pixels, and the lit and dark levels. Every later row holds data, three
// bits a cell (red, green, blue).
const (
	stripCols   = 160
	stripHeader = 5 // "AQ", version, payload length (2 bytes)
	maxOrigin   = 12
)

var (
	errNoStrip = errors.New("no strip in this picture")
	errDamaged = errors.New("strip found, but damaged")
)

// picture is a decoded screenshot: RGB, top row first.
type picture struct {
	w, h int
	at   func(x, y int) [3]int
}

func loadPicture(path string) (*picture, error) {
	if strings.EqualFold(filepath.Ext(path), ".tga") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return decodeTGA(data)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	return &picture{b.Dx(), b.Dy(), func(x, y int) [3]int {
		r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return [3]int{int(r >> 8), int(g >> 8), int(bl >> 8)}
	}}, nil
}

// decodeTGA reads 24 and 32 bit true-colour TGA, plain or run-length encoded.
func decodeTGA(d []byte) (*picture, error) {
	if len(d) < 18 {
		return nil, errors.New("tga: too short")
	}
	kind, bpp := d[2], int(d[16])/8
	w, h := int(binary.LittleEndian.Uint16(d[12:])), int(binary.LittleEndian.Uint16(d[14:]))
	topDown := d[17]&0x20 != 0
	if d[1] != 0 || (kind != 2 && kind != 10) || (bpp != 3 && bpp != 4) || w == 0 || h == 0 {
		return nil, errors.New("tga: unsupported format")
	}
	body := d[min(18+int(d[0]), len(d)):]
	size := w * h * bpp
	if kind == 10 {
		out := make([]byte, 0, size)
		for len(out) < size {
			if len(body) < 1+bpp {
				return nil, errors.New("tga: incomplete")
			}
			n := int(body[0]&0x7f) + 1
			if body[0]&0x80 != 0 {
				for range n {
					out = append(out, body[1:1+bpp]...)
				}
				body = body[1+bpp:]
			} else {
				if len(body) < 1+n*bpp {
					return nil, errors.New("tga: incomplete")
				}
				out = append(out, body[1:1+n*bpp]...)
				body = body[1+n*bpp:]
			}
		}
		body = out
	}
	if len(body) < size {
		return nil, errors.New("tga: incomplete")
	}
	return &picture{w, h, func(x, y int) [3]int {
		if !topDown {
			y = h - 1 - y
		}
		i := (y*w + x) * bpp
		return [3]int{int(body[i+2]), int(body[i+1]), int(body[i])}
	}}, nil
}

type ruler struct {
	x, y  int
	pitch float64
	mid   [3]int
}

// readRuler measures the ruler starting at (x0, y), if there is one.
func readRuler(p *picture, x0, y int) (ruler, bool) {
	if x0+stripCols*2 > p.w {
		return ruler{}, false
	}
	on := p.at(x0, y)
	// The first dark cell: the first pixel well under the lit level.
	first := x0
	for first < x0+32 && first < p.w && p.at(first, y)[1] > on[1]/2 {
		first++
	}
	cell := first - x0
	if on[1] < 24 || cell < 2 || cell >= 32 {
		return ruler{}, false
	}
	off := p.at(first+cell/2, y)
	r := ruler{x: x0, y: y}
	for c := range 3 {
		if on[c]-off[c] < 16 {
			return ruler{}, false
		}
		r.mid[c] = (on[c] + off[c]) / 2
	}
	// Walk every edge inside the ruler; the last gives the size precisely.
	lit, edges, start := true, 0, x0
	for x := x0; x < p.w && edges < stripCols-1; x++ {
		if (p.at(x, y)[1] > r.mid[1]) == lit {
			if x-start > cell+2 {
				return ruler{}, false
			}
			continue
		}
		if x-start < cell-2 || x == start {
			return ruler{}, false
		}
		lit, start = !lit, x
		edges++
	}
	if edges != stripCols-1 {
		return ruler{}, false
	}
	r.pitch = float64(start-x0) / float64(edges)
	return r, true
}

// decodeStrip returns the payload drawn in the picture's top-left corner.
func decodeStrip(p *picture) (string, error) {
	for y := range min(maxOrigin, p.h) {
		for x := range maxOrigin {
			r, ok := readRuler(p, x, y)
			if !ok {
				continue
			}
			return readCells(p, r)
		}
	}
	return "", errNoStrip
}

func readCells(p *picture, r ruler) (string, error) {
	var out []byte
	acc, bits, want := 0, 0, stripHeader
	for i := 0; len(out) < want; i++ {
		x := r.x + int((float64(i%stripCols)+0.5)*r.pitch)
		y := r.y + int((float64(i/stripCols)+1.5)*r.pitch)
		if x >= p.w || y >= p.h {
			return "", errDamaged
		}
		px := p.at(x, y)
		for c := range 3 {
			acc <<= 1
			if px[c] > r.mid[c] {
				acc |= 1
			}
			if bits++; bits == 8 {
				out = append(out, byte(acc))
				acc, bits = 0, 0
			}
		}
		if want == stripHeader && len(out) >= stripHeader {
			if out[0] != 'A' || out[1] != 'Q' || out[2] != 1 {
				return "", errDamaged
			}
			want = stripHeader + int(out[3])<<8 + int(out[4]) + 4
		}
	}
	end := want - 4
	if adler32.Checksum(out[:end]) != binary.BigEndian.Uint32(out[end:want]) {
		return "", errDamaged
	}
	return string(out[stripHeader:end]), nil
}
