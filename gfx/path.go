package gfx

import (
	"math"
	"slices"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/internal/raster"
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
	p.ellipseArc(float64(cx), float64(cy), float64(r), float64(r), start, sweep)
}

// ellipseArc adds the arc of an ellipse with radii rx and ry as cubic curves
// of up to an eighth of a turn each, which stray from it by a few
// millionths of the radius.
func (p *Path) ellipseArc(cx, cy, rx, ry, start, sweep float64) {
	n := max(int(math.Ceil(math.Abs(sweep)/(math.Pi/4))), 1)
	step := sweep / float64(n)
	// The distance from the ends to the control points, along the tangents,
	// that puts the middle of the curve on the circle.
	k := 4.0 / 3 * math.Tan(step/4)
	sin, cos := math.Sincos(start)
	x, y := cx+rx*cos, cy+ry*sin
	if len(p.subs) == 0 {
		p.MoveTo(float32(x), float32(y))
	} else {
		p.LineTo(float32(x), float32(y))
	}
	for i := 1; i <= n; i++ {
		sin1, cos1 := math.Sincos(start + step*float64(i))
		x1, y1 := cx+rx*cos1, cy+ry*sin1
		p.CubeTo(
			float32(x-k*rx*sin), float32(y+k*ry*cos),
			float32(x1+k*rx*sin1), float32(y1-k*ry*cos1),
			float32(x1), float32(y1))
		x, y, sin, cos = x1, y1, sin1, cos1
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
	p.MoveTo(cx+rx, cy)
	p.ellipseArc(float64(cx), float64(cy), float64(rx), float64(ry), 0, 2*math.Pi)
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
	if s.closed { // carry on from where closing it led back to
		p.subs = append(p.subs, subpath{pts: []pathPt{{p: s.pts[0].p}}})
		s = &p.subs[len(p.subs)-1]
	}
	s.pts = append(s.pts, pt)
}

type polyline struct {
	a, b   int
	closed bool
}

type pathScratch struct {
	z    raster.Rasterizer
	mask []byte
	pts  []geom.Point
	pls  []polyline
	ox   float32
	oy   float32
	w, h int

	// For stroking: the points of one unbroken line, its normals, and the
	// outline being made, with the limits join and around work to.
	run, normals, side []geom.Point
	lengths            []float32
	turn               float64
	hw, straight       float32
	style              Stroke
	dash               []geom.Point // the points of one dash

	// clipped sends polygons through polyClipped before z.
	clipped      bool
	clipA, clipB []vec
	clipOut      []geom.Point
}

func (p *Path) rule() raster.Rule {
	if p.EvenOdd {
		return raster.EvenOdd
	}
	return raster.NonZero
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
			var n int
			if pt.op == 1 {
				n = raster.QuadSteps(from.X, from.Y, c1.X, c1.Y, end.X, end.Y)
			} else {
				n = raster.CubicSteps(from.X, from.Y, c1.X, c1.Y, c2.X, c2.Y, end.X, end.Y)
			}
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
	c.rasterize(c.flatten(p), 0, 0, col, nil, p.rule())
}

// FillPathLinear fills p with a linear gradient running from c0 at a to c1 at
// b, extending the end colours beyond them.
func (c *Canvas) FillPathLinear(p *Path, a, b geom.Point, c0, c1 Color) {
	ax, ay := a.X*c.Scale, a.Y*c.Scale
	dx, dy := (b.X-a.X)*c.Scale, (b.Y-a.Y)*c.Scale
	l2 := dx*dx + dy*dy
	c.rasterize(c.flatten(p), 0, 0, c0, func(x, y float32) Color {
		t := float32(0)
		if l2 > 0 {
			t = clamp01(((x-ax)*dx + (y-ay)*dy) / l2)
		}
		return Lerp(c0, c1, t)
	}, p.rule())
}

// Lerp mixes a and b channel by channel: t=0 gives a and t=1 gives b.
func Lerp(a, b Color, t float32) Color {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

// Cap is the shape of the ends of a line.
type Cap uint8

const (
	// RoundCap ends a line with a half circle.
	RoundCap Cap = iota
	// ButtCap cuts a line off where it ends.
	ButtCap
	// SquareCap cuts a line off half its width past where it ends.
	SquareCap
)

// Join is the shape of a line's corners.
type Join uint8

const (
	// RoundJoin rounds corners off.
	RoundJoin Join = iota
	// MiterJoin brings corners to a point, unless that is too sharp.
	MiterJoin
	// BevelJoin cuts corners off.
	BevelJoin
)

// Stroke is a way to draw a line.
type Stroke struct {
	// Width is how wide the line is, in points.
	Width float32
	// Cap is the shape of its ends, and of the ends of dashes.
	Cap Cap
	// Join is the shape of its corners.
	Join Join
	// MiterLimit is how many times the line's width the corner of a MiterJoin
	// may be long; a sharper one is cut off instead. Zero means 4.
	MiterLimit float32
	// Dash is the lengths, in points, of dashes and the gaps between them in
	// turn, over and over. Without any the line is solid. A dash of no length
	// is a dot, if Cap is RoundCap.
	Dash []float32
	// DashOffset is how far into Dash the line starts.
	DashOffset float32
}

// StrokePath draws the outline of p with lines width points wide, with round
// ends and corners.
func (c *Canvas) StrokePath(p *Path, width float32, col Color) {
	c.StrokePathWith(p, Stroke{Width: width}, col)
}

// StrokePathWith draws the outline of p as s says.
func (c *Canvas) StrokePathWith(p *Path, s Stroke, col Color) {
	if col.A == 0 || !(s.Width > 0) {
		return
	}
	if !(s.MiterLimit > 0) {
		s.MiterLimit = 4
	}
	hw := s.Width * c.Scale / 2
	reach := hw
	if s.Join == MiterJoin {
		reach = max(reach, hw*s.MiterLimit)
	}
	if s.Cap == SquareCap {
		reach = max(reach, hw*math.Sqrt2)
	}
	ps := c.flatten(p)
	ps.style = s
	c.rasterize(ps, hw, reach, col, nil, raster.NonZero)
	ps.style = Stroke{}
}

// rasterize fills the flattened path, or draws a line along it if hw, half of
// the line's width, is not 0. Nothing is further than reach from the path.
func (c *Canvas) rasterize(ps *pathScratch, hw, reach float32, col Color, shade func(x, y float32) Color, rule raster.Rule) {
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
	if !(minX <= maxX) || !(reach < math.MaxFloat32) {
		return
	}
	// The bounds in float64, which neither overflows nor loses the pixel
	// grid for points far off the canvas.
	bx0 := math.Floor(float64(minX)-float64(reach)) - 1
	by0 := math.Floor(float64(minY)-float64(reach)) - 1
	bx1 := math.Ceil(float64(maxX)+float64(reach)) + 1
	by1 := math.Ceil(float64(maxY)+float64(reach)) + 1
	x0 := pxClamp(bx0, c.clip.x0, c.clip.x1)
	y0 := pxClamp(by0, c.clip.y0, c.clip.y1)
	x1 := pxClamp(bx1, c.clip.x0, c.clip.x1)
	y1 := pxClamp(by1, c.clip.y0, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	w, h := x1-x0, y1-y0
	ps.ox, ps.oy, ps.w, ps.h = float32(x0), float32(y0), w, h
	ps.clipped = !finite || bx0 < float64(x0) || by0 < float64(y0) || bx1 > float64(x1) || by1 > float64(y1)
	ps.z.Reset(w, h)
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
		ps.stroke(pts, pl.closed, hw, c.Scale)
	}
	if cap(ps.mask) < w*h {
		ps.mask = make([]byte, w*h)
	}
	ps.mask = ps.mask[:w*h]
	ps.z.Mask(ps.mask, rule)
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

// emit adds the closed polygon pts, less (ox, oy), to the rasterizer.
func (ps *pathScratch) emit(pts []geom.Point, ox, oy float32) {
	ps.z.MoveTo(pts[0].X-ox, pts[0].Y-oy)
	for _, q := range pts[1:] {
		ps.z.LineTo(q.X-ox, q.Y-oy)
	}
	ps.z.Close()
}

// stroke adds the outline of a line through pts, hw to either side, with
// the ends, corners and dashes of ps.style, whose dashes are in points of the
// given scale. Points that are not finite break the line.
func (ps *pathScratch) stroke(pts []geom.Point, closed bool, hw, scale float32) {
	run := ps.run[:0]
	for _, q := range pts {
		if q.X-q.X != 0 || q.Y-q.Y != 0 {
			ps.dashes(run, false, hw, scale)
			run, closed = run[:0], false
			continue
		}
		if len(run) == 0 || dist(run[len(run)-1], q) > samePoint {
			run = append(run, q)
		}
	}
	if closed && len(run) > 1 && dist(run[len(run)-1], run[0]) <= samePoint {
		run = run[:len(run)-1]
	}
	ps.dashes(run, closed, hw, scale)
	ps.run = run
}

// maxDashes is how many dashes a line may have before it is drawn solid: more
// would be too small to tell apart.
const maxDashes = 1 << 16

// dashes draws the parts of the line that the dashes of ps.style leave.
func (ps *pathScratch) dashes(pts []geom.Point, closed bool, hw, scale float32) {
	dash := ps.style.Dash
	period, length := 0.0, 0.0
	for _, d := range dash {
		if !(d >= 0) {
			period = 0
			break
		}
		period += float64(d * scale)
	}
	segments := len(pts) - 1
	if closed {
		segments++
	}
	for i := range segments {
		length += float64(dist(pts[i], pts[(i+1)%len(pts)]))
	}
	if !(period > 0) || !(length/period*float64(len(dash)) < maxDashes) || len(pts) < 2 {
		ps.strokeRun(pts, closed, hw)
		return
	}
	// Find the dash the line starts in, and what is left of it.
	i, on := 0, true
	left := float64(dash[0] * scale)
	skip := math.Mod(float64(ps.style.DashOffset*scale), period*2)
	if skip < 0 {
		skip += period * 2
	}
	if skip != skip {
		skip = 0
	}
	next := func() {
		i = (i + 1) % len(dash)
		on, left = !on, float64(dash[i]*scale)
	}
	for skip >= left && skip > 0 {
		skip -= left
		next()
	}
	left -= skip
	run := ps.dash[:0]
	if on {
		run = append(run, pts[0])
	}
	add := func(q geom.Point) {
		if len(run) == 0 || dist(run[len(run)-1], q) > samePoint {
			run = append(run, q)
		}
	}
	for k := range segments {
		a, b := pts[k], pts[(k+1)%len(pts)]
		l := float64(dist(a, b))
		at := 0.0
		for left <= l-at {
			at += left
			t := float32(at / l)
			q := geom.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
			if on {
				add(q)
				ps.strokeRun(run, false, hw)
			}
			run = run[:0]
			next()
			if on {
				run = append(run, q)
			}
		}
		left -= l - at
		if on {
			add(b)
		}
	}
	if on {
		ps.strokeRun(run, false, hw)
	}
	ps.dash = run
}

// samePoint is how close, in pixels, two points of a line can be before the
// segment between them is too short to have a direction worth knowing.
const samePoint = 1.0 / 1024

// maxHalfWidth is where wider lines stop getting wider, to keep its square
// from overflowing.
const maxHalfWidth = 1e9

// strokeRun is stroke for finite points, each different from the one before.
//
// Walking along the line, the outline is the path hw to the left. At the end
// it goes round to the other side and comes back along that, which is again
// on the left walking the other way. A closed line has no ends, so its two
// sides are outlines of their own, and as they run opposite ways the middle
// stays empty.
func (ps *pathScratch) strokeRun(pts []geom.Point, closed bool, hw float32) {
	if len(pts) == 0 {
		return
	}
	// The largest turn that can be drawn as one line: that strays from a
	// circle by hw (1 - cos turn/2), about hw turn²/8, here a twentieth of a
	// pixel.
	// However wide the line, a few thousand make a circle.
	hw = min(hw, maxHalfWidth)
	ps.turn = min(max(math.Sqrt(0.4/float64(hw)), math.Pi/2048), math.Pi/4)
	// A long line can have as many circles as it has points. Together they
	// get no more than this many corners, however wide the line.
	const most = 1 << 18
	ps.turn = max(ps.turn, min(2*math.Pi*float64(len(pts))/most, math.Pi/4))
	ps.hw, ps.straight = hw, hw*hw*float32(math.Cos(ps.turn))
	ps.side = ps.side[:0]
	if len(pts) == 1 {
		switch p := pts[0]; ps.style.Cap {
		case RoundCap:
			ps.around(p, geom.Point{Y: hw}, 2*math.Pi)
		case SquareCap:
			ps.side = append(ps.side, geom.Point{X: p.X - hw, Y: p.Y - hw}, geom.Point{X: p.X - hw, Y: p.Y + hw},
				geom.Point{X: p.X + hw, Y: p.Y + hw}, geom.Point{X: p.X + hw, Y: p.Y - hw})
		default:
			return
		}
		ps.poly(ps.side)
		return
	}
	ps.offset(pts, closed, hw)
	if closed {
		ps.poly(ps.side)
		ps.side = ps.side[:0]
	}
	slices.Reverse(pts)
	ps.offset(pts, closed, hw)
	ps.poly(ps.side)
}

// offset appends to side the path hw to the left of pts and, if the line is
// not closed, its end.
func (ps *pathScratch) offset(pts []geom.Point, closed bool, hw float32) {
	last := len(pts) - 1
	// The normal and length of the segment that starts at each point.
	ns, ls := ps.normals[:0], ps.lengths[:0]
	for i, a := range pts {
		b := pts[0]
		if i < last {
			b = pts[i+1]
		} else if !closed {
			break
		}
		l := dist(a, b)
		k := hw / l
		ns = append(ns, geom.Point{X: (a.Y - b.Y) * k, Y: (b.X - a.X) * k})
		ls = append(ls, l)
	}
	// At the inside of a corner the sides meet some way back along both
	// segments. One too short for what its two ends take off it would have
	// its side run backwards, and wind the wrong way. Its length becomes 0.
	setback := func(a, b geom.Point) float32 { // hw tan(turn/2)
		cross := a.X*b.Y - a.Y*b.X
		if cross <= 0 {
			return 0
		}
		return hw * cross / max(hw*hw+a.X*b.X+a.Y*b.Y, 0) // may be infinite
	}
	first := float32(0) // at the point the loop is at
	if closed {
		first = setback(ns[last], ns[0])
	}
	start := first
	for i := range ns {
		next := float32(0)
		if i+1 < len(ns) {
			next = setback(ns[i], ns[i+1])
		} else if closed {
			next = start
		}
		if !(first+next < ls[i]) {
			ls[i] = 0
		}
		first = next
	}
	ps.normals, ps.lengths = ns, ls
	if closed {
		ps.join(pts[0], ns[last], ns[0], ls[last] > 0 && ls[0] > 0)
	} else {
		ps.side = append(ps.side, add(pts[0], ns[0]))
	}
	for i := 1; i < len(ns); i++ {
		ps.join(pts[i], ns[i-1], ns[i], ls[i-1] > 0 && ls[i] > 0)
	}
	if !closed {
		ps.end(pts[last], ns[last-1])
	}
}

// end appends to side the end of the line at p, going round from p+n.
func (ps *pathScratch) end(p, n geom.Point) {
	switch ps.style.Cap {
	case RoundCap:
		ps.around(p, n, math.Pi)
	case SquareCap:
		p = add(p, geom.Point{X: n.Y, Y: -n.X})
		fallthrough
	default:
		ps.side = append(ps.side, add(p, n), geom.Point{X: p.X - n.X, Y: p.Y - n.Y})
	}
}

// join appends to side the corner at p, where the line turns from the
// segment with normal a to the one with normal b. meets says whether, at the
// inside of the corner, their sides are long enough to cross.
func (ps *pathScratch) join(p, a, b geom.Point, meets bool) {
	hw2 := ps.hw * ps.hw
	dot, cross := a.X*b.X+a.Y*b.Y, a.X*b.Y-a.Y*b.X
	switch {
	case dot < 0 && cross*cross <= 1e-10*hw2*hw2:
		// Straight back, where rounding decides which side is the inside.
		if ps.style.Join == RoundJoin {
			ps.around(p, a, math.Pi)
		} else {
			ps.side = append(ps.side, add(p, a))
		}
		ps.side = append(ps.side, add(p, b))
	case cross > 0 && !meets:
		// Going by way of p keeps the overlap wound the same way as the rest.
		ps.side = append(ps.side, add(p, a), p, add(p, b))
	case dot >= ps.straight:
		ps.side = append(ps.side, add(p, a), add(p, b))
	case cross > 0:
		// The two sides cross at a+b scaled to reach both.
		k := hw2 / (hw2 + dot)
		ps.side = append(ps.side, geom.Point{X: p.X + (a.X+b.X)*k, Y: p.Y + (a.Y+b.Y)*k})
	case ps.style.Join == MiterJoin && 2*hw2 <= ps.style.MiterLimit*ps.style.MiterLimit*(hw2+dot):
		k := hw2 / (hw2 + dot)
		ps.side = append(ps.side, geom.Point{X: p.X + (a.X+b.X)*k, Y: p.Y + (a.Y+b.Y)*k})
	case ps.style.Join != RoundJoin:
		ps.side = append(ps.side, add(p, a), add(p, b))
	default:
		ps.around(p, a, math.Atan2(float64(-cross), float64(dot)))
		ps.side = append(ps.side, add(p, b))
	}
}

// around appends to side the arc round p from p+n, turning right by angle.
func (ps *pathScratch) around(p, n geom.Point, angle float64) {
	k := max(int(math.Ceil(angle/ps.turn)), 1)
	s, c := math.Sincos(-angle / float64(k))
	sin, cos := float32(s), float32(c)
	ps.side = append(ps.side, add(p, n))
	for range k {
		n = geom.Point{X: n.X*cos - n.Y*sin, Y: n.X*sin + n.Y*cos}
		ps.side = append(ps.side, add(p, n))
	}
}

func add(a, b geom.Point) geom.Point { return geom.Point{X: a.X + b.X, Y: a.Y + b.Y} }
