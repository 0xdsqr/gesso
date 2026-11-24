package gfx

import (
	"image"
	"math"

	"github.com/0xdsqr/vellum/geom"
)

type Canvas struct {
	Pix    []byte
	Width  int
	Height int
	Stride int
	Scale  float32

	clip  pxRect
	clips []pxRect
}

type pxRect struct{ x0, y0, x1, y1 int }

func NewCanvas(w, h int, scale float32) *Canvas {
	c := &Canvas{}
	c.Resize(w, h, scale)
	return c
}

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

func (c *Canvas) Size() geom.Size {
	return geom.Size{W: float32(c.Width) / c.Scale, H: float32(c.Height) / c.Scale}
}

func (c *Canvas) Image() *image.RGBA {
	return &image.RGBA{Pix: c.Pix, Stride: c.Stride, Rect: image.Rect(0, 0, c.Width, c.Height)}
}

func (c *Canvas) PushClip(r geom.Rect) {
	c.clips = append(c.clips, c.clip)
	p := c.toPx(r)
	c.clip = pxRect{
		max(c.clip.x0, int(math.Floor(float64(p.X)))),
		max(c.clip.y0, int(math.Floor(float64(p.Y)))),
		min(c.clip.x1, int(math.Ceil(float64(p.MaxX())))),
		min(c.clip.y1, int(math.Ceil(float64(p.MaxY())))),
	}
}

func (c *Canvas) ClipRect() geom.Rect {
	return geom.Rect{
		X: float32(c.clip.x0) / c.Scale, Y: float32(c.clip.y0) / c.Scale,
		W: float32(c.clip.x1-c.clip.x0) / c.Scale, H: float32(c.clip.y1-c.clip.y0) / c.Scale,
	}
}

func (c *Canvas) PopClip() {
	n := len(c.clips) - 1
	c.clip, c.clips = c.clips[n], c.clips[:n]
}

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

func (c *Canvas) FillRect(r geom.Rect, col Color) {
	c.FillRoundRect(r, 0, col)
}

func (c *Canvas) FillRoundRect(r geom.Rect, radius float32, col Color) {
	if col.A == 0 || r.Empty() {
		return
	}
	c.roundRect(c.toPx(r), radius*c.Scale, -1, col)
}

func (c *Canvas) StrokeRoundRect(r geom.Rect, radius, width float32, col Color) {
	if col.A == 0 || r.Empty() || width <= 0 {
		return
	}
	c.roundRect(c.toPx(r), radius*c.Scale, width*c.Scale, col)
}

func (c *Canvas) BlendMask(mask []byte, mw, mh, mstride, x, y int, col Color) {
	x0, y0 := max(x, c.clip.x0), max(y, c.clip.y0)
	x1, y1 := min(x+mw, c.clip.x1), min(y+mh, c.clip.y1)
	for py := y0; py < y1; py++ {
		mrow := mask[(py-y)*mstride:]
		drow := c.Pix[py*c.Stride:]
		for px := x0; px < x1; px++ {
			if m := mrow[px-x]; m != 0 {
				blend(drow[px*4:px*4+4], col, uint32(m))
			}
		}
	}
}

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

func (c *Canvas) roundRect(r geom.Rect, radius, stroke float32, col Color) {
	radius = min(max(radius, 0), r.W/2, r.H/2)
	x0 := max(int(math.Floor(float64(r.X))), c.clip.x0)
	y0 := max(int(math.Floor(float64(r.Y))), c.clip.y0)
	x1 := min(int(math.Ceil(float64(r.MaxX()))), c.clip.x1)
	y1 := min(int(math.Ceil(float64(r.MaxY()))), c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	hw, hh := r.W/2, r.H/2
	inner := radius
	if stroke > 0 {
		inner = max(radius-stroke, 0)
	}
	cover := func(px, py float32) float32 {
		d := sdRoundRect(px-cx, py-cy, hw, hh, radius)
		a := clamp01(0.5 - d)
		if stroke > 0 {
			di := sdRoundRect(px-cx, py-cy, hw-stroke, hh-stroke, inner)
			a -= clamp01(0.5 - di)
		}
		return a
	}

	edge := int(math.Ceil(float64(max(radius, stroke)))) + 1
	ix0, ix1 := int(r.X)+edge, int(r.MaxX())-edge
	for py := y0; py < y1; py++ {
		fy := float32(py) + 0.5
		row := c.Pix[py*c.Stride:]
		inCorner := fy < r.Y+radius+1 || fy > r.MaxY()-radius-1
		if inCorner || ix0 >= ix1 || stroke > 0 && (fy < r.Y+stroke+1 || fy > r.MaxY()-stroke-1) {

			for px := x0; px < x1; px++ {
				blendCov(row[px*4:px*4+4], col, cover(float32(px)+0.5, fy))
			}
			continue
		}
		for px := x0; px < min(ix0, x1); px++ {
			blendCov(row[px*4:px*4+4], col, cover(float32(px)+0.5, fy))
		}
		for px := max(ix1, x0); px < x1; px++ {
			blendCov(row[px*4:px*4+4], col, cover(float32(px)+0.5, fy))
		}
		if stroke > 0 {
			continue
		}

		a := cover(cx, fy)
		s0, s1 := max(ix0, x0), min(ix1, x1)
		if s0 < s1 {
			fillSpan(row[s0*4:s1*4], col, a)
		}
	}
}

func sdRoundRect(x, y, hw, hh, r float32) float32 {
	qx := abs(x) - hw + r
	qy := abs(y) - hh + r
	ox, oy := max(qx, 0), max(qy, 0)
	outside := float32(math.Sqrt(float64(ox*ox + oy*oy)))
	return outside + min(max(qx, qy), 0) - r
}

func fillSpan(span []byte, col Color, a float32) {
	if a <= 0 {
		return
	}
	cov := uint32(a*255 + 0.5)
	if cov == 255 && col.A == 255 {
		p := premul(col, 255)
		span[0], span[1], span[2], span[3] = p[0], p[1], p[2], p[3]
		for off := 4; off < len(span); off *= 2 {
			copy(span[off:], span[:off])
		}
		return
	}
	for i := 0; i < len(span); i += 4 {
		blend(span[i:i+4], col, cov)
	}
}

func blendCov(dst []byte, col Color, a float32) {
	if a > 0 {
		blend(dst, col, uint32(a*255+0.5))
	}
}

func blend(dst []byte, col Color, cov uint32) {
	a := uint32(col.A) * cov / 255
	if a == 255 {
		dst[0], dst[1], dst[2], dst[3] = col.R, col.G, col.B, 255
		return
	}
	ia := 255 - a
	dst[0] = uint8((uint32(col.R)*a + uint32(dst[0])*ia + 127) / 255)
	dst[1] = uint8((uint32(col.G)*a + uint32(dst[1])*ia + 127) / 255)
	dst[2] = uint8((uint32(col.B)*a + uint32(dst[2])*ia + 127) / 255)
	dst[3] = uint8(a + (uint32(dst[3])*ia+127)/255)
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
