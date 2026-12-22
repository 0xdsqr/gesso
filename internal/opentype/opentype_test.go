package opentype

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/internal/plainfont"
)

var be = binary.BigEndian

// words returns numbers of two bytes.
func words(v ...int) []byte {
	var b []byte
	for _, n := range v {
		b = be.AppendUint16(b, uint16(n))
	}
	return b
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// makeFont puts a font of four glyphs together from tables, with simple ones
// for those the test leaves out.
func makeFont(version string, tables map[string][]byte) []byte {
	all := map[string][]byte{
		"head": join(make([]byte, 18), words(1000), make([]byte, 30), words(0, 0)),
		"maxp": words(1, 0, 4),
		"hhea": join(words(1, 0, 800, -200, 50), make([]byte, 24), words(4)),
		"hmtx": words(500, 0, 510, 0, 520, 0, 530, 0),
		"cmap": cmapTable(3, 1, segments),
	}
	if version == trueType {
		all["glyf"] = []byte{0}
	}
	for tag, data := range tables {
		all[tag] = data
	}
	tags := make([]string, 0, len(all))
	for tag := range all {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	font := join([]byte(version), words(len(tags), 0, 0, 0))
	at := len(font) + 16*len(tags)
	var body []byte
	for _, tag := range tags {
		font = append(font, tag...)
		font = be.AppendUint32(font, 0)
		font = be.AppendUint32(font, uint32(at+len(body)))
		font = be.AppendUint32(font, uint32(len(all[tag])))
		body = append(body, all[tag]...)
	}
	return append(font, body...)
}

const (
	trueType = "\x00\x01\x00\x00"
	openType = "OTTO"
)

func parse(t *testing.T, data []byte) *Font {
	t.Helper()
	f, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func cmapTable(platform, encoding int, sub []byte) []byte {
	return join(words(0, 1, platform, encoding, 0, 12), sub)
}

// segments is a format 4 character map: A and B to glyphs 1 and 2 by adding,
// and a, b and c to 3, 0 and 1 through the glyph array.
var segments = words(4, 46, 0, 6, 0, 0, 0,
	'B', 'c', 0xFFFF, // ends
	0,
	'A', 'a', 0xFFFF, // starts
	1-'A', 2, 1, // deltas; the one for a to c adds to the array's glyphs
	0, 4, 0, // offsets
	1, 0, 0xFFFF) // glyphs; 0 stays 0 and the last wraps around to 1

func TestCmap(t *testing.T) {
	groups := join(words(12, 0, 0, 40, 0, 0, 0, 2), words(0, 'A', 0, 'B', 0, 1), words(1, 0xF600, 1, 0xF601, 0, 2))
	trimmed := words(6, 14, 0, 'A', 3, 2, 0, 9)
	for _, c := range []struct {
		name string
		cmap []byte
		want map[rune]GlyphID
	}{
		{"segments", cmapTable(3, 1, segments), map[rune]GlyphID{
			'@': 0, 'A': 1, 'B': 2, 'C': 0, 'a': 3, 'b': 0, 'c': 1, 'd': 0, 0xFFFF: 0, 0x10041: 0, -1: 0,
		}},
		{"groups", cmapTable(3, 10, groups), map[rune]GlyphID{
			'@': 0, 'A': 1, 'B': 2, 'C': 0, 0x1F600: 2, 0x1F601: 3, 0x1F602: 0, -1: 0,
		}},
		// The last glyph is past the end of the font.
		{"trimmed", cmapTable(0, 3, trimmed), map[rune]GlyphID{'@': 0, 'A': 2, 'B': 0, 'C': 0, 'D': 0}},
		{"not Unicode", cmapTable(1, 0, trimmed), map[rune]GlyphID{'A': 0}},
		{"symbols", cmapTable(3, 0, words(6, 14, 0, 0xF041, 2, 2, 3)), map[rune]GlyphID{
			0xF041: 2, 0xF042: 3, 'A': 2, 'B': 3, 'C': 0, 0x141: 0, -1: 0,
		}},
	} {
		f := parse(t, makeFont(trueType, map[string][]byte{"cmap": c.cmap}))
		for r, want := range c.want {
			if got := f.Glyph(r); got != want {
				t.Errorf("%s: Glyph(%U) = %d, want %d", c.name, r, got, want)
			}
		}
	}
}

func TestMetrics(t *testing.T) {
	// Two glyphs have widths of their own, and the last goes for the rest.
	f := parse(t, makeFont(trueType, map[string][]byte{
		"hhea": join(words(1, 0, 800, -200, 50), make([]byte, 24), words(2)),
		"hmtx": words(500, 7, 600, -8, 9, 10),
	}))
	if f.UnitsPerEm != 1000 || f.NumGlyphs != 4 || f.Ascent != 800 || f.Descent != 200 || f.LineGap != 50 {
		t.Errorf("metrics are %+v", f)
	}
	for g, want := range []int{500, 600, 600, 600, 600} {
		if got := f.Advance(GlyphID(g)); got != want {
			t.Errorf("Advance(%d) = %d, want %d", g, got, want)
		}
	}
	for g, want := range []int{7, -8, 9, 10} {
		if got, ok := f.bearing(g); got != want || !ok {
			t.Errorf("bearing(%d) = %d, %v, want %d", g, got, ok, want)
		}
	}
}

func segs(v ...any) (s []Segment) {
	for i := 0; i < len(v); i += 2 {
		one := Segment{Op: v[i].(Op)}
		for k, n := range v[i+1].([]float32) {
			if k%2 == 0 {
				one.P[k/2].X = n
			} else {
				one.P[k/2].Y = n
			}
		}
		s = append(s, one)
	}
	return s
}

type at = []float32

// glyfFont returns a font whose glyph 1 is a square of 100 units with short
// coordinates, glyph 2 the glyph given, and glyph 3 all control points.
func glyfFont(t *testing.T, glyph []byte, bearings ...int) *Font {
	square := join(words(1, 0, 0, 100, 100, 3, 0),
		[]byte{0x01 | 0x10 | 0x20, 0x01 | 0x02 | 0x10 | 0x20, 0x01 | 0x10 | 0x04 | 0x20, 0x01 | 0x02 | 0x20},
		[]byte{100, 100, 100}, []byte{0})
	blob := join(words(1, 0, 0, 100, 100, 3, 0), []byte{0x00 | 0x08, 3}, words(0, 100, 0, -100, 0, 0, 100, 0), []byte{0, 0})
	var glyf, loca []byte
	for _, g := range [][]byte{nil, square, glyph, blob} {
		loca = append(loca, words(len(glyf)/2)...)
		glyf = append(append(glyf, g...), make([]byte, len(g)&1)...)
	}
	tables := map[string][]byte{"glyf": glyf, "loca": append(loca, words(len(glyf)/2)...)}
	if bearings != nil {
		tables["hmtx"] = words(bearings...)
	}
	return parse(t, makeFont(trueType, tables))
}

func TestTrueTypeOutline(t *testing.T) {
	square := func(x, y, w, h float32) []Segment {
		return segs(Move, at{x, y}, Line, at{x + w, y}, Line, at{x + w, y + h}, Line, at{x, y + h}, Line, at{x, y})
	}
	const (
		byteOffset = argsAreXY
		wordOffset = argsAreXY | wordArgs
	)
	composite := func(v ...int) []byte { return words(append([]int{-1, 0, 0, 0, 0}, v...)...) }
	for _, c := range []struct {
		name  string
		g     GlyphID
		glyph []byte
		want  []Segment
	}{
		{"empty", 0, nil, nil},
		{"square", 1, nil, square(0, 0, 100, 100)},
		{"control points only", 3, nil, segs(Move, at{0, 50},
			Quad, at{0, 0, 50, 0}, Quad, at{100, 0, 100, 50}, Quad, at{100, 100, 50, 100}, Quad, at{0, 100, 0, 50})},
		{"moved", 2, composite(byteOffset, 1, 10<<8|256-20), square(10, -20, 100, 100)},
		{"moved far", 2, composite(wordOffset, 1, 1000, -300), square(1000, -300, 100, 100)},
		{"scaled", 2, composite(byteOffset|scale, 1, 10<<8, 1<<13), square(10, 0, 50, 50)},
		{"stretched", 2, composite(byteOffset|xyScale, 1, 10<<8, 1<<13, 3<<13), square(10, 0, 50, 150)},
		{"scaled offset", 2, composite(byteOffset|xyScale|scaledOffset, 1, 10<<8, 1<<13, 1<<14), square(5, 0, 50, 100)},
		{ // the offset is scaled like the part, but not turned
			"scaled and turned", 2, composite(byteOffset|twoByTwo|scaledOffset, 1, 20<<8, 0, 1<<13, -1<<13, 0),
			segs(Move, at{10, 0}, Line, at{10, 50}, Line, at{-40, 50}, Line, at{-40, 0}, Line, at{10, 0}),
		},
		{
			"turned", 2, composite(byteOffset|twoByTwo, 1, 0, 0, 1<<14, -1<<14, 0),
			segs(Move, at{0, 0}, Line, at{0, 100}, Line, at{-100, 100}, Line, at{-100, 0}, Line, at{0, 0}),
		},
		{
			"two parts", 2, composite(byteOffset|moreParts, 1, 0, byteOffset, 1, 50<<8),
			append(square(0, 0, 100, 100), square(50, 0, 100, 100)...),
		},
		// Point 0 of the second part goes to point 2 of the first.
		{
			"joined at points", 2, composite(moreParts|argsAreXY, 1, 0, 0, 1, 2<<8),
			append(square(0, 0, 100, 100), square(100, 100, 100, 100)...),
		},
	} {
		f := glyfFont(t, c.glyph)
		var o Outline
		if err := f.Load(&o, c.g); err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if len(o.Segments)+len(c.want) > 0 && !reflect.DeepEqual(o.Segments, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, o.Segments, c.want)
		}
	}

	// A glyph's side bearing decides where it goes.
	f := glyfFont(t, nil, 500, 0, 500, 30, 500, 0, 500, 0)
	var o Outline
	if err := f.Load(&o, 1); err != nil || !reflect.DeepEqual(o.Segments, square(30, 0, 100, 100)) {
		t.Errorf("with a side bearing of 30: %v, %v", o.Segments, err)
	}
	if lo, hi := o.Bounds(); lo != (Point{30, 0}) || hi != (Point{130, 100}) {
		t.Errorf("Bounds() = %v, %v", lo, hi)
	}

	// One that contains itself has no outline.
	if err := glyfFont(t, composite(byteOffset, 2, 0)).Load(&o, 2); err == nil {
		t.Error("loaded a glyph that contains itself")
	}
	// Nor does one of many parts that are each many parts, however little
	// there is to see of them.
	bomb := composite(byteOffset|moreParts, 2, 0)
	for range 200 {
		bomb = append(bomb, words(byteOffset|moreParts, 0, 0)...)
	}
	if err := glyfFont(t, append(bomb, words(byteOffset, 2, 0)...)).Load(&o, 2); err == nil {
		t.Error("loaded a glyph of endless parts")
	}
	if err := f.Load(&o, 4); err == nil {
		t.Error("loaded a glyph that is not there")
	}
}

func cffIndex(items ...[]byte) []byte {
	b := words(len(items))
	if len(items) == 0 {
		return b
	}
	b = append(b, 1, 1)
	end := 1
	for _, it := range items {
		end += len(it)
		b = append(b, byte(end))
	}
	return append(b, join(items...)...)
}

// num encodes a number between -107 and 107 for a glyph program.
func num(v int) byte { return byte(v + 139) }

// program encodes a glyph program: strings are operators, as bytes.
func program(v ...any) (b []byte) {
	for _, x := range v {
		switch x := x.(type) {
		case int:
			if x < -107 || x > 107 {
				b = append(append(b, 28), words(x)...)
			} else {
				b = append(b, num(x))
			}
		case string:
			b = append(b, x...)
		}
	}
	return b
}

func TestCFFOutline(t *testing.T) {
	const (
		hstem, vmove, rline, hline, vline = "\x01", "\x04", "\x05", "\x06", "\x07"
		rrcurve, callLocal, ret, end      = "\x08", "\x0a", "\x0b", "\x0e"
		hintMask, rmove, hmove            = "\x13", "\x15", "\x16"
		curveLine, lineCurve, vv, hh      = "\x18", "\x19", "\x1a", "\x1b"
		callGlobal, vh, hv                = "\x1d", "\x1e", "\x1f"
		hflex, flex, hflex1, flex1        = "\x0c\x22", "\x0c\x23", "\x0c\x24", "\x0c\x25"
	)
	load := func(p []byte) ([]Segment, error) {
		// The programs come last, so that what points at them stays put.
		header := []byte{1, 0, 4, 1}
		names, strings := cffIndex([]byte("x")), cffIndex()
		global := cffIndex(program(10, 0, rline, ret))
		local := cffIndex(program(0, 10, rline, ret))
		topSize := 3 + 1 + 3 + 3 + 1
		start := len(header) + len(names) + 2 + 1 + 2 + topSize + len(strings) + len(global)
		private := []byte{num(2), dictSubrs}
		top := program(start+2+len(local), string(rune(dictCharStrings)), 2, start, string(rune(dictPrivate)))
		private[0] = num(len(private))
		for len(top) < topSize {
			// Pad with a harmless operator, so that the sizes above hold.
			top = append(top, 13)
		}
		font := join(header, names, cffIndex(top), strings, global, private, local, cffIndex(program(end), p))
		f, err := Parse(makeFont(openType, map[string][]byte{"CFF ": font}), 0)
		if err != nil {
			return nil, err
		}
		var o Outline
		err = f.Load(&o, 1)
		return o.Segments, err
	}
	for _, c := range []struct {
		name string
		p    []byte
		want []Segment
	}{
		{
			"lines", program(1, 2, rmove, 3, 4, 5, 6, rline, end),
			segs(Move, at{1, 2}, Line, at{4, 6}, Line, at{9, 12}),
		},
		// The number before the first operator's own is the glyph's width.
		{"width", program(99, 1, 2, rmove, 1000, 0, rline, end), segs(Move, at{1, 2}, Line, at{1001, 2})},
		{
			"turns", program(5, hmove, 1, 2, 3, hline, 7, vmove, 1, 2, vline, end),
			segs(Move, at{5, 0}, Line, at{6, 0}, Line, at{6, 2}, Line, at{9, 2}, Move, at{9, 9}, Line, at{9, 10}, Line, at{11, 10}),
		},
		{"fraction", program(0, hmove, "\xff\x00\x01\x80\x00", 0, rline, end), segs(Move, at{0, 0}, Line, at{1.5, 0})},
		{"two byte numbers", program(0, hmove, "\xf7\x00\xfb\x00", rline, end), segs(Move, at{0, 0}, Line, at{108, -108})},
		{
			"hints", program(1, 2, hstem, 3, 4, 5, 6, hintMask+"\xe0", 9, hmove, 1, 1, rline, end),
			segs(Move, at{9, 0}, Line, at{10, 1}),
		},
		{
			"subroutines", program(0, hmove, -107, callLocal, -107, callGlobal, end),
			segs(Move, at{0, 0}, Line, at{0, 10}, Line, at{10, 10}),
		},
		{
			"curves", program(0, hmove, 1, 2, 3, 4, 5, 6, rrcurve, 1, 1, 1, 1, 1, 1, 7, 8, curveLine, 7, 8, 1, 1, 1, 1, 1, 1, lineCurve, end),
			segs(Move, at{0, 0}, Cube, at{1, 2, 4, 6, 9, 12}, Cube, at{10, 13, 11, 14, 12, 15}, Line, at{19, 23},
				Line, at{26, 31}, Cube, at{27, 32, 28, 33, 29, 34}),
		},
		{"vertical ends", program(0, hmove, 9, 1, 2, 3, 4, vv, end), segs(Move, at{0, 0}, Cube, at{9, 1, 11, 4, 11, 8})},
		{"horizontal ends", program(0, hmove, 9, 1, 2, 3, 4, hh, end), segs(Move, at{0, 0}, Cube, at{1, 9, 3, 12, 7, 12})},
		{
			"alternating", program(0, hmove, 1, 2, 3, 4, 1, 2, 3, 4, 5, hv, end),
			segs(Move, at{0, 0}, Cube, at{1, 0, 3, 3, 3, 7}, Cube, at{3, 8, 5, 11, 9, 16}),
		},
		{"alternating from vertical", program(0, hmove, 1, 2, 3, 4, 5, vh, end), segs(Move, at{0, 0}, Cube, at{0, 1, 2, 4, 6, 9})},
		{
			"hflex", program(0, hmove, 1, 2, 3, 4, 5, 6, 7, hflex, end),
			segs(Move, at{0, 0}, Cube, at{1, 0, 3, 3, 7, 3}, Cube, at{12, 3, 18, 0, 25, 0}),
		},
		{
			"flex", program(0, hmove, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 50, flex, end),
			segs(Move, at{0, 0}, Cube, at{1, 1, 2, 2, 3, 3}, Cube, at{5, 5, 7, 7, 9, 9}),
		},
		{
			"hflex1", program(0, hmove, 1, 2, 3, 4, 5, 6, 7, 8, 9, hflex1, end),
			segs(Move, at{0, 0}, Cube, at{1, 2, 4, 6, 9, 6}, Cube, at{15, 6, 22, 14, 31, 0}),
		},
		{
			"flex1 across", program(0, hmove, 9, 1, 9, 1, 9, 1, 9, 1, 9, 1, 9, flex1, end),
			segs(Move, at{0, 0}, Cube, at{9, 1, 18, 2, 27, 3}, Cube, at{36, 4, 45, 5, 54, 0}),
		},
		{
			"flex1 up", program(0, hmove, 1, 9, 1, 9, 1, 9, 1, 9, 1, 9, 9, flex1, end),
			segs(Move, at{0, 0}, Cube, at{1, 9, 2, 18, 3, 27}, Cube, at{4, 36, 5, 45, 0, 54}),
		},
	} {
		got, err := load(c.p)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
	for name, p := range map[string][]byte{
		"line before a move": program(1, 2, rline, end),
		"endless recursion":  program(0, hmove, -107, callLocal, callLocal),
		"unknown operator":   program("\x02"),
		"move without where": program(rmove),
		"too many numbers":   bytes.Repeat([]byte{num(1)}, 49),
	} {
		if got, err := load(p); err == nil {
			t.Errorf("%s gave %v and no error", name, got)
		}
	}
}

// Old fonts make accented letters by naming two others in endchar.
func TestCFFAccent(t *testing.T) {
	const rline, hmove, end = "\x05", "\x16", "\x0e"
	letter := program(1, hmove, 5, 5, rline, end)
	accent := program(2, hmove, 3, 3, rline, end)
	glyphs, _ := readIndex(cffIndex(program(end), letter, accent, program(30, 40, 97, 193, end), program(99, 30, 40, 97, 193, end)))
	want := segs(Move, at{1, 0}, Line, at{6, 5}, Move, at{32, 40}, Line, at{35, 43})
	// The names of a and grave are 66 and 124.
	for name, charset := range map[string][]byte{
		"list":      join([]byte{0}, words(66, 124, 300, 301)),
		"runs":      {1, 0, 66, 0, 0, 124, 0, 1, 44, 1},
		"long runs": {2, 0, 66, 0, 0, 0, 124, 0, 0, 1, 44, 0, 1},
	} {
		c := &cff{glyphs: glyphs, charset: charset}
		for g := 3; g <= 4; g++ {
			var in interpreter
			var o Outline
			if err := in.run(c, g, &o); err != nil || !reflect.DeepEqual(o.Segments, want) {
				t.Errorf("%s: glyph %d gives %v, %v", name, g, o.Segments, err)
			}
		}
	}
	c := &cff{adobe: true}
	c.glyphs.n = 229
	for code, want := range map[int]int{32: 1, 97: 66, 126: 95, 127: 0, 161: 96, 193: 124, 200: 131, 201: 0, 245: 145, 251: 149, 255: 0, -1: 0} {
		if got := c.standardGlyph(code); got != want {
			t.Errorf("code %d is glyph %d, want %d", code, got, want)
		}
	}
}

func TestKern(t *testing.T) {
	pairs := func(v ...int) []byte { // format 0's count, search fields and records
		return join(words(len(v)/3, 0, 0, 0), words(v...))
	}
	microsoft := join(words(0, 2), words(0, 26, 1), pairs(1, 2, -50, 2, 1, 30), words(0, 20, 1), pairs(1, 2, -5))
	vertical := join(words(0, 1), words(0, 20, 0), pairs(1, 2, -50))
	apple := join(words(1, 0, 0, 1), words(0, 28, 0, 0), pairs(1, 2, -50, 2, 1, 30))
	// Glyph 1 is of the first class on the left, 2 and 3 of the second on
	// the right.
	classes := join(words(1, 0, 0, 1), words(0, 34, 2, 0), words(4, 16, 22, 30),
		words(1, 1, 30), words(2, 2, 2, 2), words(11, -70))

	// A GPOS table for Latin: one lookup of pairs, then classes, through an
	// extension, and another adding to it.
	coverage := words(1, 1, 1)
	list := join(words(1, 22, 4, 0, 1, 12), words(1, 2, -40), make([]byte, 4), coverage)
	// Value records that hold a placement before the advance.
	matrix := join(words(2, 48, 1|4, 0, 32, 40, 2, 2), words(0, 0, 0, 0, 0, 0, 9, -60),
		words(1, 1, 1, 1), words(1, 3, 1, 1), words(2, 1, 1, 1, 0))
	extension := join(words(1, 2, 0, 8), matrix)
	lookup1 := join(words(2, 0, 2, 10, 10+len(list)), list, matrix)
	lookup2 := join(words(9, 0, 1, 8), extension)
	lookups := join(words(2, 6, 6+len(lookup1)), lookup1, lookup2)
	features := join(words(2), []byte("kern"), words(14), []byte("liga"), words(14), words(0, 2, 1, 0))
	scripts := join(words(1), []byte("latn"), words(8), words(4, 0), words(0, 0xFFFF, 2, 0, 1))
	gpos := join(words(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(features)), scripts, features, lookups)

	for _, c := range []struct {
		name   string
		tables map[string][]byte
		want   map[[2]GlyphID]int
	}{
		{"none", nil, map[[2]GlyphID]int{{1, 2}: 0}},
		{"Microsoft", map[string][]byte{"kern": microsoft}, map[[2]GlyphID]int{{1, 2}: -55, {2, 1}: 30, {1, 1}: 0}},
		{"vertical", map[string][]byte{"kern": vertical}, map[[2]GlyphID]int{{1, 2}: 0}},
		{"Apple", map[string][]byte{"kern": apple}, map[[2]GlyphID]int{{1, 2}: -50, {2, 1}: 30, {1, 1}: 0}},
		{"classes", map[string][]byte{"kern": classes}, map[[2]GlyphID]int{{1, 2}: -70, {1, 3}: -70, {1, 1}: 0, {2, 2}: 0}},
		// Pair 1 2 is in the list, so the first lookup's classes do not
		// count, but the second's do. Pair 1 3 is in both by class.
		{"GPOS", map[string][]byte{"GPOS": gpos, "kern": microsoft}, map[[2]GlyphID]int{{1, 2}: -40, {1, 3}: -120, {1, 1}: 0, {2, 1}: 0}},
	} {
		f := parse(t, makeFont(trueType, c.tables))
		for p, want := range c.want {
			if got := f.Kern(p[0], p[1]); got != want {
				t.Errorf("%s: Kern(%d, %d) = %d, want %d", c.name, p[0], p[1], got, want)
			}
		}
	}
}

func TestCustomNames(t *testing.T) {
	post := join(words(2, 0), make([]byte, 28), words(4, 0, 259, 36, 258), []byte("\x05first\x06second"))
	got := map[GlyphID]string{}
	parse(t, makeFont(trueType, map[string][]byte{"post": post})).CustomNames(func(g GlyphID, name string) bool {
		got[g] = name
		return true
	})
	if want := map[GlyphID]string{1: "second", 3: "first"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCollection(t *testing.T) {
	// Offsets in a collection count from the start of the file, so a font
	// that is whole only works at the start of it.
	one := makeFont(trueType, nil)
	if Count(one) != 1 {
		t.Errorf("Count of a lone font is %d", Count(one))
	}
	header := join([]byte("ttcf"), words(1, 0, 0, 2, 0, 20, 0, 20))
	shifted := slices.Clone(one)
	for i := range int(be.Uint16(one[4:])) {
		at := 12 + 16*i + 8
		be.PutUint32(shifted[at:], be.Uint32(one[at:])+uint32(len(header)))
	}
	both := join(header, shifted)
	if Count(both) != 2 {
		t.Errorf("Count = %d, want 2", Count(both))
	}
	for i := range 2 {
		if f, err := Parse(both, i); err != nil || f.Glyph('A') != 1 {
			t.Errorf("font %d: %v", i, err)
		}
	}
	for _, i := range []int{-1, 2} {
		if _, err := Parse(both, i); err == nil {
			t.Errorf("parsed font %d of 2", i)
		}
	}
	for _, bad := range [][]byte{nil, []byte("ttcf"), []byte("not a font at all"), one[:40], []byte(openType)} {
		if _, err := Parse(bad, 0); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

// Fonts whose shapes are of a kind gesso cannot draw would show as blanks.
func TestNoOutlines(t *testing.T) {
	for name, tables := range map[string]map[string][]byte{
		"none": {"glyf": nil},
		"CFF2": {"glyf": nil, "CFF2": {2, 0, 5, 0}},
	} {
		if _, err := Parse(makeFont(trueType, tables), 0); err == nil {
			t.Errorf("%s: parsed a font without outlines", name)
		}
	}
	if _, err := Parse(makeFont(trueType, map[string][]byte{"glyf": nil, "sbix": words(1, 1, 0, 0)}), 0); err != nil {
		t.Errorf("a font of pictures: %v", err)
	}
}

// Damaged tables whose parts all point at each other must not add up to more
// than the machine can hold.
func TestAmplification(t *testing.T) {
	const n = 8000
	repeat := func(v, n int) []byte { return bytes.Repeat(words(v), n) }
	// The script lists feature 0 n times, which lists lookups 0 to n, all of
	// them the same one, which lists one subtable n times.
	lookup := join(words(2, 0, n), repeat(0, n))
	list := join(words(n), repeat(2+2*n, n), lookup)
	var numbers []byte
	for i := range n {
		numbers = append(numbers, words(i)...)
	}
	features := join(words(1), []byte("kern"), words(8), words(0, n), numbers)
	script := join(words(4, 0), words(0, 0xFFFF, n), repeat(0, n))
	scripts := join(words(1), []byte("latn"), words(8), script)
	gpos := join(words(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(features)), scripts, features, list)
	// A CFF dictionary that says where its private one is many times over.
	const times = 200_000
	private := program(8, 100, string(rune(dictPrivate)))
	cff := join([]byte{1, 0, 4, 1}, cffIndex([]byte("x")), words(1), []byte{4, 0, 0, 0, 1},
		be.AppendUint32(nil, uint32(1+len(private)*times)), bytes.Repeat(private, times))

	start := time.Now()
	f := parse(t, makeFont(trueType, map[string][]byte{"GPOS": gpos}))
	subtables := 0
	for _, l := range f.kern.lookups {
		subtables += len(l)
	}
	if subtables == 0 || subtables > 2*maxSubtables {
		t.Errorf("kept %d subtables", subtables)
	}
	if _, err := Parse(makeFont(openType, map[string][]byte{"CFF ": cff}), 0); err == nil {
		t.Error("parsed a CFF table without glyphs")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("parsing took %v", d)
	}
}

// TestPlainFont reads a real font, gesso's own.
func TestPlainFont(t *testing.T) {
	f := parse(t, plainfont.Regular())
	var o Outline
	for r := '!'; r <= '~'; r++ {
		g := f.Glyph(r)
		if g == 0 {
			t.Errorf("no glyph for %c", r)
			continue
		}
		if err := f.Load(&o, g); err != nil {
			t.Errorf("%c: %v", r, err)
		}
		lo, hi := o.Bounds()
		if w := f.Advance(g); len(o.Segments) == 0 || lo.X < -60 || hi.X > float32(w)+60 || hi.Y > float32(f.Ascent) || lo.Y < -float32(f.Descent) {
			t.Errorf("%c goes from %v to %v in a width of %d", r, lo, hi, w)
		}
	}
	if n := testing.AllocsPerRun(10, func() {
		if err := f.Load(&o, f.Glyph('g')); err != nil || f.Kern(1, 2) != 0 {
			t.Fail()
		}
	}); n != 0 {
		t.Errorf("looking up and loading a glyph makes %v allocations", n)
	}
}

// FuzzFont checks that no data crashes the reader or keeps it busy.
func FuzzFont(f *testing.F) {
	f.Add(plainfont.Mono()[:4000])
	f.Add(makeFont(trueType, map[string][]byte{"kern": words(0, 1, 0, 20, 1, 1, 0, 0, 0, 1, 2, -50)}))
	f.Add(makeFont(openType, map[string][]byte{"CFF ": join([]byte{1, 0, 4, 1}, cffIndex([]byte("x")),
		cffIndex(program(22, string(rune(dictCharStrings)))), cffIndex(), cffIndex(), cffIndex(program(0, "\x16", 5, 5, "\x05\x0e")))}))
	f.Fuzz(func(t *testing.T, data []byte) {
		for i := range min(Count(data), 3) {
			font, err := Parse(data, i)
			if err != nil {
				continue
			}
			var o Outline
			for r := rune(0); r < 0x180; r++ {
				g := font.Glyph(r)
				_ = font.Load(&o, g)
				font.Advance(g)
				font.Kern(g, GlyphID(r))
			}
			for g := range min(font.NumGlyphs, 64) {
				_ = font.Load(&o, GlyphID(g))
				for _, s := range o.Segments {
					for _, p := range s.P {
						if v := float64(p.X + p.Y); math.IsNaN(v) || math.IsInf(v, 0) {
							t.Fatalf("glyph %d has a point at %v", g, p)
						}
					}
				}
			}
			font.CustomNames(func(GlyphID, string) bool { return true })
		}
	})
}
