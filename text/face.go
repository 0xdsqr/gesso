package text

import (
	"math"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/internal/raster"
	"github.com/0xdsqr/gesso/internal/shape"
)

const subpixels = 4

const maxCachedGlyphs = 2048

const maxCachedWidths = 4096

// maxGlyphSize is the width and height in pixels beyond which a glyph is not
// drawn. Only a damaged font or an absurd size gets there.
const maxGlyphSize = 1 << 13

// Face is a font at one size and weight. Get one from [Font.Face] or
// [Font.Bold]; faces are cached, so asking again for the same size returns
// the same Face.
type Face struct {
	font    *Font
	size    float32
	bold    float32
	outline opentype.Outline
	raster  raster.Rasterizer
	cache   map[glyphKey]*glyphMask
	metrics Metrics
	ascii   [128]opentype.GlyphID
	runes   map[rune]glyphRef
	subs    []*Face
	advs    []advances
	kerns   []kernPair
	widths  map[string]width
	lines   map[lineKey]*line
	lineLen int // characters in lines
	runeBuf []rune
	emojis  map[string]emojiRef
	wraps   map[wrapKey][]string
	truncs  map[truncKey]string
}

type glyphRef struct {
	face   *Face
	idx    opentype.GlyphID
	script shape.Script
	plain  bool // needs no shaping by itself
}

type advances struct {
	ppem fixed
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
	index opentype.GlyphID
	ppem  fixed
	sub   uint8
}

type glyphMask struct {
	pix    []byte
	w, h   int
	dx, dy int
}

const boldStrength = 1.0 / 32

func newFace(f *Font, size float32, bold bool) *Face {
	fc := &Face{font: f, size: size, cache: map[glyphKey]*glyphMask{}, runes: map[rune]glyphRef{}, widths: map[string]width{}, lines: map[lineKey]*line{}, wraps: map[wrapKey][]string{}, truncs: map[truncKey]string{}}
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
	f, ppem := fc.font.ot, toFixed(fc.size)
	if f.Ascent+f.Descent <= 0 {
		return Metrics{Ascent: fc.size * 0.8, Descent: fc.size * 0.2, LineHeight: fc.size * 1.2}
	}
	a, d, gap := scale(f, f.Ascent, ppem), scale(f, f.Descent, ppem), scale(f, f.LineGap, ppem)
	return Metrics{Ascent: fromFixed(a), Descent: fromFixed(d), LineHeight: fromFixed(a + d + gap)}
}

// Measure returns the advance width of s in points, including kerning. A tab
// advances to the next tab stop, every four spaces from the start of s, and
// other control characters, such as a carriage return, take no space. Draw
// and Carets lay text out the same way.
func (fc *Face) Measure(s string) float32 {
	return fc.width(s).w
}

// width is how wide a string is, and whether [Face.walk] can lay it out.
type width struct {
	w     float32
	plain bool
}

func (fc *Face) width(s string) width {
	if w, ok := fc.widths[s]; ok {
		return w
	}
	if len(fc.widths) >= maxCachedWidths {
		clear(fc.widths)
	}
	w := width{plain: fc.scan(s)}
	if w.plain {
		w.w = fc.walk(s, toFixed(fc.size), nil)
	} else {
		w.w = fromFixed(fc.line(s, toFixed(fc.size)).width)
	}
	fc.widths[s] = w
	return w
}

// Carets appends to dst[:0] the x offset, in points, of the caret before each
// rune of s, followed by the offset after the last rune, so the result has one
// more entry than s has runes. Runes that make one character, such as a letter
// and its accent, share an offset. In text that runs from right to left the
// caret before a rune is on its right, so offsets go down as well as up; see
// [Face.Advances].
func (fc *Face) Carets(s string, dst []float32) []float32 {
	dst = dst[:0]
	if !fc.plain(s) {
		return fc.line(s, toFixed(fc.size)).carets(dst)
	}
	end := fc.walk(s, toFixed(fc.size), func(_ int, _ *Face, _ opentype.GlyphID, x float32) bool {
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
	if !fc.plain(s) {
		for _, g := range fc.line(s, ppem).glyphs {
			g.face.draw(c, g.id, ppem, x0+fromFixed(g.x), y-int(math.Round(float64(fromFixed(g.y)))), col)
		}
		return
	}
	fc.walk(s, ppem, func(_ int, f *Face, idx opentype.GlyphID, x float32) bool {
		if idx != 0 {
			f.draw(c, idx, ppem, x0+x, y, col)
		}
		return true
	})
}

// draw draws one glyph with its origin at x, y in pixels.
func (fc *Face) draw(c *gfx.Canvas, idx opentype.GlyphID, ppem fixed, x float32, y int, col gfx.Color) {
	if fc.font.color != nil {
		fc.drawColor(c, idx, ppem, x, float32(y))
		return
	}
	ix := float32(math.Floor(float64(x)))
	g := fc.glyph(idx, ppem, uint8((x-ix)*subpixels))
	if g != nil {
		c.BlendMask(g.pix, g.w, g.h, g.w, int(ix)+g.dx, y+g.dy, col)
	}
}

func (fc *Face) drawColor(c *gfx.Canvas, idx opentype.GlyphID, ppem fixed, x, baseline float32) {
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

// walk lays out a string that needs no shaping: each character is one glyph,
// or an emoji of several, moved only by kerning.
func (fc *Face) walk(s string, ppem fixed, fn func(i int, f *Face, idx opentype.GlyphID, x float32) bool) float32 {
	advs := fc.advances(ppem)
	extra := fixed(float32(ppem) * fc.bold)
	var pen fixed
	prev, prevFace := opentype.GlyphID(0), fc
	for i := 0; i < len(s); {
		start := i
		r, size := rune(s[i]), 1
		var f *Face
		var idx opentype.GlyphID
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
			} else if ef, ref, n := fc.cluster(s[i:]); n > 0 {
				eidx := ref.left
				if fn != nil && !fn(i, ef, eidx, fromFixed(pen)) {
					break
				}
				x := fromFixed(pen)
				for j := i + size; j < i+n; {
					_, k := utf8.DecodeRuneInString(s[j:])
					// The other half goes with the next of the characters.
					if fn != nil && !fn(j, ef, ref.right, x) {
						return fromFixed(pen)
					}
					ref.right = 0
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
			pen += f.kern(prev, idx, ppem)
		}
		if fn != nil && !fn(start, f, idx, fromFixed(pen)) {
			break
		}
		if idx == 0 {
			prev = 0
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
func (fc *Face) tabStop(pen, ppem, extra fixed) fixed {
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

func (fc *Face) lookup(r rune) (*Face, opentype.GlyphID) {
	if r >= 0 && r < 128 {
		if idx := fc.ascii[r]; idx != 0 {
			return fc, idx
		}
	}
	g := fc.ref(r)
	return g.face, g.idx
}

func (fc *Face) ref(r rune) glyphRef {
	if g, ok := fc.runes[r]; ok {
		return g
	}
	g := fc.resolve(r)
	if r >= 0 && r < 128 && g.face == fc && g.idx != 0 {
		fc.ascii[r] = g.idx
		return g
	}
	g.script, g.plain = shape.ScriptOf(r), g.face.font.plainRune(r, g.idx)
	if r >= 0x1F000 && fc.font.ot.Glyph(r) == 0 && g.face == fc {
		// An emoji without a picture. A sequence of them is one question mark,
		// not one for each.
		g.plain = false
	}
	fc.runes[r] = g
	return g
}

func (fc *Face) resolve(r rune) glyphRef {
	if ignorable(r) {
		return glyphRef{face: fc}
	}
	if idx := fc.font.ot.Glyph(r); idx != 0 {
		return glyphRef{face: fc, idx: idx}
	}
	if !fc.font.fallback && r >= ' ' {
		for i := range len(fallbackPaths) {
			f := fallbackFont(i)
			if f == nil {
				continue
			}
			if idx := f.ot.Glyph(r); idx != 0 {
				return glyphRef{face: fc.sub(i, f), idx: idx}
			}
		}
	}
	return glyphRef{face: fc, idx: fc.font.ot.Glyph('?')}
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

func (fc *Face) advances(ppem fixed) []int32 {
	for _, a := range fc.advs {
		if a.ppem == ppem {
			return a.adv
		}
	}
	adv := make([]int32, fc.font.ot.NumGlyphs)
	for i := range adv {
		adv[i] = unknownAdvance
	}
	if len(fc.advs) >= 4 {
		fc.advs = fc.advs[1:]
	}
	fc.advs = append(fc.advs, advances{ppem: ppem, adv: adv})
	return adv
}

func (fc *Face) advance(advs []int32, idx opentype.GlyphID, ppem fixed) fixed {
	if int(idx) >= len(advs) {
		return 0
	}
	if a := advs[idx]; a != unknownAdvance {
		return fixed(a)
	}
	a := scale(fc.font.ot, fc.font.ot.Advance(idx), ppem)
	advs[idx] = int32(a)
	return a
}

// kernPair is a pair of glyphs whose kerning, in font units, has been looked
// up. The pair is stored with one added, so that zero is none.
type kernPair struct {
	pair uint64
	kern int32
}

// kernSlots is how many pairs a face remembers, a power of two. Each pair has
// one slot it can be in.
const kernSlots = 1024

// kern returns how much to add between glyph a and glyph b after it. Fonts
// keep kerning in lists to be searched, slow next to the rest of drawing
// cached text.
func (fc *Face) kern(a, b opentype.GlyphID, ppem fixed) fixed {
	if fc.kerns == nil {
		fc.kerns = make([]kernPair, kernSlots)
	}
	pair := uint64(a)<<16 | uint64(b) + 1
	k := &fc.kerns[(uint32(a)*31+uint32(b))%kernSlots]
	if k.pair != pair {
		*k = kernPair{pair, int32(fc.font.ot.Kern(a, b))}
	}
	if k.kern == 0 {
		return 0
	}
	return scale(fc.font.ot, int(k.kern), ppem)
}

func (fc *Face) glyph(idx opentype.GlyphID, ppem fixed, sub uint8) *glyphMask {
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

func (fc *Face) rasterize(idx opentype.GlyphID, ppem fixed, offX float32) *glyphMask {
	o, z := &fc.outline, &fc.raster
	if err := fc.font.ot.Load(o, idx); err != nil || len(o.Segments) == 0 {
		return nil
	}
	// Font units go up from the baseline, pixels down.
	s := fromFixed(ppem) / float32(fc.font.ot.UnitsPerEm)
	lo, hi := o.Bounds()
	minX := int(math.Floor(float64(lo.X*s + offX)))
	minY := int(math.Floor(float64(-hi.Y * s)))
	w := int(math.Ceil(float64(hi.X*s+offX))) - minX
	h := int(math.Ceil(float64(-lo.Y*s))) - minY
	if w <= 0 || h <= 0 || w > maxGlyphSize || h > maxGlyphSize {
		return nil
	}
	ox, oy := offX-float32(minX), -float32(minY)
	pt := func(p opentype.Point) (float32, float32) { return p.X*s + ox, oy - p.Y*s }
	z.Reset(w, h)
	for i := range o.Segments {
		g := &o.Segments[i]
		x0, y0 := pt(g.P[0])
		switch g.Op {
		case opentype.Move:
			z.MoveTo(x0, y0)
		case opentype.Line:
			z.LineTo(x0, y0)
		case opentype.Quad:
			x1, y1 := pt(g.P[1])
			z.QuadTo(x0, y0, x1, y1)
		case opentype.Cube:
			x1, y1 := pt(g.P[1])
			x2, y2 := pt(g.P[2])
			z.CubeTo(x0, y0, x1, y1, x2, y2)
		}
	}
	z.Close()
	pix := make([]byte, w*h)
	z.Mask(pix, raster.NonZero)
	for i, v := range pix {
		if v != 0 {
			pix[i] = coverageCurve[v]
		}
	}
	if fc.bold > 0 {
		pix, w = embolden(pix, w, h, fromFixed(ppem)*fc.bold)
	}
	return &glyphMask{pix: pix, w: w, h: h, dx: minX, dy: minY}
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

// fixed is a distance in 64ths of a pixel or point. Adding up whole numbers
// keeps a long line of text from drifting.
type fixed int32

// scale converts v from font units to the size ppem, rounded to the nearest.
func scale(f *opentype.Font, v int, ppem fixed) fixed {
	n, em := v*int(ppem), f.UnitsPerEm
	if n < 0 {
		return fixed((n - em/2) / em)
	}
	return fixed((n + em/2) / em)
}

func toFixed(v float32) fixed { return fixed(math.Round(float64(v) * 64)) }

func fromFixed(v fixed) float32 { return float32(v) / 64 }
