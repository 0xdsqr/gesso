// Package opentype reads TrueType and OpenType fonts: which glyph shows a
// character, how far it advances, how pairs of glyphs are kerned, and the
// outlines of both kinds, TrueType's quadratic and CFF's cubic.
//
// It follows the specification at
// https://learn.microsoft.com/typography/opentype/spec/. A font is read in
// place: opening one looks only at its table directory and a few headers, so
// a memory-mapped file of any size opens in microseconds, and looking things
// up allocates nothing.
//
// Fonts are untrusted data. Every read is bounds-checked and one outside the
// data gives zero, so a damaged font shows wrong or missing glyphs but
// cannot crash the program.
package opentype

import (
	"errors"
	"fmt"
)

// GlyphID is a glyph's number in its font. 0 is the glyph for characters the
// font does not have.
type GlyphID uint16

// Font is one font of a file. It may be used from several goroutines at once.
type Font struct {
	// UnitsPerEm is how many of the font's units make its nominal size. All
	// measurements are in these units, with y going up.
	UnitsPerEm int
	// NumGlyphs is how many glyphs there are.
	NumGlyphs int
	// Ascent and Descent are the distances from the baseline up to the top
	// and down to the bottom of a line of text, and LineGap the space to
	// leave between lines.
	Ascent, Descent, LineGap int

	data   table
	dir    table // the font's table records, 16 bytes each
	hmtx   table
	widths int // glyphs with a width of their own in hmtx
	cmap   cmap
	kern   kerning

	classes, markClasses table // GDEF's kinds of glyphs

	glyf, loca table // TrueType outlines
	longLoca   bool
	cff        *cff // or CFF ones
}

// table is a part of a font file. Reads past its end give zero.
type table []byte

func (t table) u8(i int) int {
	if i < 0 || i >= len(t) {
		return 0
	}
	return int(t[i])
}

func (t table) u16(i int) int {
	if i < 0 || i+2 > len(t) {
		return 0
	}
	return int(t[i])<<8 | int(t[i+1])
}

func (t table) i16(i int) int { return int(int16(t.u16(i))) }

func (t table) u32(i int) int {
	if i < 0 || i+4 > len(t) {
		return 0
	}
	return int(t[i])<<24 | int(t[i+1])<<16 | int(t[i+2])<<8 | int(t[i+3])
}

// from returns the table from byte i on.
func (t table) from(i int) table {
	if i < 0 || i > len(t) {
		return nil
	}
	return t[i:]
}

// slice returns n bytes from i, or what there is of them.
func (t table) slice(i, n int) table {
	t = t.from(i)
	if n < 0 {
		return nil
	}
	return t[:min(n, len(t))]
}

// count returns n, a number of records of size bytes from byte i on that the
// font claims to have, or how many there is room for if that is less.
func (t table) count(n, i, size int) int {
	return max(min(n, (len(t)-i)/size), 0)
}

const collectionTag = "ttcf"

// Count returns how many fonts are in the file: more than one for a
// collection.
func Count(data []byte) int {
	t := table(data)
	if string(t.slice(0, 4)) == collectionTag {
		return t.count(t.u32(8), 12, 4)
	}
	return 1
}

// Parse returns the font numbered index in the file. data must not change
// while the font is in use.
func Parse(data []byte, index int) (*Font, error) {
	f := &Font{data: data}
	base := 0
	if string(f.data.slice(0, 4)) == collectionTag {
		if index < 0 || index >= Count(data) {
			return nil, fmt.Errorf("opentype: no font %d in the collection", index)
		}
		base = f.data.u32(12 + 4*index)
	} else if index != 0 {
		return nil, fmt.Errorf("opentype: no font %d in the file", index)
	}
	switch string(f.data.slice(base, 4)) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return nil, errors.New("opentype: not a TrueType or OpenType font")
	}
	f.dir = f.data.slice(base+12, 16*f.data.u16(base+4))

	head, maxp, hhea := f.Table("head"), f.Table("maxp"), f.Table("hhea")
	f.UnitsPerEm = table(head).u16(18)
	f.NumGlyphs = table(maxp).u16(4)
	if f.UnitsPerEm == 0 || f.NumGlyphs == 0 {
		return nil, errors.New("opentype: the font has no size or no glyphs")
	}
	f.Ascent = table(hhea).i16(4)
	f.Descent = -table(hhea).i16(6)
	f.LineGap = table(hhea).i16(8)

	f.hmtx = f.Table("hmtx")
	f.widths = min(f.hmtx.count(table(hhea).u16(34), 0, 4), f.NumGlyphs)
	f.cmap = findCmap(f.Table("cmap"))
	if gdef := table(f.Table("GDEF")); len(gdef) > 0 {
		if at := gdef.u16(4); at != 0 {
			f.classes = gdef.from(at)
		}
		if at := gdef.u16(10); at != 0 {
			f.markClasses = gdef.from(at)
		}
	}
	f.kern = findKerning(f.Table("GPOS"), f.Table("kern"))
	f.glyf, f.loca = f.Table("glyf"), f.Table("loca")
	f.longLoca = table(head).i16(50) != 0
	if c := f.Table("CFF "); len(f.glyf) == 0 && len(c) > 0 {
		var err error
		if f.cff, err = parseCFF(c); err != nil {
			return nil, err
		}
	}
	if len(f.glyf) == 0 && f.cff == nil && len(f.Table("sbix")) == 0 {
		return nil, errors.New("opentype: the font has no outlines of a kind gesso reads")
	}
	return f, nil
}

// Table returns the data of the font's table called tag, or nil if it has
// none.
func (f *Font) Table(tag string) []byte {
	for r := f.dir; len(r) >= 16; r = r[16:] {
		if string(r[:4]) == tag {
			return f.data.slice(r.u32(8), r.u32(12))
		}
	}
	return nil
}

// Advance returns how far glyph g moves the pen.
func (f *Font) Advance(g GlyphID) int {
	// Trailing glyphs all as wide as each other are left out of the table.
	return f.hmtx.u16(4 * min(int(g), f.widths-1))
}

// bearing returns the space between the pen and the left edge of glyph g, and
// whether the font has it.
func (f *Font) bearing(g int) (int, bool) {
	at := 4*g + 2
	if g >= f.widths {
		at = 4*f.widths + 2*(g-f.widths)
	}
	return f.hmtx.i16(at), at+2 <= len(f.hmtx)
}

// Glyph returns the glyph for r, or 0 if the font has none.
func (f *Font) Glyph(r rune) GlyphID {
	g := f.cmap.lookup(int(r))
	if g == 0 && f.cmap.symbol && r >= 0 && r < 0x100 {
		g = f.cmap.lookup(0xF000 + int(r))
	}
	if g >= f.NumGlyphs {
		return 0
	}
	return GlyphID(g)
}

// CustomNames calls fn with each glyph that has a name of its own, rather
// than one of the standard names, until it returns false.
func (f *Font) CustomNames(fn func(g GlyphID, name string) bool) {
	const version2, standard = 0x00020000, 258
	post := table(f.Table("post"))
	if post.u32(0) != version2 {
		return
	}
	n := post.count(post.u16(32), 34, 2)
	// The names follow the glyphs' name numbers, each after its length.
	var names []table
	for t := post.from(34 + 2*n); len(t) > 0; {
		l := t.u8(0)
		names = append(names, t.slice(1, l))
		t = t.from(1 + l)
	}
	for g := range min(n, f.NumGlyphs) {
		if i := post.u16(34+2*g) - standard; i >= 0 && i < len(names) {
			if !fn(GlyphID(g), string(names[i])) {
				return
			}
		}
	}
}

// cmap maps characters to glyphs.
type cmap struct {
	format int
	t      table
	n      int // segments or groups
	// symbol is whether the characters are a symbol font's own, numbered from
	// U+F000, which also stand in for the first 256.
	symbol bool
}

// findCmap picks the subtable that covers the most: one for all of Unicode
// before one for its first 65,536 characters.
func findCmap(t table) cmap {
	var best cmap
	score := 0
	for i := range t.count(t.u16(2), 4, 8) {
		rec := t.from(4 + 8*i)
		platform, encoding := rec.u16(0), rec.u16(2)
		symbol := platform == 3 && encoding == 0
		if platform != 0 && (platform != 3 || encoding != 1 && encoding != 10) && !symbol {
			continue // not Unicode
		}
		sub := t.from(rec.u32(4))
		c := cmap{format: sub.u16(0), t: sub, symbol: symbol}
		s := 0
		switch c.format {
		case 4:
			s = 4
			c.n = sub.count(sub.u16(6)/2, 16, 8)
		case 6:
			s = 2
		case 12:
			s = 6
			c.n = sub.count(sub.u32(12), 16, 12)
		}
		if symbol {
			s = min(s, 1) // only if there is nothing else
		}
		if s > score {
			best, score = c, s
		}
	}
	return best
}

func (c cmap) lookup(r int) int {
	switch c.format {
	case 4:
		if r < 0 || r > 0xFFFF {
			return 0
		}
		// Four arrays, one entry per segment: the last character, the first,
		// what to add, and where to look in the glyph array that follows.
		ends, starts := c.t.from(14), c.t.from(16+2*c.n)
		i := search(c.n, func(i int) bool { return ends.u16(2*i) >= r })
		first := starts.u16(2 * i)
		if i == c.n || r < first {
			return 0
		}
		delta, offsets := starts.from(2*c.n), starts.from(4*c.n)
		off := offsets.u16(2 * i)
		if off == 0 {
			return (r + delta.u16(2*i)) & 0xFFFF
		}
		// The offset counts from where it is itself stored.
		g := offsets.u16(2*i + off + 2*(r-first))
		if g == 0 {
			return 0
		}
		return (g + delta.u16(2*i)) & 0xFFFF
	case 6:
		if i := r - c.t.u16(6); i >= 0 && i < c.t.u16(8) {
			return c.t.u16(10 + 2*i)
		}
	case 12:
		groups := c.t.from(16)
		i := search(c.n, func(i int) bool { return groups.u32(12*i+4) >= r })
		if first := groups.u32(12 * i); i < c.n && r >= first {
			return groups.u32(12*i+8) + r - first
		}
	}
	return 0
}

// search returns the least i in [0, n) for which ok(i), given that ok is
// false up to some point and true after it, or n if it never is.
func search(n int, ok func(int) bool) int {
	lo, hi := 0, n
	for lo < hi {
		if m := int(uint(lo+hi) / 2); ok(m) {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return lo
}
