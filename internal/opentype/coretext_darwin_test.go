package opentype

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/0xdsqr/gesso/internal/objc"
)

// TestCoreText compares what this package reads from every font that comes
// with macOS with what the system's own reader, CoreText, does. It takes some
// seconds and depends on the machine, so it only runs with GESSO_LIVE=1.
//
// Fonts with variations are left out: CoreText picks other shapes from those
// than the default ones, which are all gesso reads.
func TestCoreText(t *testing.T) {
	if os.Getenv("GESSO_LIVE") != "1" {
		t.Skip("set GESSO_LIVE=1 to compare the system's fonts with CoreText")
	}
	runtime.LockOSThread() // for the autorelease pools
	defer runtime.UnlockOSThread()

	ct := newCoreText(t)
	var files []string
	for _, dir := range []string{"/System/Library/Fonts/*", "/System/Library/Fonts/Supplemental/*"} {
		found, err := filepath.Glob(dir)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	fonts, glyphs, pairs := 0, 0, 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // a folder
		}
		pool := objc.Class("NSAutoreleasePool").Send(objc.Sel("new"))
		descriptors := ct.open(path)
		for i := range min(Count(data), descriptors.Int(objc.Sel("count"))) {
			f, err := Parse(data, i)
			if err != nil || len(f.Table("fvar")) > 0 {
				continue
			}
			font := ct.font(descriptors, i, f.UnitsPerEm)
			if ct.count(font) != f.NumGlyphs {
				continue // the system puts the fonts of some files in another order
			}
			fonts++
			name := fmt.Sprintf("%s font %d", filepath.Base(path), i)
			t.Run(name, func(t *testing.T) {
				n, p := ct.compare(t, f, font)
				glyphs, pairs = glyphs+n, pairs+p
			})
			font.Send(objc.Sel("release"))
		}
		descriptors.Send(objc.Sel("release"))
		pool.Send(objc.Sel("drain"))
	}
	t.Logf("compared %d glyphs and %d pairs of %d fonts", glyphs, pairs, fonts)
	if fonts < 100 {
		t.Errorf("found only %d fonts", fonts)
	}
}

func (ct *coreText) compare(t *testing.T, f *Font, font objc.ID) (glyphs, pairs int) {
	near := func(a, b, within float64) bool { return math.Abs(a-b) <= within }
	var o Outline
	slack := 3 + float64(f.UnitsPerEm)/500
	for g := 0; g < f.NumGlyphs && !t.Failed(); g += 1 + f.NumGlyphs/1500 {
		glyphs++
		if want := ct.advance(font, g); !near(float64(f.Advance(GlyphID(g))), want, 1) {
			t.Errorf("glyph %d advances %d, want %v", g, f.Advance(GlyphID(g)), want)
		}
		if err := f.Load(&o, GlyphID(g)); err != nil {
			t.Errorf("glyph %d: %v", g, err)
			continue
		}
		var got extent
		for _, s := range o.Segments {
			got.add(s)
		}
		want := ct.extent(font, g)
		if got.any != want.any || !near(got.lo[0], want.lo[0], slack) || !near(got.lo[1], want.lo[1], slack) ||
			!near(got.hi[0], want.hi[0], slack) || !near(got.hi[1], want.hi[1], slack) {
			t.Errorf("glyph %d covers %v, want %v", g, got, want)
		}
	}
	if len(f.Table("kerx")) > 0 || len(f.kern.lookups) == 0 && len(f.Table("GPOS")) > 0 {
		// gesso does not read Apple's kerx tables, and CoreText leaves out the
		// kern table when there is a GPOS one, even if that has no kerning.
		return glyphs, pairs
	}
	const letters = "AVTWYPLFRaeovwyrt.,-K"
	for _, x := range letters {
		for _, y := range letters {
			a, b := f.Glyph(x), f.Glyph(y)
			want, ok := ct.kern(font, string(x)+string(y), a, b)
			if a == 0 || b == 0 || !ok {
				continue
			}
			pairs++
			if got := float64(f.Kern(a, b)); !near(got, want-float64(f.Advance(a)), 1) {
				t.Errorf("%c%c is kerned by %v, want %v", x, y, got, want-float64(f.Advance(a)))
				return glyphs, pairs
			}
		}
	}
	return glyphs, pairs
}

// extent is the area a glyph covers, measured along its curves.
type extent struct {
	any    bool
	lo, hi [2]float64
	pen    Point
}

func (e *extent) add(s Segment) {
	p0 := e.pen
	at := func(t, u float32) (p Point) {
		w := [3][4]float32{{u, t}, {u * u, 2 * u * t, t * t}, {u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t}}[s.Op-Line]
		for k, q := range []Point{p0, s.P[0], s.P[1], s.P[2]} {
			p.X += w[k] * q.X
			p.Y += w[k] * q.Y
		}
		return p
	}
	switch s.Op {
	case Move:
		e.pen = s.P[0]
		return
	case Line, Quad, Cube:
		const steps = 16
		for i := range steps + 1 {
			v := float32(i) / steps
			e.mark(at(v, 1-v))
		}
		e.pen = s.P[s.Op-Line]
	}
}

func (e *extent) mark(p Point) {
	v := [2]float64{float64(p.X), float64(p.Y)}
	if !e.any {
		e.any, e.lo, e.hi = true, v, v
	}
	for i := range v {
		e.lo[i], e.hi[i] = min(e.lo[i], v[i]), max(e.hi[i], v[i])
	}
}

// coreText is the functions of CoreText the test uses, and memory for their
// results, which must not be on the stack.
type coreText struct {
	descriptors, create, glyphCount, path, advances objc.Func
	line, runs, runCount, runGlyphs, runPositions   objc.Func
	apply, releasePath                              objc.Func
	fontKey                                         objc.ID

	glyphs    [2]uint16
	sizes     [1]objc.Size
	positions [2]objc.Point
	walked    extent
	walk      *objc.Block
}

func newCoreText(t *testing.T) *coreText {
	load := func(name string) objc.Lib {
		lib, err := objc.Load("/System/Library/Frameworks/" + name + ".framework/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return lib
	}
	load("Foundation")
	text, graphics := load("CoreText"), load("CoreGraphics")
	ct := new(coreText)
	for _, f := range []struct {
		fn   *objc.Func
		lib  objc.Lib
		name string
	}{
		{&ct.descriptors, text, "CTFontManagerCreateFontDescriptorsFromURL"},
		{&ct.create, text, "CTFontCreateWithFontDescriptor"},
		{&ct.glyphCount, text, "CTFontGetGlyphCount"},
		{&ct.path, text, "CTFontCreatePathForGlyph"},
		{&ct.advances, text, "CTFontGetAdvancesForGlyphs"},
		{&ct.line, text, "CTLineCreateWithAttributedString"},
		{&ct.runs, text, "CTLineGetGlyphRuns"},
		{&ct.runCount, text, "CTRunGetGlyphCount"},
		{&ct.runGlyphs, text, "CTRunGetGlyphs"},
		{&ct.runPositions, text, "CTRunGetPositions"},
		{&ct.apply, graphics, "CGPathApplyWithBlock"},
		{&ct.releasePath, graphics, "CGPathRelease"},
	} {
		fn, err := f.lib.Symbol(f.name)
		if err != nil {
			t.Fatal(err)
		}
		*f.fn = fn
	}
	key, err := text.Constant("kCTFontAttributeName")
	if err != nil {
		t.Fatal(err)
	}
	ct.fontKey = key
	ct.walk = objc.NewBlock(func(m *objc.Msg) {
		// A CGPathElement: its kind, numbered like Op, and where its points are.
		arg := m.Uint()
		el := *(**struct {
			kind   int32
			points *[3]objc.Point
		})(unsafe.Pointer(&arg))
		if Op(el.kind) > Cube {
			return // closing the path
		}
		s := Segment{Op: Op(el.kind)}
		for i := range max(int(s.Op), 1) {
			s.P[i] = Point{float32(el.points[i].X), float32(el.points[i].Y)}
		}
		ct.walked.add(s)
	})
	t.Cleanup(ct.walk.Free)
	return ct
}

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	id := objc.Class("NSString").Send(objc.Sel("stringWithUTF8String:"), objc.ToC(unsafe.Pointer(&b[0])))
	runtime.KeepAlive(b)
	return id
}

func (ct *coreText) open(path string) objc.ID {
	url := objc.Class("NSURL").Send(objc.Sel("fileURLWithPath:"), nsString(path))
	return objc.ID(ct.descriptors.Call(url))
}

func (ct *coreText) font(descriptors objc.ID, i, size int) objc.ID {
	return objc.ID(ct.create.Call(descriptors.Send(objc.Sel("objectAtIndex:"), i), float64(size), uintptr(0)))
}

func (ct *coreText) count(font objc.ID) int { return int(ct.glyphCount.Call(font)) }

func (ct *coreText) advance(font objc.ID, g int) float64 {
	const horizontal = 1
	ct.glyphs[0] = uint16(g)
	ct.advances.Call(font, horizontal, objc.ToC(unsafe.Pointer(&ct.glyphs)), objc.ToC(unsafe.Pointer(&ct.sizes)), 1)
	return ct.sizes[0].W
}

func (ct *coreText) extent(font objc.ID, g int) extent {
	ct.walked = extent{}
	if path := ct.path.Call(font, uint(g), uintptr(0)); path != 0 {
		ct.apply.Call(path, ct.walk)
		ct.releasePath.Call(path)
	}
	return ct.walked
}

// kern returns where glyph b goes after glyph a when s is laid out, if those
// are the glyphs used for it.
func (ct *coreText) kern(font objc.ID, s string, a, b GlyphID) (float64, bool) {
	attrs := objc.Class("NSDictionary").Send(objc.Sel("dictionaryWithObject:forKey:"), font, ct.fontKey)
	text := objc.Class("NSAttributedString").Send(objc.Sel("alloc")).
		Send(objc.Sel("initWithString:attributes:"), nsString(s), attrs)
	defer text.Send(objc.Sel("release"))
	line := objc.ID(ct.line.Call(text))
	defer line.Send(objc.Sel("release"))
	runs := objc.ID(ct.runs.Call(line))
	if runs.Int(objc.Sel("count")) != 1 {
		return 0, false
	}
	run := runs.Send(objc.Sel("objectAtIndex:"), 0)
	if ct.runCount.Call(run) != 2 {
		return 0, false
	}
	ct.runGlyphs.Call(run, objc.Range{}, objc.ToC(unsafe.Pointer(&ct.glyphs)))
	ct.runPositions.Call(run, objc.Range{}, objc.ToC(unsafe.Pointer(&ct.positions)))
	return ct.positions[1].X, ct.glyphs == [2]uint16{uint16(a), uint16(b)}
}
