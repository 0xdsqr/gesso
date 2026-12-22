package gfx

import (
	"encoding/binary"
	"image"
	"math"
	"slices"

	"github.com/0xdsqr/gesso/geom"
)

// Canvas is a premultiplied RGBA pixel buffer that draws in logical points.
// A Canvas is not safe for concurrent use.
type Canvas struct {
	// Pix holds the premultiplied pixels, row by row.
	Pix []byte
	// Width is the width in device pixels.
	Width int
	// Height is the height in device pixels.
	Height int
	// Stride is the number of bytes between the starts of adjacent rows.
	Stride int
	// Scale is the number of device pixels per logical point: 2 on Retina.
	Scale float32
	// Damage is the area, in points, that the last frame changed. The window
	// sets it to the whole canvas before drawing; a drawer that repaints only
	// part of the canvas narrows it, and an empty Damage means the frame changed
	// nothing and need not be presented.
	Damage geom.Rect

	clip    pxRect
	clips   []pxRect
	scratch *pathScratch
	cov     []byte // one row of coverage, for FillShadowAround
}

type pxRect struct{ x0, y0, x1, y1 int }

// NewCanvas returns a canvas of w by h device pixels at the given scale.
func NewCanvas(w, h int, scale float32) *Canvas {
	c := &Canvas{}
	c.Resize(w, h, scale)
	return c
}

// Resize changes the canvas to w by h device pixels, reusing the buffer when
// it is large enough, and resets the clip. The pixels are kept when the size
// is unchanged, which partial repaint relies on; otherwise their contents are
// undefined.
func (c *Canvas) Resize(w, h int, scale float32) {
	w, h = max(w, 1), max(h, 1)
	n := w * h * 4
	if cap(c.Pix) < n {
		c.Pix = make([]byte, n)
	}
	c.Pix = c.Pix[:n]
	c.Width, c.Height, c.Stride, c.Scale = w, h, w*4, scale
	c.clip = pxRect{0, 0, w, h}
	c.clips = c.clips[:0]
}

// Size returns the canvas size in logical points.
func (c *Canvas) Size() geom.Size {
	return geom.Size{W: float32(c.Width) / c.Scale, H: float32(c.Height) / c.Scale}
}

// Image returns an [image.RGBA] that shares the canvas's pixels, for encoding
// or inspecting a frame. Its pixels are premultiplied, as image.RGBA expects.
func (c *Canvas) Image() *image.RGBA {
	return &image.RGBA{Pix: c.Pix, Stride: c.Stride, Rect: image.Rect(0, 0, c.Width, c.Height)}
}

// PushClip limits drawing to r intersected with the current clip, rounded out
// to whole pixels, until the matching [Canvas.PopClip]. A rect with a NaN
// clips everything away.
func (c *Canvas) PushClip(r geom.Rect) {
	// An edge within a hair of a pixel's is on it. The same edge worked out
	// two ways may otherwise land in two pixels.
	const hair = 1.0 / 256
	c.clips = append(c.clips, c.clip)
	p := c.toPx(r)
	x0 := pxClamp(math.Floor(float64(p.X)+hair), c.clip.x0, c.clip.x1)
	y0 := pxClamp(math.Floor(float64(p.Y)+hair), c.clip.y0, c.clip.y1)
	c.clip = pxRect{
		x0, y0,
		pxClamp(math.Ceil(float64(p.X)+float64(p.W)-hair), x0, c.clip.x1),
		pxClamp(math.Ceil(float64(p.Y)+float64(p.H)-hair), y0, c.clip.y1),
	}
}

// ClipRect returns the current clip in logical points.
func (c *Canvas) ClipRect() geom.Rect {
	return geom.Rect{
		X: float32(c.clip.x0) / c.Scale, Y: float32(c.clip.y0) / c.Scale,
		W: float32(c.clip.x1-c.clip.x0) / c.Scale, H: float32(c.clip.y1-c.clip.y0) / c.Scale,
	}
}

// PopClip restores the clip that was current before the last
// [Canvas.PushClip].
func (c *Canvas) PopClip() {
	n := len(c.clips) - 1
	c.clip, c.clips = c.clips[n], c.clips[:n]
}

// Clear fills the whole canvas with col, ignoring the clip.
func (c *Canvas) Clear(col Color) {
	p := premul(col, 255)
	if len(c.Pix) == 0 {
		return
	}
	row := c.Pix[:c.Stride]
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = p[0], p[1], p[2], p[3]
	}
	for off := c.Stride; off < len(c.Pix); off *= 2 {
		copy(c.Pix[off:], c.Pix[:off])
	}
}

// FillRect fills r with col, anti-aliasing edges that fall between pixels.
func (c *Canvas) FillRect(r geom.Rect, col Color) {
	c.FillRoundRect(r, 0, col)
}

// FillRoundRect fills r with corners rounded to radius.
func (c *Canvas) FillRoundRect(r geom.Rect, radius float32, col Color) {
	c.FillRoundRectAround(r, radius, col, geom.Rect{})
}

// FillRoundRectAround is [Canvas.FillRoundRect] for when hole is about to be
// painted over with something opaque: it may leave pixels wholly inside hole
// as they are, to save time.
func (c *Canvas) FillRoundRectAround(r geom.Rect, radius float32, col Color, hole geom.Rect) {
	if col.A == 0 || r.Empty() {
		return
	}
	c.roundRect(c.toPx(r), radius*c.Scale, -1, col, c.within(hole))
}

// StrokeRoundRect draws a line width points wide just inside the edge of r,
// with corners rounded to radius.
func (c *Canvas) StrokeRoundRect(r geom.Rect, radius, width float32, col Color) {
	if col.A == 0 || r.Empty() || width <= 0 {
		return
	}
	c.roundRect(c.toPx(r), radius*c.Scale, width*c.Scale, col, pxRect{})
}

// BlendMask paints col through an 8-bit coverage mask of mw by mh pixels,
// whose rows are mstride bytes apart, with its top-left corner at device
// pixel (x, y). Text glyphs are drawn this way.
func (c *Canvas) BlendMask(mask []byte, mw, mh, mstride, x, y int, col Color) {
	x0, y0 := max(x, c.clip.x0), max(y, c.clip.y0)
	x1, y1 := min(x+mw, c.clip.x1), min(y+mh, c.clip.y1)
	if x0 >= x1 || col.A == 0 {
		return
	}
	solid := uint32(col.R) | uint32(col.G)<<8 | uint32(col.B)<<16 | 0xff000000
	crb := uint32(col.R) | uint32(col.B)<<16
	cag := uint32(col.G) | 0xff<<16
	ca := uint32(col.A)
	for py := y0; py < y1; py++ {
		mo := (py-y)*mstride - x
		mrow := mask[mo+x0 : mo+x1]
		drow := c.Pix[py*c.Stride+x0*4 : py*c.Stride+x1*4]
		for i, m := range mrow {
			if m == 0 {
				continue
			}
			px := drow[i*4 : i*4+4 : i*4+4]
			a := uint32(m)
			if ca != 255 {
				a = ca * a / 255
			}
			if a == 255 {
				binary.LittleEndian.PutUint32(px, solid)
				continue
			}
			d := binary.LittleEndian.Uint32(px)
			ia := 255 - a
			rb := crb*a + (d&0x00ff00ff)*ia + 0x00800080
			rb = (rb + (rb>>8)&0x00ff00ff) >> 8 & 0x00ff00ff
			ag := cag*a + (d>>8&0x00ff00ff)*ia + 0x00800080
			ag = (ag + (ag>>8)&0x00ff00ff) &^ 0x00ff00ff
			binary.LittleEndian.PutUint32(px, rb|ag)
		}
	}
}

// BlendImage composites src over the canvas with its top-left corner at
// device pixel (x, y), using source-over blending.
func (c *Canvas) BlendImage(src *Canvas, x, y int) {
	x0, y0 := max(x, c.clip.x0), max(y, c.clip.y0)
	x1, y1 := min(x+src.Width, c.clip.x1), min(y+src.Height, c.clip.y1)
	for py := y0; py < y1; py++ {
		srow := src.Pix[(py-y)*src.Stride:]
		drow := c.Pix[py*c.Stride:]
		for px := x0; px < x1; px++ {
			s := srow[(px-x)*4 : (px-x)*4+4]
			if s[3] == 0 {
				continue
			}
			d := drow[px*4 : px*4+4]
			ia := 255 - uint32(s[3])
			for k := range 4 {
				d[k] = uint8(uint32(s[k]) + (uint32(d[k])*ia+127)/255)
			}
		}
	}
}

func (c *Canvas) toPx(r geom.Rect) geom.Rect {
	s := c.Scale
	return geom.Rect{X: r.X * s, Y: r.Y * s, W: r.W * s, H: r.H * s}
}

// within returns the pixels of the clip that are wholly inside r.
func (c *Canvas) within(r geom.Rect) pxRect {
	p := c.toPx(r)
	x0 := pxClamp(math.Ceil(float64(p.X)), c.clip.x0, c.clip.x1)
	y0 := pxClamp(math.Ceil(float64(p.Y)), c.clip.y0, c.clip.y1)
	return pxRect{
		x0, y0,
		pxClamp(math.Floor(float64(p.X)+float64(p.W)), x0, c.clip.x1),
		pxClamp(math.Floor(float64(p.Y)+float64(p.H)), y0, c.clip.y1),
	}
}

// roundRect fills a rounded rectangle in pixels, or strokes it if stroke is
// positive. It may leave out pixels inside hole.
func (c *Canvas) roundRect(r geom.Rect, radius, stroke float32, col Color, hole pxRect) {
	if !(radius > 0) {
		radius = 0
	}
	radius = min(radius, r.W/2, r.H/2)
	// Edges far outside the clip move in, past where corners or the stroke
	// could show, so the arithmetic below stays precise. The rect stays at
	// least twice the radius across wherever it meets the clip.
	r, ok := c.clampRect(r, 2*radius+max(stroke, 0)+2)
	if !ok {
		return
	}
	x0 := pxClamp(math.Floor(float64(r.X)), c.clip.x0, c.clip.x1)
	y0 := pxClamp(math.Floor(float64(r.Y)), c.clip.y0, c.clip.y1)
	x1 := pxClamp(math.Ceil(float64(r.X)+float64(r.W)), c.clip.x0, c.clip.x1)
	y1 := pxClamp(math.Ceil(float64(r.Y)+float64(r.H)), c.clip.y0, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	hw, hh := r.W/2, r.H/2
	inner := radius
	if stroke > 0 {
		inner = max(radius-stroke, 0)
	}
	// How much of the pixel around p lies between lo and hi.
	along := func(p, lo, hi float32) float32 { return max(min(p+0.5, hi)-max(p-0.5, lo), 0) }
	hollow := stroke > 0 && hw > stroke && hh > stroke
	coverage := func(px, py float32) float32 {
		if radius == 0 {
			a := along(px, cx-hw, cx+hw) * along(py, cy-hh, cy+hh)
			if hollow {
				a -= along(px, cx-hw+stroke, cx+hw-stroke) * along(py, cy-hh+stroke, cy+hh-stroke)
			}
			return a
		}
		d := sdRoundRect(px-cx, py-cy, hw, hh, radius)
		a := clamp01(0.5 - d)
		if hollow {
			di := sdRoundRect(px-cx, py-cy, hw-stroke, hh-stroke, inner)
			a -= clamp01(0.5 - di)
		}
		return a
	}
	cover := func(px, py float32) uint32 {
		if a := coverage(px, py); a > 0 {
			return uint32(a*255 + 0.5)
		}
		return 0
	}

	// Away from the corners coverage depends on x or y alone: the columns
	// from fx0 to fx1 are alike along any row, and the rows from fy0 to fy1
	// down any column.
	corner := radius
	if stroke > 0 {
		corner = max(radius, stroke+inner)
	}
	fx0, fx1 := alike(cx, hw-corner-2, x0, x1)
	fy0, fy1 := alike(cy, hh-corner-2, y0, y1)

	var spans [maxRowSpans]rowSpan
	n := 0
	b0, b1 := float32(-1), float32(-1)
	for py := y0; py < y1; py++ {
		fy := float32(py) + 0.5
		dy := abs(fy - cy)
		bOut := halfAt(dy, hw+1, hh+1, radius+1)
		if bOut < 0 {
			continue
		}
		if stroke > 0 {
			b0 = halfAt(dy, hw-stroke-1, hh-stroke-1, max(inner-1, 0))
			b1 = max(halfAt(dy, hw-stroke+1, hh-stroke+1, inner+1), b0)
		}
		b2 := max(halfAt(dy, hw-1, hh-1, max(radius-1, 0)), b1)
		b3 := max(bOut, b2)
		row := c.Pix[py*c.Stride:]
		keep := py == fy0 && fy1 > fy0 // the spans of this row, for those like it
		put := func(s rowSpan) {
			if !keep {
				s.paint(row, col)
				return
			}
			if n < len(spans) {
				spans[n] = s
			}
			n++
		}
		edge := func(from, to int) {
			for px := from; px < to; px++ {
				end := px + 1
				if px >= fx0 && px < fx1 {
					end = min(fx1, to)
				}
				if cov := cover(float32(px)+0.5, fy); cov > 0 {
					put(rowSpan{px, end, cov, false})
				}
				px = end - 1
			}
		}
		edges := func(lo, hi float32) {
			l0, l1, r0, r1 := band(cx, lo, hi, x0, x1)
			edge(l0, l1)
			edge(r0, r1)
		}
		if stroke > 0 {
			edges(b0, b1)
		}
		if b2 > b1 {
			l0, l1, r0, r1 := band(cx, b1, b2, x0, x1)
			if l1 > l0 {
				put(rowSpan{l0, l1, 255, true})
			}
			if r1 > r0 {
				put(rowSpan{r0, r1, 255, true})
			}
		}
		edges(b2, b3)
		if !keep {
			continue
		}
		if n > len(spans) {
			// Too many to keep, so draw this row and the rest one by one.
			fy0, fy1, n = 0, 0, 0
			py--
			continue
		}
		c.paintRows(spans[:n], fy0, fy1, col, hole)
		py = fy1 - 1
	}
}

// alike returns the pixels, within lo to hi, whose centres are no more than
// half from c. It returns none when the numbers are too large to be sure.
func alike(c, half float32, lo, hi int) (int, int) {
	if !(half >= 0 && half < 1<<20) {
		return lo, lo
	}
	a := pxClamp(math.Ceil(float64(c-half-0.5)), lo, hi)
	return a, pxClamp(math.Floor(float64(c+half-0.5))+1, a, hi)
}

// rowSpan is a run of pixels in a row with the same coverage. Pixels of the
// body of a shape, wholly covered, are blended with rounding of their own.
type rowSpan struct {
	x0, x1 int
	cov    uint32
	body   bool
}

const maxRowSpans = 24

func (s rowSpan) paint(row []byte, col Color) {
	switch {
	case s.body:
		fillSpan(row[s.x0*4:s.x1*4], col)
	case s.x1 == s.x0+1:
		blend(row[s.x0*4:s.x0*4+4], col, s.cov)
	default:
		blendSpan(row[s.x0*4:s.x1*4], col, s.cov)
	}
}

// paintRows draws the same spans, which do not overlap, in each of the rows
// from y0 to y1, leaving the hole out of the body.
func (c *Canvas) paintRows(spans []rowSpan, y0, y1 int, col Color, hole pxRect) {
	if col.A == 255 {
		// Edges on whole pixels are as solid as the body, so draw them with it.
		slices.SortFunc(spans, func(a, b rowSpan) int { return a.x0 - b.x0 })
		n := 0
		for _, s := range spans {
			s.body = s.cov == 255
			if n > 0 && s.body && spans[n-1].body && spans[n-1].x1 == s.x0 {
				spans[n-1].x1 = s.x1
				continue
			}
			spans[n] = s
			n++
		}
		spans = spans[:n]
	}
	for _, s := range spans {
		h0, h1 := max(hole.y0, y0), min(hole.y1, y1)
		if !s.body || h0 >= h1 || hole.x0 >= s.x1 || hole.x1 <= s.x0 {
			c.paintSpan(s, y0, y1, col)
			continue
		}
		left, right := s, s
		left.x1, right.x0 = max(hole.x0, s.x0), min(hole.x1, s.x1)
		c.paintSpan(s, y0, h0, col)
		c.paintSpan(left, h0, h1, col)
		c.paintSpan(right, h0, h1, col)
		c.paintSpan(s, h1, y1, col)
	}
}

// paintSpan draws s in each of the rows from y0 to y1.
func (c *Canvas) paintSpan(s rowSpan, y0, y1 int, col Color) {
	if s.x0 >= s.x1 || y0 >= y1 {
		return
	}
	first := c.Pix[y0*c.Stride:]
	s.paint(first, col)
	for y := y0 + 1; y < y1; y++ {
		row := c.Pix[y*c.Stride:]
		if s.body && col.A == 255 {
			copy(row[s.x0*4:s.x1*4], first[s.x0*4:s.x1*4])
		} else {
			s.paint(row, col)
		}
	}
}

func halfAt(dy, hw, hh, r float32) float32 {
	if hw <= 0 || hh <= 0 || dy > hh {
		return -1
	}
	r = min(r, hw, hh)
	if dy <= hh-r {
		return hw
	}
	t := dy - (hh - r)
	return hw - r + float32(math.Sqrt(float64(max(r*r-t*t, 0))))
}

func band(cx, lo, hi float32, x0, x1 int) (l0, l1, r0, r1 int) {
	first := int(math.Ceil(float64(cx - hi - 0.5)))
	last := int(math.Floor(float64(cx+hi-0.5))) + 1
	if lo < 0 {
		return max(first, x0), min(last, x1), 0, 0
	}
	l0, l1 = max(first, x0), min(int(math.Ceil(float64(cx-lo-0.5))), x1)
	r0, r1 = max(int(math.Floor(float64(cx+lo-0.5)))+1, x0), min(last, x1)
	if l1 > r0 {
		r0 = l1
	}
	return l0, l1, r0, r1
}

func sdRoundRect(x, y, hw, hh, r float32) float32 {
	qx := abs(x) - hw + r
	qy := abs(y) - hh + r
	ox, oy := max(qx, 0), max(qy, 0)
	outside := float32(math.Sqrt(float64(ox*ox + oy*oy)))
	return outside + min(max(qx, qy), 0) - r
}

// fillSpan paints col over the whole of span.
func fillSpan(span []byte, col Color) {
	p := premul(col, 255)
	switch p[3] {
	case 0:
		return
	case 255:
		span[0], span[1], span[2], span[3] = p[0], p[1], p[2], p[3]
		for off := 4; off < len(span); off *= 2 {
			copy(span[off:], span[:off])
		}
		return
	}
	ia := 255 - uint32(p[3])
	src := uint64(binary.LittleEndian.Uint32(p[:]))
	src |= src << 32
	n := len(span) &^ 7
	for i := 0; i < n; i += 8 {
		d := binary.LittleEndian.Uint64(span[i:])
		binary.LittleEndian.PutUint64(span[i:], src+scale2(d, uint64(ia)))
	}
	for i := n; i+4 <= len(span); i += 4 {
		d := span[i : i+4 : i+4]
		d[0] = p[0] + uint8((uint32(d[0])*ia+127)/255)
		d[1] = p[1] + uint8((uint32(d[1])*ia+127)/255)
		d[2] = p[2] + uint8((uint32(d[2])*ia+127)/255)
		d[3] = p[3] + uint8((uint32(d[3])*ia+127)/255)
	}
}

const lanes = 0x00ff00ff00ff00ff

func scale2(d, a uint64) uint64 {
	rb := (d&lanes)*a + 0x0080008000800080
	rb = ((rb + (rb>>8)&lanes) >> 8) & lanes
	ag := ((d>>8)&lanes)*a + 0x0080008000800080
	ag = (ag + (ag>>8)&lanes) &^ lanes
	return rb | ag
}

// blend paints col over one pixel with coverage cov. Red and blue are
// calculated in one word and green and alpha in another, each product
// divided by 255 and rounded to the nearest.
func blend(dst []byte, col Color, cov uint32) {
	a := uint32(col.A) * cov / 255
	d := binary.LittleEndian.Uint32(dst)
	ia := 255 - a
	rb := (uint32(col.R)|uint32(col.B)<<16)*a + (d&0x00ff00ff)*ia + 0x00800080
	rb = (rb + (rb>>8)&0x00ff00ff) >> 8 & 0x00ff00ff
	ag := (uint32(col.G)|0xff<<16)*a + (d>>8&0x00ff00ff)*ia + 0x00800080
	ag = (ag + (ag>>8)&0x00ff00ff) &^ 0x00ff00ff
	binary.LittleEndian.PutUint32(dst, rb|ag)
}

// blendSpan is blend for a run of pixels, two at a time.
func blendSpan(span []byte, col Color, cov uint32) {
	a := uint64(uint32(col.A) * cov / 255)
	ia := 255 - a
	srb := (uint64(col.R)|uint64(col.B)<<16)*a + 0x00800080
	sag := (uint64(col.G)|0xff<<16)*a + 0x00800080
	srb |= srb << 32
	sag |= sag << 32
	for ; len(span) >= 8; span = span[8:] {
		d := binary.LittleEndian.Uint64(span)
		rb := srb + (d&lanes)*ia
		rb = (rb + (rb>>8)&lanes) >> 8 & lanes
		ag := sag + (d>>8&lanes)*ia
		ag = (ag + (ag>>8)&lanes) &^ lanes
		binary.LittleEndian.PutUint64(span, rb|ag)
	}
	if len(span) >= 4 {
		blend(span, col, cov)
	}
}

func premul(c Color, cov uint32) [4]byte {
	a := uint32(c.A) * cov / 255
	return [4]byte{
		uint8((uint32(c.R)*a + 127) / 255),
		uint8((uint32(c.G)*a + 127) / 255),
		uint8((uint32(c.B)*a + 127) / 255),
		uint8(a),
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// FillShadow draws a soft shadow of the rounded rectangle r whose edges fade
// out over blur points, centred on the edges of r.
func (c *Canvas) FillShadow(r geom.Rect, radius, blur float32, col Color) {
	c.FillShadowAround(r, radius, blur, col, geom.Rect{})
}

// FillShadowAround is [Canvas.FillShadow] that leaves hole untouched, so a
// shadow under an opaque panel does not paint pixels the panel covers.
func (c *Canvas) FillShadowAround(r geom.Rect, radius, blur float32, col Color, hole geom.Rect) {
	if col.A == 0 || r.Empty() || math.IsInf(float64(blur), 1) {
		return
	}
	if !(blur > 0) {
		if hole.Empty() {
			c.FillRoundRect(r, radius, col)
			return
		}
		// Above, below and to either side of the hole.
		for _, side := range [...]geom.Rect{
			{X: r.X, Y: r.Y, W: r.W, H: hole.Y - r.Y},
			{X: r.X, Y: hole.MaxY(), W: r.W, H: r.MaxY() - hole.MaxY()},
			{X: r.X, Y: hole.Y, W: hole.X - r.X, H: hole.H},
			{X: hole.MaxX(), Y: hole.Y, W: r.MaxX() - hole.MaxX(), H: hole.H},
		} {
			if !side.Empty() {
				c.PushClip(side)
				c.FillRoundRect(r, radius, col)
				c.PopClip()
			}
		}
		return
	}
	h := c.within(hole)
	hx0, hy0, hx1, hy1 := h.x0, h.y0, h.x1, h.y1
	p := c.toPx(r)
	if !(radius > 0) {
		radius = 0
	}
	radius = min(radius*c.Scale, p.W/2, p.H/2)
	blur *= c.Scale
	s := blur / 2
	p, ok := c.clampRect(p, 2*radius+blur+2)
	if !ok {
		return
	}
	x0 := pxClamp(math.Floor(float64(p.X-s)), c.clip.x0, c.clip.x1)
	y0 := pxClamp(math.Floor(float64(p.Y-s)), c.clip.y0, c.clip.y1)
	x1 := pxClamp(math.Ceil(float64(p.MaxX()+s)), c.clip.x0, c.clip.x1)
	y1 := pxClamp(math.Ceil(float64(p.MaxY()+s)), c.clip.y0, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	cx, cy := p.X+p.W/2, p.Y+p.H/2
	hw, hh := p.W/2, p.H/2
	// As in roundRect, coverage away from the corners depends on x or y alone.
	corner := max(radius, s) + 1
	fx0, fx1 := alike(cx, hw-corner, x0, x1)
	fy0, fy1 := alike(cy, hh-corner, y0, y1)
	if cap(c.cov) < x1-x0 {
		c.cov = make([]byte, x1-x0)
	}
	cov := c.cov[:x1-x0] // of the pixels of a row, from x0
	for py := y0; py < y1; {
		fy := float32(py) + 0.5
		dy := abs(fy - cy)
		end := py + 1 // rows from py to end are alike
		if py >= fy0 && py < fy1 {
			end = fy1
		}
		skip0, skip1 := 0, 0
		if hx1 > hx0 && hy1 > hy0 {
			switch {
			case py < hy0:
				end = min(end, hy0)
			case py < hy1:
				end = min(end, hy1)
				skip0, skip1 = hx0, hx1
			}
		}
		// around calls fn with what is left of the pixels a to b without the
		// hole.
		around := func(a, b int, fn func(a, b int)) {
			if skip1 > skip0 {
				if e := min(b, skip0); a < e {
					fn(a, e)
				}
				a = max(a, skip1)
			}
			if a < b {
				fn(a, b)
			}
		}
		out := halfAt(dy, hw+s, hh+s, radius+s)
		if out < 0 {
			py = end
			continue
		}
		in := halfAt(dy, hw-s, hh-s, max(radius-s, 0))
		if in >= 0 {
			l0, l1, _, _ := band(cx, -1, in, x0, x1)
			around(l0, l1, func(a, b int) {
				for y := py; y < end; y++ {
					fillSpan(c.Pix[y*c.Stride+a*4:y*c.Stride+b*4], col)
				}
			})
		}
		at := func(px int) uint8 {
			d := sdRoundRect(float32(px)+0.5-cx, fy-cy, hw, hh, radius)
			f := clamp01(0.5 - d/blur)
			return uint8(f*f*(3-2*f)*255 + 0.5)
		}
		fade := func(a, b int) {
			if a >= b {
				return
			}
			for px := a; px < b; px++ {
				v := at(px)
				cov[px-x0] = v
				if px >= fx0 && px < fx1 {
					for px++; px < min(fx1, b); px++ {
						cov[px-x0] = v
					}
					px--
				}
			}
			around(a, b, func(a, b int) { c.BlendMask(cov[a-x0:], b-a, end-py, 0, a, py, col) })
		}
		l0, l1, r0, r1 := band(cx, in, max(out, in), x0, x1)
		fade(l0, l1)
		fade(r0, r1)
		py = end
	}
}
