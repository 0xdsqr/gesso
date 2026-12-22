package text

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"sync"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/opentype"
)

const maxColorGlyphs = 512

type sbixTable struct {
	data    []byte
	glyphs  int
	strikes []sbixStrike
	mu      sync.Mutex
	cache   map[colorKey]*colorGlyph
	seqs    map[string]opentype.GlyphID
}

type sbixStrike struct {
	ppem uint16
	off  int
}

type colorKey struct {
	idx    opentype.GlyphID
	strike int
}

type colorGlyph struct {
	img    *gfx.Image
	w, h   int
	ox, oy float32
	strike float32
}

// parseSbix reads a font's sbix table, of colour glyphs as pictures at a few
// sizes, the strikes. It returns nil if the font has none.
func parseSbix(data []byte, numGlyphs int) *sbixTable {
	if len(data) < 8 {
		return nil
	}
	be := binary.BigEndian
	t := &sbixTable{data: data, glyphs: numGlyphs, cache: map[colorKey]*colorGlyph{}}
	for k := range int(be.Uint32(data[4:])) {
		p := 8 + 4*k
		if p+4 > len(data) {
			break
		}
		if off := int(be.Uint32(data[p:])); off+4 <= len(data) {
			t.strikes = append(t.strikes, sbixStrike{ppem: be.Uint16(data[off:]), off: off})
		}
	}
	if len(t.strikes) == 0 {
		return nil
	}
	return t
}

func (t *sbixTable) pick(px float32) int {
	best := 0
	for i, s := range t.strikes {
		if nearer(s.ppem, t.strikes[best].ppem, px) {
			best = i
		}
	}
	return best
}

func (t *sbixTable) glyph(idx opentype.GlyphID, px float32) *colorGlyph {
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
	g := t.load(idx, si, 0, false)
	// Some glyphs are only there at some sizes. Take the next larger one, or
	// else the largest.
	if g == nil {
		best := -1
		for i, s := range t.strikes {
			if t.has(idx, i) && (best < 0 || nearer(s.ppem, t.strikes[best].ppem, px)) {
				best = i
			}
		}
		if best >= 0 {
			g = t.load(idx, best, 0, false)
		}
	}
	t.cache[k] = g
	return g
}

// record returns what a strike has for a glyph, or nil.
func (t *sbixTable) record(idx opentype.GlyphID, si int) []byte {
	be := binary.BigEndian
	off := t.strikes[si].off
	p := off + 4 + 4*int(idx)
	if int(idx) >= t.glyphs || p+8 > len(t.data) {
		return nil
	}
	a, b := off+int(be.Uint32(t.data[p:])), off+int(be.Uint32(t.data[p+4:]))
	if b-a < 8 || b > len(t.data) {
		return nil
	}
	return t.data[a:b]
}

func (t *sbixTable) has(idx opentype.GlyphID, si int) bool { return t.record(idx, si) != nil }

func (t *sbixTable) load(idx opentype.GlyphID, si, depth int, flip bool) *colorGlyph {
	be := binary.BigEndian
	s := t.strikes[si]
	rec := t.record(idx, si)
	if rec == nil || depth > 2 {
		return nil
	}
	ox, oy := int16(be.Uint16(rec)), int16(be.Uint16(rec[2:]))
	switch string(rec[4:8]) {
	case "dupe", "flip":
		if len(rec) >= 10 {
			return t.load(opentype.GlyphID(be.Uint16(rec[8:])), si, depth+1, flip != (string(rec[4:8]) == "flip"))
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
	if flip {
		src = mirrored(src)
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

// nearer reports whether glyphs at size a are better for drawing at px than
// ones at size b: the smallest that is large enough, or else the largest.
func nearer(a, b uint16, px float32) bool {
	if fa, fb := float32(a) >= px, float32(b) >= px; fa != fb {
		return fa
	} else if fa {
		return a < b
	}
	return a > b
}

func mirrored(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			dst.Set(b.Dx()-1-x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
