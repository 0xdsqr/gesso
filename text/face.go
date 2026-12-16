package text

import (
	"image"
	"math"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

const subpixels = 4

const maxCachedGlyphs = 2048

const maxCachedWidths = 4096

// Face is a font at one size and weight. Get one from [Font.Face] or
// [Font.Bold]; faces are cached, so asking again for the same size returns
// the same Face.
type Face struct {
	font    *Font
	size    float32
	bold    float32
	buf     sfnt.Buffer
	cache   map[glyphKey]*glyphMask
	metrics Metrics
	ascii   [128]sfnt.GlyphIndex
	runes   map[rune]glyphRef
	subs    []*Face
	advs    []advances
	widths  map[string]float32
	wraps   map[wrapKey][]string
	truncs  map[truncKey]string
}

type glyphRef struct {
	face *Face
	idx  sfnt.GlyphIndex
}

type advances struct {
	ppem fixed.Int26_6
	adv  []int32
}

const unknownAdvance = math.MinInt32

// Metrics are a face's vertical measurements in points. Ascent is the
// distance from the baseline up to the top of tall glyphs, Descent the
// distance down to the bottom of descenders, and LineHeight the recommended
// distance between baselines.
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
	fc := &Face{font: f, size: size, cache: map[glyphKey]*glyphMask{}, runes: map[rune]glyphRef{}, widths: map[string]float32{}, wraps: map[wrapKey][]string{}, truncs: map[truncKey]string{}}
	if bold {
		fc.bold = boldStrength
	}
	fc.metrics = fc.loadMetrics()
	return fc
}

// Size returns the face's size in points.
func (fc *Face) Size() float32 { return fc.size }

// Metrics returns the face's vertical measurements.
func (fc *Face) Metrics() Metrics { return fc.metrics }

func (fc *Face) loadMetrics() Metrics {
	m, err := fc.font.sf.Metrics(&fc.buf, toFixed(fc.size), font.HintingNone)
	if err != nil {
		return Metrics{Ascent: fc.size * 0.8, Descent: fc.size * 0.2, LineHeight: fc.size * 1.2}
	}
	return Metrics{Ascent: fromFixed(m.Ascent), Descent: fromFixed(m.Descent), LineHeight: fromFixed(m.Height)}
}

// Measure returns the advance width of s in points, including kerning. A tab
// advances to the next tab stop, every four spaces from the start of s, and
// other control characters, such as a carriage return, take no space. Draw
// and Carets lay text out the same way.
func (fc *Face) Measure(s string) float32 {
	if w, ok := fc.widths[s]; ok {
		return w
	}
	if len(fc.widths) >= maxCachedWidths {
		clear(fc.widths)
	}
	w := fc.walk(s, toFixed(fc.size), nil)
	fc.widths[s] = w
	return w
}

// Carets appends to dst[:0] the x offset, in points, of the caret before each
// rune of s, followed by the offset after the last rune, so the result has one
// more entry than s has runes. Runes joined into one emoji share an offset.
func (fc *Face) Carets(s string, dst []float32) []float32 {
	dst = dst[:0]
	end := fc.walk(s, toFixed(fc.size), func(_ int, _ *Face, _ sfnt.GlyphIndex, x float32) bool {
		dst = append(dst, x)
		return true
	})
	return append(dst, end)
}

// Draw draws s on one line with its baseline starting at origin. Emoji keep
// their own colours; everything else is drawn in col.
func (fc *Face) Draw(c *gfx.Canvas, s string, origin geom.Point, col gfx.Color) {
	ppem := toFixed(fc.size * c.Scale)
	x0, y := origin.X*c.Scale, int(math.Round(float64(origin.Y*c.Scale)))
	fc.walk(s, ppem, func(_ int, f *Face, idx sfnt.GlyphIndex, x float32) bool {
		if idx == 0 {
			return true
		}
		if f.font.color != nil {
			f.drawColor(c, idx, ppem, x0+x, float32(y))
			return true
		}
		gx := x0 + x
		ix := float32(math.Floor(float64(gx)))
		g := f.glyph(idx, ppem, uint8((gx-ix)*subpixels))
		if g != nil {
			c.BlendMask(g.pix, g.w, g.h, g.w, int(ix)+g.dx, y+g.dy, col)
		}
		return true
	})
}

func (fc *Face) drawColor(c *gfx.Canvas, idx sfnt.GlyphIndex, ppem fixed.Int26_6, x, baseline float32) {
	px := fromFixed(ppem)
	g := fc.font.color.glyph(idx, px)
	if g == nil {
		return
	}
	s := px / g.strike
	r := geom.Rect{
		X: (x + g.ox*s) / c.Scale,
		Y: (baseline - (g.oy+float32(g.h))*s) / c.Scale,
		W: float32(g.w) * s / c.Scale,
		H: float32(g.h) * s / c.Scale,
	}
	c.DrawImage(g.img, r, 0)
}

func (fc *Face) walk(s string, ppem fixed.Int26_6, fn func(i int, f *Face, idx sfnt.GlyphIndex, x float32) bool) float32 {
	advs := fc.advances(ppem)
	extra := fixed.Int26_6(float32(ppem) * fc.bold)
	sf := fc.font.sf
	var pen fixed.Int26_6
	prev, prevFace := sfnt.GlyphIndex(0), fc
	for i := 0; i < len(s); {
		start := i
		r, size := rune(s[i]), 1
		var f *Face
		var idx sfnt.GlyphIndex
		if r < 128 && fc.ascii[r] != 0 && (i+1 >= len(s) || s[i+1] < 0xE2) {
			f, idx = fc, fc.ascii[r]
		} else {
			if r == '\t' {
				if fn != nil && !fn(i, fc, 0, fromFixed(pen)) {
					break
				}
				pen = fc.tabStop(pen, ppem, extra)
				prev = 0
				i++
				continue
			}
			if r >= utf8.RuneSelf {
				r, size = utf8.DecodeRuneInString(s[i:])
			}
			if !clusterStart(s[i:], r, size) {
			} else if ef, eidx, n := fc.cluster(s[i:]); n > 0 {
				if fn != nil && !fn(i, ef, eidx, fromFixed(pen)) {
					break
				}
				x := fromFixed(pen)
				for j := i + size; j < i+n; {
					_, k := utf8.DecodeRuneInString(s[j:])
					if fn != nil && !fn(j, fc, 0, x) {
						return fromFixed(pen)
					}
					j += k
				}
				pen += ef.advance(ef.advances(ppem), eidx, ppem) + extra
				prev, prevFace = 0, ef
				i += n
				continue
			}
			f, idx = fc.lookup(r)
		}
		i += size
		if prev != 0 && f == prevFace {
			if f == fc {
				if k, err := sf.Kern(&fc.buf, prev, idx, ppem, font.HintingNone); err == nil {
					pen += k
				}
			} else if k, err := f.font.sf.Kern(&f.buf, prev, idx, ppem, font.HintingNone); err == nil {
				pen += k
			}
		}
		if fn != nil && !fn(start, f, idx, fromFixed(pen)) {
			break
		}
		if idx == 0 {
			continue
		}
		if f == fc {
			pen += fc.advance(advs, idx, ppem) + extra
		} else {
			pen += f.advance(f.advances(ppem), idx, ppem) + extra
		}
		prev, prevFace = idx, f
	}
	return fromFixed(pen)
}

// tabStop returns the first tab stop after pen. Tab stops are every four
// spaces from the start of the string.
func (fc *Face) tabStop(pen, ppem, extra fixed.Int26_6) fixed.Int26_6 {
	tab := 4 * extra
	if f, idx := fc.lookup(' '); idx != 0 {
		tab += 4 * f.advance(f.advances(ppem), idx, ppem)
	}
	if tab <= 0 {
		tab = 2 * ppem
	}
	if tab <= 0 {
		return pen
	}
	return (pen/tab + 1) * tab
}

func (fc *Face) lookup(r rune) (*Face, sfnt.GlyphIndex) {
	if r >= 0 && r < 128 {
		if idx := fc.ascii[r]; idx != 0 {
			return fc, idx
		}
	}
	if g, ok := fc.runes[r]; ok {
		return g.face, g.idx
	}
	g := fc.resolve(r)
	if r >= 0 && r < 128 && g.face == fc && g.idx != 0 {
		fc.ascii[r] = g.idx
	} else {
		fc.runes[r] = g
	}
	return g.face, g.idx
}

func (fc *Face) resolve(r rune) glyphRef {
	if ignorable(r) {
		return glyphRef{fc, 0}
	}
	if idx, err := fc.font.sf.GlyphIndex(&fc.buf, r); err == nil && idx != 0 {
		return glyphRef{fc, idx}
	}
	if !fc.font.fallback && r >= ' ' {
		for i := range len(fallbackPaths) {
			f := fallbackFont(i)
			if f == nil {
				continue
			}
			if idx, err := f.sf.GlyphIndex(&fc.buf, r); err == nil && idx != 0 {
				return glyphRef{fc.sub(i, f), idx}
			}
		}
	}
	idx, _ := fc.font.sf.GlyphIndex(&fc.buf, '?')
	return glyphRef{fc, idx}
}

func (fc *Face) sub(i int, f *Font) *Face {
	if len(fc.subs) < len(fallbackPaths) {
		fc.subs = make([]*Face, len(fallbackPaths))
	}
	if fc.subs[i] == nil {
		fc.subs[i] = f.face(faceKey{fc.size, fc.bold > 0})
	}
	return fc.subs[i]
}

func (fc *Face) advances(ppem fixed.Int26_6) []int32 {
	for _, a := range fc.advs {
		if a.ppem == ppem {
			return a.adv
		}
	}
	adv := make([]int32, fc.font.sf.NumGlyphs())
	for i := range adv {
		adv[i] = unknownAdvance
	}
	if len(fc.advs) >= 4 {
		fc.advs = fc.advs[1:]
	}
	fc.advs = append(fc.advs, advances{ppem: ppem, adv: adv})
	return adv
}

func (fc *Face) advance(advs []int32, idx sfnt.GlyphIndex, ppem fixed.Int26_6) fixed.Int26_6 {
	if int(idx) >= len(advs) {
		return 0
	}
	if a := advs[idx]; a != unknownAdvance {
		return fixed.Int26_6(a)
	}
	a, err := fc.font.sf.GlyphAdvance(&fc.buf, idx, ppem, font.HintingNone)
	if err != nil {
		a = 0
	}
	advs[idx] = int32(a)
	return a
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
