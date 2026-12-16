package gfx

import (
	"math"

	"github.com/0xdsqr/gesso/geom"
)

// pxClamp converts v to an int clamped to [lo, hi]; NaN gives lo. It keeps
// coordinates far outside the canvas, or not finite, from overflowing when
// they become pixel indices.
func pxClamp(v float64, lo, hi int) int {
	if !(v > float64(lo)) {
		return lo
	}
	if v >= float64(hi) {
		return hi
	}
	return int(v)
}

// clampRect returns r, in pixels, with any edge more than margin outside the
// clip moved in to margin, so that the arithmetic on it stays precise. What
// shows inside the clip is unchanged as long as margin covers everything
// drawn near an edge, such as a rounded corner. ok is false when r has a NaN
// or lies wholly outside.
func (c *Canvas) clampRect(r geom.Rect, margin float32) (_ geom.Rect, ok bool) {
	x0, y0 := float64(r.X), float64(r.Y)
	x1, y1 := x0+float64(r.W), y0+float64(r.H)
	if !(x0 <= x1 && y0 <= y1) {
		return r, false
	}
	m := float64(margin)
	x0, x1 = max(x0, float64(c.clip.x0)-m), min(x1, float64(c.clip.x1)+m)
	y0, y1 = max(y0, float64(c.clip.y0)-m), min(y1, float64(c.clip.y1)+m)
	if !(x0 < x1 && y0 < y1) {
		return r, false
	}
	return geom.Rect{X: float32(x0), Y: float32(y0), W: float32(x1 - x0), H: float32(y1 - y0)}, true
}

type vec struct{ x, y float64 }

// polyClipped adds the polygon pts, which reaches outside the mask, clipped
// to the mask with a pixel to spare. The rasterizer would otherwise walk
// every row and column out to far-off points, losing precision on the way.
// Clipping keeps the winding number of every point inside, so the fill is
// unchanged. A polygon with a point that is not finite is left out.
func (ps *pathScratch) polyClipped(pts []geom.Point) {
	a := ps.clipA[:0]
	for _, q := range pts {
		x, y := float64(q.X)-float64(ps.ox), float64(q.Y)-float64(ps.oy)
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return
		}
		a = append(a, vec{x, y})
	}
	b := ps.clipB[:0]
	b = clipEdge(a, b, -1, false, false)
	a = clipEdge(b, a[:0], float64(ps.w+1), false, true)
	b = clipEdge(a, b[:0], -1, true, false)
	a = clipEdge(b, a[:0], float64(ps.h+1), true, true)
	ps.clipA, ps.clipB = a, b
	if len(a) < 3 {
		return
	}
	out := ps.clipOut[:0]
	for _, v := range a {
		out = append(out, geom.Point{X: float32(v.x), Y: float32(v.y)})
	}
	ps.clipOut = out
	ps.emit(out, 0, 0)
}

// clipEdge appends to out the polygon in clipped against one edge of the
// mask, the Sutherland-Hodgman way: the half-plane x >= bound, or x <= bound
// if below, with y in place of x if vertical.
func clipEdge(in, out []vec, bound float64, vertical, below bool) []vec {
	if len(in) == 0 {
		return out
	}
	inside := func(v vec) bool {
		c := v.x
		if vertical {
			c = v.y
		}
		if below {
			return c <= bound
		}
		return c >= bound
	}
	prev := in[len(in)-1]
	prevIn := inside(prev)
	for _, cur := range in {
		curIn := inside(cur)
		if curIn != prevIn {
			var t float64
			if vertical {
				t = (bound - prev.y) / (cur.y - prev.y)
				out = append(out, vec{prev.x + t*(cur.x-prev.x), bound})
			} else {
				t = (bound - prev.x) / (cur.x - prev.x)
				out = append(out, vec{bound, prev.y + t*(cur.y-prev.y)})
			}
		}
		if curIn {
			out = append(out, cur)
		}
		prev, prevIn = cur, curIn
	}
	return out
}

// evenOdd accumulates the signed area polygon edges sweep across each pixel
// of a w by h mask, and reads it out under the even-odd rule: a pixel
// enclosed an even number of times is empty. Rows are w+1 wide so that
// edges right of the mask have somewhere to go.
type evenOdd struct {
	w, h int
	acc  []float32
}

func (e *evenOdd) reset(w, h int) {
	e.w, e.h = w, h
	n := (w + 1) * h
	if cap(e.acc) < n {
		e.acc = make([]float32, n)
	}
	// readOut leaves the buffer zeroed.
	e.acc = e.acc[:n]
}

func (e *evenOdd) polygon(pts []geom.Point, ox, oy float32) {
	prev := pts[len(pts)-1]
	for _, q := range pts {
		e.line(prev.X-ox, prev.Y-oy, q.X-ox, q.Y-oy)
		prev = q
	}
}

// line adds the edge from (x0, y0) to (x1, y1). Each pixel row the edge
// crosses gets, in the cells it passes through, the part of its height
// that lies right of it, and the rest in the cell after, so that a running
// sum along the row gives each pixel its winding, counted by area.
func (e *evenOdd) line(x0, y0, x1, y1 float32) {
	dir := float32(1)
	if y0 > y1 {
		dir, x0, y0, x1, y1 = -1, x1, y1, x0, y0
	}
	if !(y1-y0 > 1e-6) {
		return
	}
	dxdy := (x1 - x0) / (y1 - y0)
	top := max(y0, 0)
	bottom := min(y1, float32(e.h))
	stride := e.w + 1
	for y := int(top); float32(y) < bottom; y++ {
		ya, yb := max(top, float32(y)), min(bottom, float32(y+1))
		if yb <= ya {
			continue
		}
		xa, xb := x0+(ya-y0)*dxdy, x0+(yb-y0)*dxdy
		e.span(e.acc[y*stride:(y+1)*stride], min(xa, xb), max(xa, xb), (yb-ya)*dir)
	}
}

// span adds to row the area of an edge crossing it from x = l to x = r,
// with signed height d.
func (e *evenOdd) span(row []float32, l, r, d float32) {
	w := float32(e.w)
	if r-l < 1e-6 {
		e.cell(row, (l+r)/2, d)
		return
	}
	slope := d / (r - l)
	if l < 0 {
		// Left of the mask the whole height counts for every pixel.
		x := min(r, 0)
		row[0] += (x - l) * slope
		l = x
	}
	if r > w {
		r = max(l, w)
	}
	for l < r {
		next := min(float32(math.Floor(float64(l)))+1, r)
		e.cell(row, (l+next)/2, (next-l)*slope)
		l = next
	}
}

// cell adds height d of an edge at x to the row.
func (e *evenOdd) cell(row []float32, x, d float32) {
	switch {
	case x <= 0:
		row[0] += d
	case x >= float32(e.w):
	default:
		c := int(x)
		f := x - float32(c)
		row[c] += d * (1 - f)
		row[c+1] += d * f
	}
}

// readOut writes the coverage to mask and clears the sums.
func (e *evenOdd) readOut(mask []byte) {
	stride := e.w + 1
	for y := range e.h {
		row := e.acc[y*stride : (y+1)*stride]
		out := mask[y*e.w : (y+1)*e.w]
		var sum float32
		for x := range out {
			sum += row[x]
			row[x] = 0
			a := sum
			if a < 0 {
				a = -a
			}
			a -= 2 * float32(int32(a/2))
			if a > 1 {
				a = 2 - a
			}
			out[x] = uint8(a * 255.99)
		}
		row[e.w] = 0
	}
}
