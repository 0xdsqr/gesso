// Package raster turns outlines into 8-bit coverage masks: how much of each
// pixel a shape covers.
//
// # Method
//
// Picture sweeping along a row of pixels from the left, keeping count of the
// outline's edges passed: going down adds, going up subtracts, and the count
// anywhere is the winding number there. To get coverage rather than a yes or
// no, an edge counts by area. One that crosses the whole height of a pixel
// through its middle adds half there and the other half in the next pixel,
// since everything further right is wholly past it.
//
// Each edge therefore writes only to the pixels it passes through, the
// accumulation buffer, and one running sum per row then gives exact coverage
// for everything, without sorting edges or sampling. Along a row most pixels
// have no edge and so the same coverage as the one before. A bitmap records
// which blocks of pixels do have one, and the rest are filled in bulk.
package raster

import (
	"math"
	"math/bits"
)

// blockBits is the log of how many pixels one bit of touched stands for.
const blockBits = 3

// Rasterizer accumulates closed outlines and reads out their coverage. Set
// its size with Reset before use; its memory is reused from one mask to the
// next. Coordinates are in pixels from the mask's top left, and may lie
// outside it.
type Rasterizer struct {
	w, h int

	// acc has a row of w+1 sums per row of pixels, the last for what edges
	// in the last pixel add after it. All are zero outside touched blocks.
	stride int
	acc    []float32
	// touched has words uint64s per row, a bit for each block of sums.
	words   int
	touched []uint64
	dirty   bool

	startX, startY float32
	x, y           float32
}

// Rule says which points an outline encloses.
type Rule uint8

const (
	// NonZero fills every point the outline winds around.
	NonZero Rule = iota
	// EvenOdd fills points the outline winds around an odd number of times.
	EvenOdd
)

// Reset starts a new mask of w by h pixels.
func (z *Rasterizer) Reset(w, h int) {
	if z.dirty {
		clear(z.acc)
		clear(z.touched)
	}
	z.w, z.h = w, h
	z.stride = w + 1
	z.words = (z.stride + 64<<blockBits - 1) / (64 << blockBits)
	z.acc = zeroed(z.acc, z.stride*h)
	z.touched = zeroed(z.touched, z.words*h)
	z.dirty = false
	z.startX, z.startY, z.x, z.y = 0, 0, 0, 0
}

// zeroed returns s, all of whose memory is zero, at length n.
func zeroed[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	return s[:n]
}

// MoveTo closes the outline in progress and starts another at (x, y).
func (z *Rasterizer) MoveTo(x, y float32) {
	z.Close()
	z.startX, z.startY, z.x, z.y = x, y, x, y
}

// LineTo adds a line to (x, y).
func (z *Rasterizer) LineTo(x, y float32) {
	z.line(z.x, z.y, x, y)
	z.x, z.y = x, y
}

// QuadTo adds a quadratic Bézier curve to (x, y) with control point (cx, cy).
func (z *Rasterizer) QuadTo(cx, cy, x, y float32) {
	x0, y0 := z.x, z.y
	n := QuadSteps(x0, y0, cx, cy, x, y)
	for i := 1; i < n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		a, b, c := u*u, 2*u*t, t*t
		z.LineTo(a*x0+b*cx+c*x, a*y0+b*cy+c*y)
	}
	z.LineTo(x, y)
}

// CubeTo adds a cubic Bézier curve to (x, y) with control points (bx, by) and
// (cx, cy).
func (z *Rasterizer) CubeTo(bx, by, cx, cy, x, y float32) {
	x0, y0 := z.x, z.y
	n := CubicSteps(x0, y0, bx, by, cx, cy, x, y)
	for i := 1; i < n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		z.LineTo(a*x0+b*bx+c*cx+d*x, a*y0+b*by+c*cy+d*y)
	}
	z.LineTo(x, y)
}

// Close joins the outline in progress back to its start.
func (z *Rasterizer) Close() {
	if z.x != z.startX || z.y != z.startY {
		z.LineTo(z.startX, z.startY)
	}
}

// tolerance is how far, in pixels, the lines drawn for a curve may stray
// from it, and maxSteps the most there are.
const (
	tolerance = 0.05
	maxSteps  = 256
)

// QuadSteps returns how many lines are needed to draw a quadratic curve.
//
// A chord strays from a curve by at most h²/8 times the curve's second
// derivative, h being the step in t. For a quadratic that derivative is
// constant, twice p0 - 2p1 + p2.
func QuadSteps(x0, y0, cx, cy, x, y float32) int {
	return steps(hypot(x0-2*cx+x, y0-2*cy+y) / 4)
}

// CubicSteps returns how many lines are needed to draw a cubic curve, whose
// second derivative is at most six times the larger of its two control
// points' second differences.
func CubicSteps(x0, y0, bx, by, cx, cy, x, y float32) int {
	return steps(max(hypot(x0-2*bx+cx, y0-2*by+cy), hypot(bx-2*cx+x, by-2*cy+y)) * 6 / 8)
}

// steps returns the least n for which e/n² is within tolerance.
func steps(e float32) int {
	n := float32(math.Sqrt(float64(e / tolerance)))
	if !(n < maxSteps) { // or is NaN
		return maxSteps
	}
	return int(n) + 1
}

func hypot(x, y float32) float32 { return float32(math.Sqrt(float64(x*x + y*y))) }

// far is the largest coordinate edges are drawn with.
const far = 1e9

// line adds the edge from (x0, y0) to (x1, y1).
func (z *Rasterizer) line(x0, y0, x1, y1 float32) {
	dir := float32(1)
	if y0 > y1 {
		dir, x0, y0, x1, y1 = -1, x1, y1, x0, y0
	}
	h := float32(z.h)
	if !(y0 < y1) || !(y1 > 0) || !(y0 < h) {
		return // level, above, below, or not a number
	}
	// Numbers too large to calculate with are brought in to where the edge
	// is still far outside any mask.
	if !(y0 >= -far && y1 <= far && x0 >= -far && x0 <= far && x1 >= -far && x1 <= far) {
		if x0 != x0 || x1 != x1 {
			return
		}
		x0, y0 = min(max(x0, -far), far), max(y0, -far)
		x1, y1 = min(max(x1, -far), far), min(y1, far)
	}
	slope := (x1 - x0) / (y1 - y0)
	if slope-slope != 0 {
		return // of next to no height
	}
	z.dirty = true
	top, bottom := max(y0, 0), min(y1, h)
	w := float32(z.w)
	x := x0 + (top-y0)*slope
	for y := int(top); top < bottom; y++ {
		next := min(float32(y+1), bottom)
		xn := x0 + (next-y0)*slope
		if next == y1 {
			xn = x1
		}
		l, r := x, xn
		if l > r {
			l, r = r, l
		}
		d := (next - top) * dir
		row := z.acc[y*z.stride:][:z.stride]
		mark := z.touched[y*z.words:][:z.words]
		if c := int(l); l >= 0 && r < w && r <= float32(c+1) {
			// Within one pixel, as most edges of small shapes are.
			right := d * ((l+r)/2 - float32(c))
			row[c] += d - right
			row[c+1] += right
			mark[c>>(blockBits+6)] |= 1 << (c >> blockBits & 63)
			c++
			mark[c>>(blockBits+6)] |= 1 << (c >> blockBits & 63)
		} else {
			span(row, mark, l, r, d, w)
		}
		top, x = next, xn
	}
}

// span adds to a row an edge that crosses it from x = l to x = r, with signed
// height d, where the mask is w wide.
func span(row []float32, mark []uint64, l, r, d, w float32) {
	if l >= w {
		return // right of everything
	}
	if r <= 0 {
		// Left of everything, so the whole height counts for every pixel.
		row[0] += d
		mark[0] |= 1
		return
	}
	perX := float32(0) // height for each unit of x
	if r > l {
		perX = d / (r - l)
	}
	if l < 0 {
		row[0] += -l * perX
		mark[0] |= 1
		d += l * perX
		l = 0
	}
	if r > w {
		d -= (r - w) * perX
		r = w
	}
	c := int(l)
	first := c
	if c == len(row)-1 { // l rounds to the right edge
		return
	}
	if r <= float32(c+1) {
		right := d * ((l+r)/2 - float32(c))
		row[c] += d - right
		row[c+1] += right
		c++
	} else {
		// The pixel where the edge enters, those it crosses, and the one
		// where it leaves.
		in := float32(c+1) - l
		part := in * perX
		right := part * (1 - in/2)
		row[c] += part - right
		row[c+1] += right
		c++
		last := int(r)
		half := perX / 2
		for ; c < last; c++ {
			row[c] += half
			row[c+1] += half
		}
		if out := r - float32(last); out > 0 {
			part = out * perX
			right = part * out / 2
			row[c] += part - right
			row[c+1] += right
			c++
		}
	}
	for b := first >> blockBits; b <= c>>blockBits; b++ {
		mark[b>>6] |= 1 << (b & 63)
	}
}

// Mask writes the coverage of everything added since Reset to dst, which has
// w*h bytes: 0 for pixels outside, 255 for those inside. The rasterizer is
// then empty.
func (z *Rasterizer) Mask(dst []byte, rule Rule) {
	for y := range z.h {
		row := z.acc[y*z.stride:][:z.stride]
		out := dst[y*z.w:][:z.w]
		var sum float32
		done := 0 // pixels written
		for i, word := range z.touched[y*z.words:][:z.words] {
			z.touched[y*z.words+i] = 0
			for word != 0 {
				b := bits.TrailingZeros64(word)
				n := bits.TrailingZeros64(^(word >> b)) // blocks in a row
				word &^= (1<<n - 1) << b
				from := min((i*64+b)<<blockBits, z.w)
				to := min((i*64+b+n)<<blockBits, z.w)
				fill(out[done:from], cover(sum, rule))
				if rule == EvenOdd {
					for x := from; x < to; x++ {
						sum += row[x]
						out[x] = cover(sum, EvenOdd)
					}
				} else {
					sum = accumulate(out[from:to], row[from:to], sum)
				}
				clear(row[from:to])
				done = to
			}
		}
		row[z.w] = 0
		fill(out[done:], cover(sum, rule))
	}
	z.dirty = false
}

// accumulate writes the coverage for each of the sums to out, starting from
// and returning the running sum.
func accumulate(out []byte, sums []float32, sum float32) float32 {
	sums = sums[:len(out)]
	for x := range out {
		sum += sums[x]
		a := math.Float32frombits(math.Float32bits(sum) &^ (1 << 31))
		out[x] = uint8(min(a, 1)*255 + 0.5)
	}
	return sum
}

func cover(sum float32, rule Rule) uint8 {
	a := math.Float32frombits(math.Float32bits(sum) &^ (1 << 31))
	if rule == EvenOdd {
		a -= 2 * float32(int32(a/2))
		if a > 1 {
			a = 2 - a
		}
	}
	return uint8(min(a, 1)*255 + 0.5)
}

func fill(dst []byte, v uint8) {
	if v == 0 {
		clear(dst)
		return
	}
	if len(dst) == 0 {
		return
	}
	dst[0] = v
	for n := 1; n < len(dst); n *= 2 {
		copy(dst[n:], dst[:n])
	}
}
