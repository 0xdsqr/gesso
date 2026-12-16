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
