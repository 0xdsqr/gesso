package gfx

import (
	"image"
	"math"

	"golang.org/x/image/vector"

	"github.com/0xdsqr/gesso/geom"
)

// Path is a shape made of subpaths of lines and curves, filled or stroked
// onto a [Canvas]. Coordinates are logical points; they may lie far outside
// the canvas, but a subpath with a point that is not finite is not filled,
// and the parts of a stroke touching one are not drawn. The zero value is an
// empty path ready to use.
type Path struct {
	// EvenOdd fills only the points the path encloses an odd number of
	// times, as SVG's fill-rule="evenodd" does, so a subpath inside another
	// cuts a hole whichever way it runs. By default every point the path
	// winds around is filled.
	EvenOdd bool

	subs []subpath
}

type subpath struct {
	pts    []pathPt
	closed bool
}

type pathPt struct {
	op     uint8
	c1, c2 geom.Point
	p      geom.Point
}

// MoveTo starts a new subpath at (x, y).
func (p *Path) MoveTo(x, y float32) {
	p.subs = append(p.subs, subpath{pts: []pathPt{{p: geom.Point{X: x, Y: y}}}})
}

// LineTo adds a straight line to (x, y).
func (p *Path) LineTo(x, y float32) { p.add(pathPt{p: geom.Point{X: x, Y: y}}) }

// QuadTo adds a quadratic Bézier curve to (x, y) with control point (cx, cy).
func (p *Path) QuadTo(cx, cy, x, y float32) {
	p.add(pathPt{op: 1, c1: geom.Point{X: cx, Y: cy}, p: geom.Point{X: x, Y: y}})
}

// CubeTo adds a cubic Bézier curve to (x, y) with control points (c1x, c1y)
// and (c2x, c2y).
func (p *Path) CubeTo(c1x, c1y, c2x, c2y, x, y float32) {
	p.add(pathPt{op: 2, c1: geom.Point{X: c1x, Y: c1y}, c2: geom.Point{X: c2x, Y: c2y}, p: geom.Point{X: x, Y: y}})
}

// Arc adds a circular arc around (cx, cy) with radius r, from angle a0 to a1
// in radians, measured clockwise from the positive x axis. It draws a line
// from the current point to the start of the arc, or starts the path there
// when it is empty. An arc of more than three turns is drawn as two or three
// turns and the remainder, which fill the same, and one with an angle that is
// not finite is left out.
func (p *Path) Arc(cx, cy, r, a0, a1 float32) {
	const turn = 2 * math.Pi
	start, sweep := float64(a0), float64(a1)-float64(a0)
	if math.IsNaN(sweep) || math.IsInf(sweep, 0) {
		return
	}
	if a := math.Abs(sweep); a > 3*turn {
		// Mod is exact, where a-k*turn would not be for a huge a.
		rem := math.Mod(a, turn)
		odd := math.Mod(math.Floor(a/turn), 2)
		sweep = math.Copysign((2+odd)*turn+rem, sweep)
	}
	steps := max(int(math.Ceil(math.Abs(sweep)/(math.Pi/16))), 1)
	for i := 0; i <= steps; i++ {
		a := start + sweep*float64(i)/float64(steps)
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if i == 0 && len(p.subs) == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
}

// Circle adds a closed circle around (cx, cy) with radius r.
func (p *Path) Circle(cx, cy, r float32) {
	p.MoveTo(cx+r, cy)
	p.Arc(cx, cy, r, 0, 2*math.Pi)
	p.Close()
}

// Ellipse adds a closed ellipse around (cx, cy) with radii rx and ry.
func (p *Path) Ellipse(cx, cy, rx, ry float32) {
	const n = 48
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / n
		x, y := cx+rx*float32(math.Cos(a)), cy+ry*float32(math.Sin(a))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
}

// Close closes the current subpath with a line back to its start.
func (p *Path) Close() {
	if n := len(p.subs); n > 0 {
		p.subs[n-1].closed = true
	}
}

func (p *Path) add(pt pathPt) {
	if len(p.subs) == 0 {
		p.MoveTo(0, 0)
	}
	s := &p.subs[len(p.subs)-1]
	s.pts = append(s.pts, pt)
}

type polyline struct {
	a, b   int
	closed bool
}

type pathScratch struct {
	z    vector.Rasterizer
	eo   evenOdd
	img  image.Alpha
	mask []byte
	pts  []geom.Point
	pls  []polyline
	ox   float32
	oy   float32
	w, h int

	// evenOdd sends polygons to eo rather than z, and clipped sends them
	// through polyClipped first.
	evenOdd, clipped bool
	clipA, clipB     []vec
	clipOut          []geom.Point
}

func (c *Canvas) flatten(p *Path) *pathScratch {
	if c.scratch == nil {
		c.scratch = &pathScratch{}
	}
	ps := c.scratch
	ps.pts, ps.pls = ps.pts[:0], ps.pls[:0]
	scale := c.Scale
	sc := func(q geom.Point) geom.Point { return geom.Point{X: q.X * scale, Y: q.Y * scale} }
	for _, s := range p.subs {
		start := len(ps.pts)
		for i, pt := range s.pts {
			end := sc(pt.p)
			if i == 0 || pt.op == 0 {
				ps.pts = append(ps.pts, end)
				continue
			}
			from := ps.pts[len(ps.pts)-1]
			c1, c2 := sc(pt.c1), sc(pt.c2)
			n := curveSteps(from, c1, c2, end)
			for k := 1; k <= n; k++ {
				t := float32(k) / float32(n)
				if pt.op == 1 {
					ps.pts = append(ps.pts, quad(from, c1, end, t))
				} else {
					ps.pts = append(ps.pts, cubic(from, c1, c2, end, t))
				}
			}
		}
		ps.pls = append(ps.pls, polyline{a: start, b: len(ps.pts), closed: s.closed})
	}
	return ps
}

func curveSteps(a, b, c, d geom.Point) int {
	l := dist(a, b) + dist(b, c) + dist(c, d)
	if !(l < 128) {
		return 64
	}
	return max(int(l/2), 2)
}

func quad(a, b, c geom.Point, t float32) geom.Point {
	u := 1 - t
	return geom.Point{X: u*u*a.X + 2*u*t*b.X + t*t*c.X, Y: u*u*a.Y + 2*u*t*b.Y + t*t*c.Y}
}

func cubic(a, b, c, d geom.Point, t float32) geom.Point {
	u := 1 - t
	return geom.Point{
		X: u*u*u*a.X + 3*u*u*t*b.X + 3*u*t*t*c.X + t*t*t*d.X,
		Y: u*u*u*a.Y + 3*u*u*t*b.Y + 3*u*t*t*c.Y + t*t*t*d.Y,
	}
}

func dist(a, b geom.Point) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	return float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

// FillPath fills p with col.
func (c *Canvas) FillPath(p *Path, col Color) {
	if col.A == 0 {
		return
	}
	c.rasterize(c.flatten(p), 0, col, nil, p.EvenOdd)
}

// FillPathLinear fills p with a linear gradient running from c0 at a to c1 at
// b, extending the end colours beyond them.
func (c *Canvas) FillPathLinear(p *Path, a, b geom.Point, c0, c1 Color) {
	ax, ay := a.X*c.Scale, a.Y*c.Scale
	dx, dy := (b.X-a.X)*c.Scale, (b.Y-a.Y)*c.Scale
	l2 := dx*dx + dy*dy
	c.rasterize(c.flatten(p), 0, c0, func(x, y float32) Color {
		t := float32(0)
		if l2 > 0 {
			t = clamp01(((x-ax)*dx + (y-ay)*dy) / l2)
		}
		return Lerp(c0, c1, t)
	}, p.EvenOdd)
}

// Lerp mixes a and b channel by channel: t=0 gives a and t=1 gives b.
func Lerp(a, b Color, t float32) Color {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

// StrokePath draws the outline of p with lines width points wide.
func (c *Canvas) StrokePath(p *Path, width float32, col Color) {
	if col.A == 0 || !(width > 0) {
		return
	}
	c.rasterize(c.flatten(p), width*c.Scale/2, col, nil, false)
}

func (c *Canvas) rasterize(ps *pathScratch, hw float32, col Color, shade func(x, y float32) Color, evenOdd bool) {
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	finite := true
	for _, q := range ps.pts {
		// x-x is 0 for finite x and NaN otherwise.
		if q.X-q.X != 0 || q.Y-q.Y != 0 {
			finite = false
			continue
		}
		minX, minY = min(minX, q.X), min(minY, q.Y)
		maxX, maxY = max(maxX, q.X), max(maxY, q.Y)
	}
	if !(minX <= maxX) || !(hw < math.MaxFloat32) {
		return
	}
	// The bounds in float64, which neither overflows nor loses the pixel
	// grid for points far off the canvas.
	bx0 := math.Floor(float64(minX)-float64(hw)) - 1
	by0 := math.Floor(float64(minY)-float64(hw)) - 1
	bx1 := math.Ceil(float64(maxX)+float64(hw)) + 1
	by1 := math.Ceil(float64(maxY)+float64(hw)) + 1
	x0 := pxClamp(bx0, c.clip.x0, c.clip.x1)
	y0 := pxClamp(by0, c.clip.y0, c.clip.y1)
	x1 := pxClamp(bx1, c.clip.x0, c.clip.x1)
	y1 := pxClamp(by1, c.clip.y0, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	w, h := x1-x0, y1-y0
	ps.ox, ps.oy, ps.w, ps.h = float32(x0), float32(y0), w, h
	ps.evenOdd = evenOdd
	ps.clipped = !finite || bx0 < float64(x0) || by0 < float64(y0) || bx1 > float64(x1) || by1 > float64(y1)
	if evenOdd {
		ps.eo.reset(w, h)
	} else {
		ps.z.Reset(w, h)
	}
	for _, pl := range ps.pls {
		pts := ps.pts[pl.a:pl.b]
		if len(pts) == 0 {
			continue
		}
		if hw == 0 {
			if len(pts) >= 3 {
				ps.poly(pts)
			}
			continue
		}
		ps.stroke(pts, pl.closed, hw)
	}
	if cap(ps.mask) < w*h {
		ps.mask = make([]byte, w*h)
	}
	ps.mask = ps.mask[:w*h]
	if evenOdd {
		ps.eo.readOut(ps.mask)
	} else {
		clear(ps.mask)
		ps.img = image.Alpha{Pix: ps.mask, Stride: w, Rect: image.Rect(0, 0, w, h)}
		ps.z.Draw(&ps.img, ps.img.Rect, image.Opaque, image.Point{})
	}
	if shade == nil {
		c.BlendMask(ps.mask, w, h, w, x0, y0, col)
		return
	}
	for py := range h {
		row := c.Pix[(y0+py)*c.Stride:]
		for px := range w {
			if m := ps.mask[py*w+px]; m != 0 {
				x := x0 + px
				blend(row[x*4:x*4+4], shade(float32(x)+0.5, float32(y0+py)+0.5), uint32(m))
			}
		}
	}
}

// poly adds the closed polygon pts to the rasterizer.
func (ps *pathScratch) poly(pts []geom.Point) {
	if ps.clipped {
		ps.polyClipped(pts)
		return
	}
	ps.emit(pts, ps.ox, ps.oy)
}

// emit adds the closed polygon pts, less (ox, oy), to the rasterizer in use.
func (ps *pathScratch) emit(pts []geom.Point, ox, oy float32) {
	if ps.evenOdd {
		ps.eo.polygon(pts, ox, oy)
		return
	}
	ps.z.MoveTo(pts[0].X-ox, pts[0].Y-oy)
	for _, q := range pts[1:] {
		ps.z.LineTo(q.X-ox, q.Y-oy)
	}
	ps.z.ClosePath()
}

func (ps *pathScratch) stroke(pts []geom.Point, closed bool, hw float32) {
	for i, a := range pts {
		ps.disc(a, hw)
		if i > 0 {
			ps.segment(pts[i-1], a, hw)
		}
	}
	if closed && len(pts) > 1 && pts[0] != pts[len(pts)-1] {
		ps.disc(pts[0], hw)
		ps.segment(pts[len(pts)-1], pts[0], hw)
	}
}

func (ps *pathScratch) segment(p0, a geom.Point, hw float32) {
	l := dist(p0, a)
	if l == 0 {
		return
	}
	nx, ny := -(a.Y-p0.Y)/l*hw, (a.X-p0.X)/l*hw
	q := [4]geom.Point{
		{X: p0.X + nx, Y: p0.Y + ny},
		{X: a.X + nx, Y: a.Y + ny},
		{X: a.X - nx, Y: a.Y - ny},
		{X: p0.X - nx, Y: p0.Y - ny},
	}
	ps.poly(q[:])
}

var discUnit = func() (u [16]geom.Point) {
	for i := range u {
		a := -2 * math.Pi * float64(i) / 16
		u[i] = geom.Point{X: float32(math.Cos(a)), Y: float32(math.Sin(a))}
	}
	return u
}()

func (ps *pathScratch) disc(c geom.Point, r float32) {
	var pts [16]geom.Point
	for i, u := range discUnit {
		pts[i] = geom.Point{X: c.X + r*u.X, Y: c.Y + r*u.Y}
	}
	ps.poly(pts[:])
}
