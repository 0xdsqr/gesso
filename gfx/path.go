package gfx

import (
	"image"
	"math"

	"golang.org/x/image/vector"

	"github.com/0xdsqr/vellum/geom"
)

type Path struct {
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

func (p *Path) MoveTo(x, y float32) {
	p.subs = append(p.subs, subpath{pts: []pathPt{{p: geom.Point{X: x, Y: y}}}})
}

func (p *Path) LineTo(x, y float32) { p.add(pathPt{p: geom.Point{X: x, Y: y}}) }

func (p *Path) QuadTo(cx, cy, x, y float32) {
	p.add(pathPt{op: 1, c1: geom.Point{X: cx, Y: cy}, p: geom.Point{X: x, Y: y}})
}

func (p *Path) CubeTo(c1x, c1y, c2x, c2y, x, y float32) {
	p.add(pathPt{op: 2, c1: geom.Point{X: c1x, Y: c1y}, c2: geom.Point{X: c2x, Y: c2y}, p: geom.Point{X: x, Y: y}})
}

func (p *Path) Arc(cx, cy, r, a0, a1 float32) {
	steps := max(int(math.Ceil(math.Abs(float64(a1-a0))/(math.Pi/16))), 1)
	for i := 0; i <= steps; i++ {
		a := float64(a0 + (a1-a0)*float32(i)/float32(steps))
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if i == 0 && len(p.subs) == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
}

func (p *Path) Circle(cx, cy, r float32) {
	p.MoveTo(cx+r, cy)
	p.Arc(cx, cy, r, 0, 2*math.Pi)
	p.Close()
}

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
	pts    []geom.Point
	closed bool
}

func (p *Path) flatten(scale float32) []polyline {
	out := make([]polyline, 0, len(p.subs))
	sc := func(q geom.Point) geom.Point { return geom.Point{X: q.X * scale, Y: q.Y * scale} }
	for _, s := range p.subs {
		pl := polyline{closed: s.closed}
		for i, pt := range s.pts {
			end := sc(pt.p)
			if i == 0 || pt.op == 0 {
				pl.pts = append(pl.pts, end)
				continue
			}
			from := pl.pts[len(pl.pts)-1]
			c1, c2 := sc(pt.c1), sc(pt.c2)
			n := curveSteps(from, c1, c2, end)
			for k := 1; k <= n; k++ {
				t := float32(k) / float32(n)
				if pt.op == 1 {
					pl.pts = append(pl.pts, quad(from, c1, end, t))
				} else {
					pl.pts = append(pl.pts, cubic(from, c1, c2, end, t))
				}
			}
		}
		out = append(out, pl)
	}
	return out
}

func curveSteps(a, b, c, d geom.Point) int {
	l := dist(a, b) + dist(b, c) + dist(c, d)
	return min(max(int(l/2), 2), 64)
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

func (c *Canvas) FillPath(p *Path, col Color) {
	if col.A == 0 {
		return
	}
	c.rasterize(p.flatten(c.Scale), 0, col, nil)
}

func (c *Canvas) FillPathLinear(p *Path, a, b geom.Point, c0, c1 Color) {
	ax, ay := a.X*c.Scale, a.Y*c.Scale
	dx, dy := (b.X-a.X)*c.Scale, (b.Y-a.Y)*c.Scale
	l2 := dx*dx + dy*dy
	c.rasterize(p.flatten(c.Scale), 0, c0, func(x, y float32) Color {
		t := float32(0)
		if l2 > 0 {
			t = clamp01(((x-ax)*dx + (y-ay)*dy) / l2)
		}
		return Lerp(c0, c1, t)
	})
}

func Lerp(a, b Color, t float32) Color {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return Color{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

func (c *Canvas) StrokePath(p *Path, width float32, col Color) {
	if col.A == 0 || width <= 0 {
		return
	}
	c.rasterize(p.flatten(c.Scale), width*c.Scale/2, col, nil)
}

func (c *Canvas) rasterize(pls []polyline, hw float32, col Color, shade func(x, y float32) Color) {
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, pl := range pls {
		for _, q := range pl.pts {
			minX, minY = min(minX, q.X), min(minY, q.Y)
			maxX, maxY = max(maxX, q.X), max(maxY, q.Y)
		}
	}
	x0 := max(int(math.Floor(float64(minX-hw)))-1, c.clip.x0)
	y0 := max(int(math.Floor(float64(minY-hw)))-1, c.clip.y0)
	x1 := min(int(math.Ceil(float64(maxX+hw)))+1, c.clip.x1)
	y1 := min(int(math.Ceil(float64(maxY+hw)))+1, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	w, h := x1-x0, y1-y0
	z := vector.NewRasterizer(w, h)
	ox, oy := float32(x0), float32(y0)
	poly := func(pts ...geom.Point) {
		z.MoveTo(pts[0].X-ox, pts[0].Y-oy)
		for _, q := range pts[1:] {
			z.LineTo(q.X-ox, q.Y-oy)
		}
		z.ClosePath()
	}
	for _, pl := range pls {
		if len(pl.pts) == 0 {
			continue
		}
		if hw == 0 {
			if len(pl.pts) >= 3 {
				poly(pl.pts...)
			}
			continue
		}
		strokePolyline(pl, hw, poly)
	}
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	if shade == nil {
		c.BlendMask(mask.Pix, w, h, mask.Stride, x0, y0, col)
		return
	}
	for py := range h {
		row := c.Pix[(y0+py)*c.Stride:]
		for px := range w {
			if m := mask.Pix[py*mask.Stride+px]; m != 0 {
				x := x0 + px
				blend(row[x*4:x*4+4], shade(float32(x)+0.5, float32(y0+py)+0.5), uint32(m))
			}
		}
	}
}

func strokePolyline(pl polyline, hw float32, poly func(...geom.Point)) {
	pts := pl.pts
	if pl.closed && len(pts) > 1 && pts[0] != pts[len(pts)-1] {
		pts = append(pts[:len(pts):len(pts)], pts[0])
	}
	for i, a := range pts {
		disc(a, hw, poly)
		if i == 0 {
			continue
		}
		p0 := pts[i-1]
		l := dist(p0, a)
		if l == 0 {
			continue
		}
		nx, ny := -(a.Y-p0.Y)/l*hw, (a.X-p0.X)/l*hw
		poly(
			geom.Point{X: p0.X + nx, Y: p0.Y + ny},
			geom.Point{X: a.X + nx, Y: a.Y + ny},
			geom.Point{X: a.X - nx, Y: a.Y - ny},
			geom.Point{X: p0.X - nx, Y: p0.Y - ny},
		)
	}
}

func disc(c geom.Point, r float32, poly func(...geom.Point)) {
	const n = 16
	var pts [n]geom.Point
	for i := range n {
		a := -2 * math.Pi * float64(i) / n
		pts[i] = geom.Point{X: c.X + r*float32(math.Cos(a)), Y: c.Y + r*float32(math.Sin(a))}
	}
	poly(pts[:]...)
}
