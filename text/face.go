package text

import (
	"image"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
)

const subpixels = 4

const maxCachedGlyphs = 2048

type Face struct {
	font  *Font
	size  float32
	bold  float32
	buf   sfnt.Buffer
	cache map[glyphKey]*glyphMask
}

type Metrics struct {
	Ascent, Descent, LineHeight float32
}

type glyphKey struct {
	index sfnt.GlyphIndex
	ppem  fixed.Int26_6
	sub   uint8
}

type glyphMask struct {
	pix    []byte
	w, h   int
	dx, dy int
}

const boldStrength = 1.0 / 32

func newFace(f *Font, size float32, bold bool) *Face {
	fc := &Face{font: f, size: size, cache: map[glyphKey]*glyphMask{}}
	if bold {
		fc.bold = boldStrength
	}
	return fc
}

func (fc *Face) Size() float32 { return fc.size }

func (fc *Face) Metrics() Metrics {
	m, err := fc.font.sf.Metrics(&fc.buf, toFixed(fc.size), font.HintingNone)
	if err != nil {
		return Metrics{Ascent: fc.size * 0.8, Descent: fc.size * 0.2, LineHeight: fc.size * 1.2}
	}
	return Metrics{Ascent: fromFixed(m.Ascent), Descent: fromFixed(m.Descent), LineHeight: fromFixed(m.Height)}
}

func (fc *Face) Measure(s string) float32 {
	return fc.walk(s, toFixed(fc.size), nil)
}

func (fc *Face) Draw(c *gfx.Canvas, s string, origin geom.Point, col gfx.Color) {
	ppem := toFixed(fc.size * c.Scale)
	x0, y := origin.X*c.Scale, int(math.Round(float64(origin.Y*c.Scale)))
	fc.walk(s, ppem, func(idx sfnt.GlyphIndex, x float32) {
		gx := x0 + x
		ix := float32(math.Floor(float64(gx)))
		g := fc.glyph(idx, ppem, uint8((gx-ix)*subpixels))
		if g != nil {
			c.BlendMask(g.pix, g.w, g.h, g.w, int(ix)+g.dx, y+g.dy, col)
		}
	})
}

func (fc *Face) walk(s string, ppem fixed.Int26_6, fn func(idx sfnt.GlyphIndex, x float32)) float32 {
	sf := fc.font.sf
	extra := fixed.Int26_6(float32(ppem) * fc.bold)
	var pen fixed.Int26_6
	prev := sfnt.GlyphIndex(0)
	for _, r := range s {
		idx, err := sf.GlyphIndex(&fc.buf, r)
		if err != nil || idx == 0 {
			idx, _ = sf.GlyphIndex(&fc.buf, '?')
		}
		if prev != 0 {
			if k, err := sf.Kern(&fc.buf, prev, idx, ppem, font.HintingNone); err == nil {
				pen += k
			}
		}
		if fn != nil {
			fn(idx, fromFixed(pen))
		}
		if adv, err := sf.GlyphAdvance(&fc.buf, idx, ppem, font.HintingNone); err == nil {
			pen += adv + extra
		}
		prev = idx
	}
	return fromFixed(pen)
}

func (fc *Face) glyph(idx sfnt.GlyphIndex, ppem fixed.Int26_6, sub uint8) *glyphMask {
	key := glyphKey{idx, ppem, sub}
	if g, ok := fc.cache[key]; ok {
		return g
	}
	if len(fc.cache) >= maxCachedGlyphs {
		clear(fc.cache)
	}
	g := fc.rasterize(idx, ppem, float32(sub)/subpixels)
	fc.cache[key] = g
	return g
}

func (fc *Face) rasterize(idx sfnt.GlyphIndex, ppem fixed.Int26_6, offX float32) *glyphMask {
	segs, err := fc.font.sf.LoadGlyph(&fc.buf, idx, ppem, nil)
	if err != nil || len(segs) == 0 {
		return nil
	}
	b := segs.Bounds()
	minX := int(math.Floor(float64(fromFixed(b.Min.X) + offX)))
	minY := b.Min.Y.Floor()
	maxX := int(math.Ceil(float64(fromFixed(b.Max.X)+offX))) + 1
	maxY := b.Max.Y.Ceil() + 1
	w, h := maxX-minX, maxY-minY
	if w <= 0 || h <= 0 {
		return nil
	}
	ox, oy := offX-float32(minX), -float32(minY)
	pt := func(p fixed.Point26_6) (float32, float32) {
		return fromFixed(p.X) + ox, fromFixed(p.Y) + oy
	}
	z := vector.NewRasterizer(w, h)
	for _, s := range segs {
		a0x, a0y := pt(s.Args[0])
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			z.MoveTo(a0x, a0y)
		case sfnt.SegmentOpLineTo:
			z.LineTo(a0x, a0y)
		case sfnt.SegmentOpQuadTo:
			a1x, a1y := pt(s.Args[1])
			z.QuadTo(a0x, a0y, a1x, a1y)
		case sfnt.SegmentOpCubeTo:
			a1x, a1y := pt(s.Args[1])
			a2x, a2y := pt(s.Args[2])
			z.CubeTo(a0x, a0y, a1x, a1y, a2x, a2y)
		}
	}
	z.ClosePath()
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	z.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	for i, v := range dst.Pix {
		dst.Pix[i] = coverageCurve[v]
	}
	if fc.bold > 0 {
		pix, nw := embolden(dst.Pix, w, h, fromFixed(ppem)*fc.bold)
		return &glyphMask{pix: pix, w: nw, h: h, dx: minX, dy: minY}
	}
	return &glyphMask{pix: dst.Pix, w: w, h: h, dx: minX, dy: minY}
}

func embolden(src []byte, w, h int, d float32) ([]byte, int) {
	n := int(d)
	frac := d - float32(n)
	nw := w + n + 1
	dst := make([]byte, nw*h)
	for y := range h {
		row, out := src[y*w:(y+1)*w], dst[y*nw:(y+1)*nw]
		for x := range nw {
			var v float32
			for k := 0; k <= n; k++ {
				if i := x - k; i >= 0 && i < w {
					v = max(v, float32(row[i]))
				}
			}
			if i := x - n - 1; i >= 0 && i < w {
				v = max(v, float32(row[i])*frac)
			}
			out[x] = byte(v)
		}
	}
	return dst, nw
}

var coverageCurve = func() (t [256]byte) {
	for i := range t {
		t[i] = byte(math.Round(255 * math.Pow(float64(i)/255, 0.8)))
	}
	return t
}()

func toFixed(v float32) fixed.Int26_6 { return fixed.Int26_6(math.Round(float64(v) * 64)) }

func fromFixed(v fixed.Int26_6) float32 { return float32(v) / 64 }
