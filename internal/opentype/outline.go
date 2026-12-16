package opentype

import (
	"errors"
	"math"
)

// Op is a kind of outline segment.
type Op uint8

const (
	// Move starts a new closed contour at P[0].
	Move Op = iota
	// Line runs to P[0].
	Line
	// Quad is a quadratic Bézier curve to P[1] with control point P[0].
	Quad
	// Cube is a cubic Bézier curve to P[2] with control points P[0] and P[1].
	Cube
)

// Point is a position in font units, with y going up.
type Point struct{ X, Y float32 }

// Segment is one step of an outline, from where the last one ended.
type Segment struct {
	Op Op
	P  [3]Point
}

// Outline is the shape of a glyph. It can be reused for any number of them.
type Outline struct {
	Segments []Segment

	points []glyfPoint
	parts  int // of composite glyphs, loaded so far
	cff    interpreter
}

var (
	errTooDeep = errors.New("opentype: glyph is nested too deeply")
	errTooBig  = errors.New("opentype: glyph has too many parts")
)

// The most a composite glyph may come to.
const (
	maxParts  = 1 << 10
	maxPoints = 1 << 16
)

// Load sets o to the shape of glyph g, which has no segments for a glyph
// such as a space.
func (f *Font) Load(o *Outline, g GlyphID) error {
	o.Segments = o.Segments[:0]
	if int(g) >= f.NumGlyphs {
		return errors.New("opentype: no such glyph")
	}
	if f.cff != nil {
		return o.cff.run(f.cff, int(g), o)
	}
	o.points, o.parts = o.points[:0], 0
	if err := f.loadGlyf(o, int(g), 0); err != nil {
		return err
	}
	o.contours()
	return nil
}

func (o *Outline) add(op Op, p ...Point) {
	s := Segment{Op: op}
	copy(s.P[:], p)
	o.Segments = append(o.Segments, s)
}

// Bounds returns a box around the outline's points, which its curves stay
// within.
func (o *Outline) Bounds() (lo, hi Point) {
	for i, s := range o.Segments {
		n := max(int(s.Op), 1) // points in use
		for j, p := range s.P[:n] {
			if i == 0 && j == 0 {
				lo, hi = p, p
			}
			lo = Point{min(lo.X, p.X), min(lo.Y, p.Y)}
			hi = Point{max(hi.X, p.X), max(hi.Y, p.Y)}
		}
	}
	return lo, hi
}

// glyfPoint is a point of a TrueType glyph: on its outline, or a control
// point off it.
type glyfPoint struct {
	Point
	on  bool
	end bool // the last of its contour
}

// glyph returns the data of glyph g in the glyf table.
func (f *Font) glyph(g int) table {
	var a, b int
	if f.longLoca {
		a, b = f.loca.u32(4*g), f.loca.u32(4*g+4)
	} else {
		a, b = 2*f.loca.u16(2*g), 2*f.loca.u16(2*g+2)
	}
	return f.glyf.slice(a, b-a)
}

// loadGlyf appends the points of glyph g to o.
func (f *Font) loadGlyf(o *Outline, g, depth int) error {
	t := f.glyph(g)
	if len(t) < 10 {
		return nil
	}
	contours := t.i16(0)
	if contours < 0 {
		return f.loadComposite(o, t.from(10), depth)
	}
	first := len(o.points)
	if err := loadSimple(o, t.from(10), contours); err != nil {
		return err
	}
	// A glyph is placed by its side bearing, the space left before it, which
	// in a few fonts is not where its points are.
	if bearing, ok := f.bearing(g); ok {
		if dx := float32(bearing - t.i16(2)); dx != 0 {
			for i := range o.points[first:] {
				o.points[first+i].X += dx
			}
		}
	}
	return nil
}

func loadSimple(o *Outline, t table, contours int) error {
	if contours == 0 {
		return nil
	}
	n := t.u16(2*contours-2) + 1
	instructions := t.u16(2 * contours)
	flags := t.from(2*contours + 2 + instructions)
	// Each point takes at least one bit of data, through repeated flags.
	if n > 8*len(t) {
		return errors.New("opentype: glyph has more points than data")
	}
	first := len(o.points)
	const (
		onCurve = 1 << iota
		xShort
		yShort
		repeat
		xSame // or positive, when short
		ySame
	)
	// The points' flags, then all the x coordinates, then all the y ones,
	// each relative to the last. Keep the flags in X for a moment.
	i := 0
	for len(o.points) < first+n {
		if i >= len(flags) {
			return errors.New("opentype: glyph data ends early")
		}
		fl := flags.u8(i)
		i++
		times := 1
		if fl&repeat != 0 {
			times += flags.u8(i)
			i++
		}
		for range min(times, first+n-len(o.points)) {
			o.points = append(o.points, glyfPoint{Point: Point{X: float32(fl)}, on: fl&onCurve != 0})
		}
	}
	pts := o.points[first:]
	coords := flags.from(i)
	i = 0
	read := func(v, fl, short, same int) int {
		switch {
		case fl&short != 0 && fl&same != 0:
			v += coords.u8(i)
			i++
		case fl&short != 0:
			v -= coords.u8(i)
			i++
		case fl&same == 0:
			v += coords.i16(i)
			i += 2
		}
		return v
	}
	x, y := 0, 0
	for k := range pts {
		fl := int(pts[k].X)
		x = read(x, fl, xShort, xSame)
		pts[k].X, pts[k].Y = float32(x), float32(fl)
	}
	for k := range pts {
		y = read(y, int(pts[k].Y), yShort, ySame)
		pts[k].Y = float32(y)
	}
	for c := range contours {
		if e := t.u16(2 * c); e < n {
			pts[e].end = true
		}
	}
	return nil
}

// Flags of the parts of a composite glyph.
const (
	wordArgs     = 1 << 0
	argsAreXY    = 1 << 1
	scale        = 1 << 3
	moreParts    = 1 << 5
	xyScale      = 1 << 6
	twoByTwo     = 1 << 7
	scaledOffset = 1 << 11
)

// component reads the start of a part of a composite glyph: its flags, where
// its matrix is and how many bytes it takes in all.
func component(t table) (flags, matrix, size int) {
	flags, matrix = t.u16(0), 6
	if flags&wordArgs != 0 {
		matrix = 8
	}
	size = matrix
	switch {
	case flags&scale != 0:
		size += 2
	case flags&xyScale != 0:
		size += 4
	case flags&twoByTwo != 0:
		size += 8
	}
	return flags, matrix, size
}

func (f *Font) loadComposite(o *Outline, t table, depth int) error {
	if depth >= 8 {
		return errTooDeep
	}
	base := len(o.points)
	for {
		// Parts within parts can come to any number, with no points to show
		// for it.
		if o.parts++; o.parts > maxParts || len(o.points) > maxPoints {
			return errTooBig
		}
		fl, i, size := component(t)
		g := t.u16(2)
		a, b := t.i16(4), t.i16(6)
		if fl&wordArgs == 0 {
			a, b = int(int8(t.u8(4))), int(int8(t.u8(5)))
		}
		// The matrix's numbers have 14 bits after the point.
		m := [4]float32{1, 0, 0, 1}
		num := func(k int) float32 { return float32(t.i16(i+2*k)) / (1 << 14) }
		switch {
		case fl&scale != 0:
			m[0], m[3] = num(0), num(0)
		case fl&xyScale != 0:
			m[0], m[3] = num(0), num(1)
		case fl&twoByTwo != 0:
			m = [4]float32{num(0), num(1), num(2), num(3)}
		}
		first := len(o.points)
		if err := f.loadGlyf(o, g, depth+1); err != nil {
			return err
		}
		part := o.points[first:]
		for k, p := range part {
			part[k].X = m[0]*p.X + m[2]*p.Y
			part[k].Y = m[1]*p.X + m[3]*p.Y
		}
		var dx, dy float32
		if fl&argsAreXY != 0 {
			dx, dy = float32(a), float32(b)
			if fl&scaledOffset != 0 {
				// By how much the part is scaled, but not turned, as Apple
				// has it: the specification does not say.
				dx *= hypot(m[0], m[1])
				dy *= hypot(m[2], m[3])
			}
		} else {
			// Move the part so that its point b meets point a so far.
			if fl&wordArgs == 0 {
				a, b = a&0xFF, b&0xFF
			} else {
				a, b = a&0xFFFF, b&0xFFFF
			}
			if base+a < first && b < len(part) {
				dx = o.points[base+a].X - part[b].X
				dy = o.points[base+a].Y - part[b].Y
			}
		}
		for k := range part {
			part[k].X += dx
			part[k].Y += dy
		}
		t = t.from(size)
		if fl&moreParts == 0 || len(t) == 0 {
			return nil
		}
	}
}

func hypot(x, y float32) float32 { return float32(math.Sqrt(float64(x*x + y*y))) }

// contours turns the points into segments.
func (o *Outline) contours() {
	for pts := o.points; len(pts) > 0; {
		n := 0
		for n < len(pts)-1 && !pts[n].end {
			n++
		}
		n++
		o.contour(pts[:n])
		pts = pts[n:]
	}
}

// contour adds one contour. Between two control points in a row lies a point
// on the outline that the font leaves out, halfway.
func (o *Outline) contour(pts []glyfPoint) {
	mid := func(a, b Point) Point { return Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2} }
	if len(pts) < 2 {
		return
	}
	start := pts[0].Point
	last := pts[len(pts)-1]
	switch {
	case pts[0].on:
		pts = pts[1:]
	case last.on:
		start = last.Point
		pts = pts[:len(pts)-1]
	default:
		start = mid(start, last.Point)
	}
	o.add(Move, start)
	var ctrl Point
	pending := false
	for _, p := range pts {
		switch {
		case p.on && pending:
			o.add(Quad, ctrl, p.Point)
		case p.on:
			o.add(Line, p.Point)
		case pending:
			o.add(Quad, ctrl, mid(ctrl, p.Point))
		}
		ctrl, pending = p.Point, !p.on
	}
	if pending {
		o.add(Quad, ctrl, start)
	} else {
		o.add(Line, start)
	}
}
