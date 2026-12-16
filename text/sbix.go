package text

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"sync"

	"golang.org/x/image/font/sfnt"

	"github.com/0xdsqr/gesso/gfx"
)

const maxColorGlyphs = 512

type sbixTable struct {
	data    []byte
	glyphs  int
	strikes []sbixStrike
	mu      sync.Mutex
	cache   map[colorKey]*colorGlyph
	seqs    map[string]sfnt.GlyphIndex
}

type sbixStrike struct {
	ppem uint16
	off  int
}

type colorKey struct {
	idx    sfnt.GlyphIndex
	strike int
}

type colorGlyph struct {
	img    *gfx.Image
	w, h   int
	ox, oy float32
	strike float32
}

func parseSbix(data []byte, fontIndex, numGlyphs int) *sbixTable {
	be := binary.BigEndian
	base := 0
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		n := int(be.Uint32(data[8:]))
		if fontIndex >= n || len(data) < 12+4*n {
			return nil
		}
		base = int(be.Uint32(data[12+4*fontIndex:]))
	}
	if len(data) < base+12 {
		return nil
	}
	tables := int(be.Uint16(data[base+4:]))
	for i := range tables {
		rec := base + 12 + 16*i
		if len(data) < rec+16 {
			return nil
		}
		if string(data[rec:rec+4]) != "sbix" {
			continue
		}
		off, n := int(be.Uint32(data[rec+8:])), int(be.Uint32(data[rec+12:]))
		if off+n > len(data) || n < 8 {
			return nil
		}
		t := &sbixTable{data: data, glyphs: numGlyphs, cache: map[colorKey]*colorGlyph{}}
		count := int(be.Uint32(data[off+4:]))
		for k := range count {
			p := off + 8 + 4*k
			if p+4 > off+n {
				break
			}
			so := off + int(be.Uint32(data[p:]))
			if so+4 > len(data) {
				continue
			}
			t.strikes = append(t.strikes, sbixStrike{ppem: be.Uint16(data[so:]), off: so})
		}
		if len(t.strikes) == 0 {
			return nil
		}
		return t
	}
	return nil
}

func (t *sbixTable) pick(px float32) int {
	best := -1
	for i, s := range t.strikes {
		if float32(s.ppem) >= px && (best < 0 || s.ppem < t.strikes[best].ppem) {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	for i, s := range t.strikes {
		if best < 0 || s.ppem > t.strikes[best].ppem {
			best = i
		}
	}
	return best
}

func (t *sbixTable) glyph(idx sfnt.GlyphIndex, px float32) *colorGlyph {
	si := t.pick(px)
	k := colorKey{idx, si}
	t.mu.Lock()
	defer t.mu.Unlock()
	if g, ok := t.cache[k]; ok {
		return g
	}
	if len(t.cache) >= maxColorGlyphs {
		clear(t.cache)
	}
	g := t.load(idx, si, 0)
	t.cache[k] = g
	return g
}

func (t *sbixTable) load(idx sfnt.GlyphIndex, si, depth int) *colorGlyph {
	be := binary.BigEndian
	s := t.strikes[si]
	if int(idx) >= t.glyphs || depth > 2 {
		return nil
	}
	p := s.off + 4 + 4*int(idx)
	if p+8 > len(t.data) {
		return nil
	}
	a, b := s.off+int(be.Uint32(t.data[p:])), s.off+int(be.Uint32(t.data[p+4:]))
	if b-a < 8 || b > len(t.data) {
		return nil
	}
	rec := t.data[a:b]
	ox, oy := int16(be.Uint16(rec)), int16(be.Uint16(rec[2:]))
	switch string(rec[4:8]) {
	case "dupe":
		if len(rec) >= 10 {
			return t.load(sfnt.GlyphIndex(be.Uint16(rec[8:])), si, depth+1)
		}
		return nil
	case "png ":
	default:
		return nil
	}
	src, err := png.Decode(bytes.NewReader(rec[8:]))
	if err != nil {
		return nil
	}
	img := gfx.NewImage(src)
	w, h := img.Size()
	return &colorGlyph{img: img, w: w, h: h, ox: float32(ox), oy: float32(oy), strike: float32(s.ppem)}
}

// ignorable reports whether r is drawn as nothing: a control character,
// variation selector, zero-width or invisible formatting character.
func ignorable(r rune) bool {
	switch {
	case r < 0x20 || r >= 0x7F && r < 0xA0, r >= 0xFE00 && r <= 0xFE0F, r >= 0x200B && r <= 0x200F, r >= 0x2060 && r <= 0x2064,
		r == 0xFEFF, r >= 0xE0000 && r <= 0xE0FFF, r == 0x00AD:
		return true
	}
	return false
}
