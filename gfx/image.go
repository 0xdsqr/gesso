package gfx

import (
	"encoding/binary"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"

	"github.com/0xdsqr/gesso/geom"
)

const maxScaled = 4

// Image is a decoded picture ready to draw. It keeps a few scaled copies for
// the sizes it was last drawn at, so redrawing at the same size is a copy.
// An Image is not safe for concurrent use.
type Image struct {
	pix    []byte
	w, h   int
	opaque bool
	scaled []scaledImage
}

type scaledImage struct {
	w, h   int
	radius float32
	cover  bool
	pix    []byte
	opaque bool
}

// NewImage converts src for drawing.
func NewImage(src image.Image) *Image {
	b := src.Bounds()
	rgba, ok := src.(*image.RGBA)
	if !ok || rgba.Stride != b.Dx()*4 || b.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	}
	return &Image{pix: rgba.Pix, w: b.Dx(), h: b.Dy(), opaque: opaque(rgba.Pix)}
}

// DecodeImage decodes a PNG or JPEG from r.
func DecodeImage(r io.Reader) (*Image, error) {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	return NewImage(src), nil
}

// LoadImage decodes the PNG or JPEG file at path.
func LoadImage(path string) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return DecodeImage(f)
}

// Size returns the image's size in pixels.
func (img *Image) Size() (w, h int) { return img.w, img.h }

func (img *Image) at(w, h int, radius float32, cover bool) *scaledImage {
	for i := range img.scaled {
		s := &img.scaled[i]
		if s.w == w && s.h == h && s.radius == radius && s.cover == cover {
			if i > 0 {
				img.scaled[0], img.scaled[i] = img.scaled[i], img.scaled[0]
			}
			return &img.scaled[0]
		}
	}
	pix, sw, sh := img.pix, img.w, img.h
	if cover {
		pix, sw, sh = crop(img.pix, img.w, img.h, float64(w)/float64(h))
	}
	if w != sw || h != sh {
		pix = resample(pix, sw, sh, w, h)
	}
	op := img.opaque
	if radius > 0 {
		if &pix[0] == &img.pix[0] {
			pix = append([]byte(nil), pix...)
		}
		roundCorners(pix, w, h, radius)
		op = false
	}
	s := scaledImage{w: w, h: h, radius: radius, cover: cover, pix: pix, opaque: op}
	if len(img.scaled) < maxScaled {
		img.scaled = append(img.scaled, scaledImage{})
	}
	copy(img.scaled[1:], img.scaled[:len(img.scaled)-1])
	img.scaled[0] = s
	return &img.scaled[0]
}

// DrawImage scales img to fill r exactly, with corners rounded to radius.
// A nil img draws nothing.
func (c *Canvas) DrawImage(img *Image, r geom.Rect, radius float32) {
	c.drawImage(img, r, radius, false)
}

// DrawImageCover scales img to cover r while keeping its aspect ratio,
// cropping the overflow evenly from both sides.
func (c *Canvas) DrawImageCover(img *Image, r geom.Rect, radius float32) {
	c.drawImage(img, r, radius, true)
}

func (c *Canvas) drawImage(img *Image, r geom.Rect, radius float32, cover bool) {
	if img == nil || img.w == 0 || img.h == 0 || r.Empty() {
		return
	}
	x := int(math.Round(float64(r.X * c.Scale)))
	y := int(math.Round(float64(r.Y * c.Scale)))
	w := int(math.Round(float64(r.MaxX()*c.Scale))) - x
	h := int(math.Round(float64(r.MaxY()*c.Scale))) - y
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0 := max(x, c.clip.x0), max(y, c.clip.y0)
	x1, y1 := min(x+w, c.clip.x1), min(y+h, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	s := img.at(w, h, min(radius*c.Scale, float32(min(w, h))/2), cover)
	for py := y0; py < y1; py++ {
		so := ((py-y)*w + x0 - x) * 4
		src := s.pix[so : so+(x1-x0)*4]
		dst := c.Pix[py*c.Stride+x0*4 : py*c.Stride+x1*4]
		if s.opaque {
			copy(dst, src)
			continue
		}
		blendOver(dst, src)
	}
}

func blendOver(dst, src []byte) {
	for i := 0; i+4 <= len(src); i += 4 {
		sp := src[i : i+4 : i+4]
		a := uint32(sp[3])
		switch a {
		case 0:
			continue
		case 255:
			copy(dst[i:i+4], sp)
			continue
		}
		dp := dst[i : i+4 : i+4]
		d := binary.LittleEndian.Uint32(dp)
		ia := 255 - a
		rb := (d&0x00ff00ff)*ia + 0x00800080
		rb = (rb + (rb>>8)&0x00ff00ff) >> 8 & 0x00ff00ff
		ag := (d>>8&0x00ff00ff)*ia + 0x00800080
		ag = (ag + (ag>>8)&0x00ff00ff) &^ 0x00ff00ff
		binary.LittleEndian.PutUint32(dp, binary.LittleEndian.Uint32(sp)+(rb|ag))
	}
}

func crop(pix []byte, w, h int, aspect float64) ([]byte, int, int) {
	cw, ch := w, h
	if float64(w)/float64(h) > aspect {
		cw = max(int(math.Round(float64(h)*aspect)), 1)
	} else {
		ch = max(int(math.Round(float64(w)/aspect)), 1)
	}
	if cw == w && ch == h {
		return pix, w, h
	}
	x0, y0 := (w-cw)/2, (h-ch)/2
	out := make([]byte, cw*ch*4)
	for y := range ch {
		copy(out[y*cw*4:(y+1)*cw*4], pix[((y0+y)*w+x0)*4:])
	}
	return out, cw, ch
}

func opaque(pix []byte) bool {
	for i := 3; i < len(pix); i += 4 {
		if pix[i] != 255 {
			return false
		}
	}
	return true
}

const wbits = 14

type taps struct {
	start, n, off int
}

func weights(sn, dn int) ([]taps, []int32) {
	scale := float64(sn) / float64(dn)
	support := max(scale, 1)
	out := make([]taps, dn)
	var ws []int32
	var f []float64
	for i := range out {
		center := (float64(i) + 0.5) * scale
		lo := max(int(math.Floor(center-support)), 0)
		hi := min(int(math.Ceil(center+support)), sn)
		f = f[:0]
		var sum float64
		for j := lo; j < hi; j++ {
			v := max(1-math.Abs(float64(j)+0.5-center)/support, 0)
			f = append(f, v)
			sum += v
		}
		if sum == 0 {
			lo = min(int(center), sn-1)
			f = append(f[:0], 1)
			sum = 1
		}
		off := len(ws)
		var total, big int32
		bi := 0
		for k, v := range f {
			w := int32(math.Round(v / sum * (1 << wbits)))
			ws = append(ws, w)
			total += w
			if w > big {
				big, bi = w, k
			}
		}
		ws[off+bi] += 1<<wbits - total
		out[i] = taps{start: lo, n: len(f), off: off}
	}
	return out, ws
}

func halve(src []byte, w, h int) ([]byte, int, int) {
	nw, nh := w/2, h/2
	out := make([]byte, nw*nh*4)
	for y := range nh {
		r0 := src[(2*y)*w*4 : (2*y+1)*w*4]
		r1 := src[(2*y+1)*w*4 : (2*y+2)*w*4]
		o := out[y*nw*4 : (y+1)*nw*4]
		for x := range nw {
			a, b := r0[x*8:x*8+8:x*8+8], r1[x*8:x*8+8:x*8+8]
			q := o[x*4 : x*4+4 : x*4+4]
			for k := range 4 {
				q[k] = uint8((uint32(a[k]) + uint32(a[k+4]) + uint32(b[k]) + uint32(b[k+4]) + 2) >> 2)
			}
		}
	}
	return out, nw, nh
}

func resample(src []byte, sw, sh, dw, dh int) []byte {
	for sw >= 2*dw && sh >= 2*dh {
		src, sw, sh = halve(src, sw, sh)
	}
	if sw == dw && sh == dh {
		return src
	}
	wx, kx := weights(sw, dw)
	wy, ky := weights(sh, dh)
	ring := 0
	for _, t := range wy {
		ring = max(ring, t.n)
	}
	buf := make([]uint16, ring*dw*4)
	have := make([]int, ring)
	for i := range have {
		have[i] = -1
	}
	rows := make([][]uint16, ring)
	horizontal := func(sy int) []uint16 {
		slot := sy % ring
		out := buf[slot*dw*4 : (slot+1)*dw*4]
		if have[slot] == sy {
			return out
		}
		have[slot] = sy
		row := src[sy*sw*4 : (sy+1)*sw*4]
		const sh = wbits - 6
		const half = 1 << (sh - 1)
		for x, t := range wx {
			var r, g, b, a int32
			px := row[t.start*4 : (t.start+t.n)*4]
			for k, w := range kx[t.off : t.off+t.n] {
				p := px[k*4 : k*4+4 : k*4+4]
				r += int32(p[0]) * w
				g += int32(p[1]) * w
				b += int32(p[2]) * w
				a += int32(p[3]) * w
			}
			o := out[x*4 : x*4+4 : x*4+4]
			o[0], o[1], o[2], o[3] = uint16((r+half)>>sh), uint16((g+half)>>sh), uint16((b+half)>>sh), uint16((a+half)>>sh)
		}
		return out
	}
	dst := make([]byte, dw*dh*4)
	const shv = wbits + 6
	const halfv = 1 << (shv - 1)
	for y, t := range wy {
		rs := rows[:t.n]
		for k := range rs {
			rs[k] = horizontal(t.start + k)
		}
		ws := ky[t.off : t.off+t.n]
		out := dst[y*dw*4 : (y+1)*dw*4]
		for x := range dw {
			var r, g, b, a int32
			for k, w := range ws {
				p := rs[k][x*4 : x*4+4 : x*4+4]
				r += int32(p[0]) * w
				g += int32(p[1]) * w
				b += int32(p[2]) * w
				a += int32(p[3]) * w
			}
			q := out[x*4 : x*4+4 : x*4+4]
			av := clamp255((a + halfv) >> shv)
			q[0] = min(clamp255((r+halfv)>>shv), av)
			q[1] = min(clamp255((g+halfv)>>shv), av)
			q[2] = min(clamp255((b+halfv)>>shv), av)
			q[3] = av
		}
	}
	return dst
}

func clamp255(v int32) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v)
}

func roundCorners(pix []byte, w, h int, radius float32) {
	hw, hh := float32(w)/2, float32(h)/2
	ri := int(math.Ceil(float64(radius)))
	for y := range h {
		if y >= ri && y < h-ri {
			continue
		}
		for x := range w {
			if x >= ri && x < w-ri {
				continue
			}
			d := sdRoundRect(float32(x)+0.5-hw, float32(y)+0.5-hh, hw, hh, radius)
			cov := clamp01(0.5 - d)
			if cov >= 1 {
				continue
			}
			p := pix[(y*w+x)*4 : (y*w+x)*4+4 : (y*w+x)*4+4]
			for k := range p {
				p[k] = uint8(float32(p[k])*cov + 0.5)
			}
		}
	}
}
