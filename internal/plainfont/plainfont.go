// Package plainfont is the font gesso falls back on when the system has none:
// a plain sans serif with Latin letters, common punctuation and a few
// symbols, and a monospaced version of it.
//
// The glyphs are drawn as strokes, in glyphs.go, which keeps the whole font
// to a few kilobytes of source. The first use of it turns them into outlines
// and those into a TrueType font in memory.
package plainfont

import (
	"cmp"
	"encoding/binary"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// notdef stands for glyph 0, shown for characters the font does not have.
const notdef = -1

// Sizes in font units.
const (
	unitsPerEm = 1000
	capHeight  = 700
	ascent     = 950
	descent    = 250

	weight  = 76 // of a stroke
	half    = weight / 2
	grid    = (capHeight - weight) / 14.0
	dot     = 52 // radius
	bearing = 66 // space at each side of a glyph

	monoAdvance = 600
	monoBearing = 32 // at least
)

// Regular returns the proportional font as a TrueType file.
func Regular() []byte { return build(false) }

// Mono returns the monospaced font as a TrueType file.
func Mono() []byte { return build(true) }

// glyph is a glyph being made: contours of on-curve points and quadratic
// control points.
type glyph struct {
	advance  int
	contours [][]point
	ox, sx   float64 // where the grid's x = 0 goes, and its size sideways
}

type point struct {
	x, y float64
	on   bool
}

func build(mono bool) []byte {
	all := maps.Clone(drawings)
	if mono {
		maps.Copy(all, monoDrawings)
	}
	type accent struct{ letter, mark rune }
	marks := map[rune]accent{}
	for s := []rune(accented); len(s) > 0; s = s[3:] {
		all[s[0]] = all[s[1]]
		marks[s[0]] = accent{s[1], s[2]}
	}
	all[0xA0] = all[' ']

	runes := slices.Sorted(maps.Keys(all)) // notdef comes first
	glyphs := make([]glyph, len(runes))
	for i, r := range runes {
		width, strokes, _ := strings.Cut(all[r], " ")
		w, dx := number(width), 0.0
		m, accented := marks[r]
		if accented && w < 3 { // the accent is wider than the letter
			w, dx = 3, (3-w)/2
		}
		g := &glyphs[i]
		g.place(r, cmp.Or(m.letter, r), w, mono)
		g.draw(all, strokes, dx, 0)
		if accented {
			y := 12.0
			switch {
			case m.mark == '¸':
				y = 0
			case unicode.IsUpper(m.letter):
				y = 15.6
			}
			g.draw(all, accents[m.mark], w/2, y)
		}
	}
	return encode(runes, glyphs)
}

// place decides the glyph's advance and where in it the drawing, w wide,
// goes.
func (g *glyph) place(r, like rune, w float64, mono bool) {
	g.sx = grid
	if mono {
		g.advance = monoAdvance
		if room := float64(monoAdvance - weight - 2*monoBearing); w*g.sx > room {
			g.sx = room / w
		}
		g.ox = (monoAdvance - w*g.sx) / 2
		return
	}
	space := func(round, slant string) float64 {
		switch {
		case strings.ContainsRune(round, like):
			return bearing - 16
		case strings.ContainsRune(slant, like):
			return bearing - 40
		}
		return bearing
	}
	left, right := space(roundLeft, slantLeft), space(roundRight, slantRight)
	g.ox = left + half
	g.advance = int(math.Round(left + w*g.sx + weight + right))
	if r == ' ' || r == 0xA0 {
		g.advance = 270
	}
}

// draw adds strokes moved by (dx, dy), all measured on the grid.
func (g *glyph) draw(all map[rune]string, strokes string, dx, dy float64) {
	for _, s := range strings.Fields(strokes) {
		if s[0] == '+' {
			_, s, _ = strings.Cut(all[[]rune(s)[1]], " ")
			g.draw(all, s, dx, dy)
			continue
		}
		var v []float64
		for _, n := range strings.Split(s[1:], ",") {
			v = append(v, number(n))
		}
		px := func(i int) float64 { return g.ox + (v[i]+dx)*g.sx }
		py := func(i int) float64 { return half + (v[i]+dy)*grid }
		switch s[0] {
		case 'l':
			for i := 0; i+4 <= len(v); i += 2 {
				g.line(px(i), py(i+1), px(i+2), py(i+3))
			}
		case 'c':
			g.arc(px(0), py(1), v[2]*g.sx, v[3]*grid, v[4], v[5])
		case 'o':
			x, y, rx, ry := px(0), py(1), v[2]*g.sx, v[3]*grid
			g.add(ellipse(x, y, rx+half, ry+half, 0, 360))
			if rx > half && ry > half {
				g.add(ellipse(x, y, rx-half, ry-half, 360, 0))
			}
		case '.':
			r := float64(dot)
			if len(v) > 2 {
				r = v[2] * grid
			}
			g.add(ellipse(px(0), py(1), r, r, 0, 360))
		}
	}
}

func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic("plainfont: " + err.Error())
	}
	return v
}

// add adds a contour. Every one of a stroke's goes around the same way and
// holes the other, so overlapping strokes join up.
func (g *glyph) add(c []point) { g.contours = append(g.contours, c) }

// line adds a straight stroke with round ends.
func (g *glyph) line(x0, y0, x1, y1 float64) {
	a := math.Atan2(y1-y0, x1-x0) * 180 / math.Pi
	c := ellipse(x1, y1, half, half, a-90, a+90)
	g.add(append(c, ellipse(x0, y0, half, half, a+90, a+270)...))
}

// arc adds a stroke along an ellipse with round ends.
func (g *glyph) arc(x, y, rx, ry, from, to float64) {
	// The direction the stroke goes in at an angle.
	heading := func(a float64) float64 {
		s, c := math.Sincos(a * math.Pi / 180)
		return math.Atan2(ry*c, -rx*s) * 180 / math.Pi
	}
	at := func(a float64) (float64, float64) {
		s, c := math.Sincos(a * math.Pi / 180)
		return x + rx*c, y + ry*s
	}
	c := ellipse(x, y, rx+half, ry+half, from, to)
	ex, ey := at(to)
	h := heading(to)
	c = append(c, ellipse(ex, ey, half, half, h-90, h+90)...)
	c = append(c, ellipse(x, y, max(rx-half, 0), max(ry-half, 0), to, from)...)
	ex, ey = at(from)
	h = heading(from)
	g.add(append(c, ellipse(ex, ey, half, half, h+90, h+270)...))
}

// ellipse returns points along an ellipse from one angle to another, at most
// 45° apart. The control point between two on the curve is where the lines
// touching it there meet.
func ellipse(x, y, rx, ry, from, to float64) []point {
	n := math.Ceil(math.Abs(to-from) / 45)
	step := (to - from) / n * math.Pi / 180
	out := make([]point, 0, 2*int(n)+1)
	for i := range 2*int(n) + 1 {
		s, c := math.Sincos(from*math.Pi/180 + float64(i)*step/2)
		on := i%2 == 0
		if !on {
			k := 1 / math.Cos(step/2)
			s, c = s*k, c*k
		}
		out = append(out, point{x + rx*c, y + ry*s, on})
	}
	return out
}

var be = binary.BigEndian

// encode writes the font's tables, see
// https://learn.microsoft.com/typography/opentype/spec/.
func encode(runes []rune, glyphs []glyph) []byte {
	var glyf, loca, hmtx []byte
	widest := 0
	for _, g := range glyphs {
		loca = be.AppendUint32(loca, uint32(len(glyf)))
		data, xMin := g.encode()
		glyf = append(glyf, data...)
		hmtx = words(hmtx, g.advance, xMin)
		widest = max(widest, g.advance)
	}
	loca = be.AppendUint32(loca, uint32(len(glyf)))

	// One group of the character map per glyph, all but glyph 0.
	n := len(runes) - 1
	cmap := words(nil, 0, 1, 3, 10, 0, 12)
	cmap = words(cmap, 12, 0)
	for _, v := range []int{16 + 12*n, 0, n} {
		cmap = be.AppendUint32(cmap, uint32(v))
	}
	for i, r := range runes[1:] {
		for _, v := range []int{int(r), int(r), i + 1} {
			cmap = be.AppendUint32(cmap, uint32(v))
		}
	}

	head := words(nil, 1, 0, 1, 0, 0, 0, 0x5F0F, 0x3CF5, 0, unitsPerEm)
	head = append(head, make([]byte, 16)...) // dates
	head = words(head, 0, -descent, unitsPerEm, ascent, 0, 8, 2, 1, 0)
	hhea := words(nil, 1, 0, ascent, -descent, 0, widest, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, len(glyphs))
	maxp := words(nil, 1, 0, len(glyphs), 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)

	tables := []struct {
		tag  string
		data []byte
	}{
		{"cmap", cmap},
		{"glyf", glyf},
		{"head", head},
		{"hhea", hhea},
		{"hmtx", hmtx},
		{"loca", loca},
		{"maxp", maxp},
	}
	font := words([]byte{0, 1, 0, 0}, len(tables), 64, 2, 16*len(tables)-64)
	at := len(font) + 16*len(tables)
	for _, t := range tables {
		font = append(font, t.tag...)
		font = be.AppendUint32(font, checksum(t.data))
		font = be.AppendUint32(font, uint32(at))
		font = be.AppendUint32(font, uint32(len(t.data)))
		at += (len(t.data) + 3) &^ 3
	}
	for _, t := range tables {
		font = append(font, t.data...)
		font = append(font, make([]byte, -len(t.data)&3)...)
	}
	return font
}

// words appends numbers of two bytes.
func words(b []byte, v ...int) []byte {
	for _, n := range v {
		b = be.AppendUint16(b, uint16(n))
	}
	return b
}

func checksum(b []byte) (sum uint32) {
	for ; len(b) >= 4; b = b[4:] {
		sum += be.Uint32(b)
	}
	var last [4]byte
	copy(last[:], b)
	return sum + be.Uint32(last[:])
}

// encode returns the glyph's entry in the glyf table and its left edge.
func (g *glyph) encode() (data []byte, xMin int) {
	if len(g.contours) == 0 {
		return nil, 0
	}
	const onCurve = 1
	var ends, flags, xs, ys []byte
	x, y, n := 0, 0, 0
	lo, hi := [2]int{math.MaxInt, math.MaxInt}, [2]int{math.MinInt, math.MinInt}
	for _, c := range g.contours {
		for _, p := range c {
			px, py := int(math.Round(p.x)), int(math.Round(p.y))
			lo = [2]int{min(lo[0], px), min(lo[1], py)}
			hi = [2]int{max(hi[0], px), max(hi[1], py)}
			xs, ys = words(xs, px-x), words(ys, py-y)
			x, y = px, py
			if p.on {
				flags = append(flags, onCurve)
			} else {
				flags = append(flags, 0)
			}
		}
		n += len(c)
		ends = words(ends, n-1)
	}
	data = words(nil, len(g.contours), lo[0], lo[1], hi[0], hi[1])
	data = append(data, ends...)
	data = words(data, 0) // instructions
	data = append(append(append(data, flags...), xs...), ys...)
	return append(data, make([]byte, -len(data)&3)...), lo[0]
}
