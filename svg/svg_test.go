package svg

import (
	"runtime"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

func draw(t *testing.T, src string, col gfx.Color) *gfx.Canvas {
	t.Helper()
	ic, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	c := gfx.NewCanvas(20, 20, 1)
	c.Clear(gfx.Hex(0xffffff))
	ic.Draw(c, geom.Rect{W: 20, H: 20}, col)
	return c
}

func at(c *gfx.Canvas, x, y int) [3]uint8 {
	o := y*c.Stride + x*4
	return [3]uint8{c.Pix[o], c.Pix[o+1], c.Pix[o+2]}
}

func TestParseErrors(t *testing.T) {
	for name, src := range map[string]string{
		"no svg":     `<g><path d="M0 0L1 1"/></g>`,
		"no viewBox": `<svg><path d="M0 0L1 1"/></svg>`,
		"bad xml":    `<svg viewBox="0 0 10 10"><path`,
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Parse([]byte(`<svg width="10" height="10"/>`)); err != nil {
		t.Errorf("width and height instead of viewBox: %v", err)
	}
}

func TestMustParsePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustParse did not panic")
		}
	}()
	MustParse("<nope/>")
}

func TestCurrentColor(t *testing.T) {
	c := draw(t, `<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`, gfx.Hex(0x00ff00))
	if got := at(c, 10, 10); got != [3]uint8{0, 255, 0} {
		t.Errorf("currentColor drew %v", got)
	}
}

func TestExplicitColours(t *testing.T) {
	src := `<svg viewBox="0 0 10 10"><rect width="5" height="10" fill="#f00"/><rect x="5" width="5" height="10" fill="currentColor"/></svg>`
	c := draw(t, src, gfx.Hex(0x0000ff))
	if got := at(c, 2, 10); got != [3]uint8{255, 0, 0} {
		t.Errorf("explicit red drew %v", got)
	}
	if got := at(c, 17, 10); got != [3]uint8{0, 0, 255} {
		t.Errorf("currentColor beside explicit colour drew %v", got)
	}
}

func TestDefaultFillIsBlack(t *testing.T) {
	c := draw(t, `<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="5"/></svg>`, gfx.Hex(0xff0000))
	if got := at(c, 10, 10); got != [3]uint8{0, 0, 0} {
		t.Errorf("default fill drew %v", got)
	}
	if got := at(c, 0, 0); got != [3]uint8{255, 255, 255} {
		t.Errorf("circle painted its corner: %v", got)
	}
}

func TestStrokeAndTransform(t *testing.T) {
	src := `<svg viewBox="0 0 10 10"><g transform="translate(5 0)"><line x1="0" y1="0" x2="0" y2="10" stroke="currentColor" stroke-width="2"/></g></svg>`
	c := draw(t, src, gfx.Hex(0x000000))
	if got := at(c, 10, 10); got[0] > 10 {
		t.Errorf("translated stroke missing at centre: %v", got)
	}
	if got := at(c, 2, 10); got != [3]uint8{255, 255, 255} {
		t.Errorf("stroke drawn at the untranslated position: %v", got)
	}
}

func TestIgnoresDefs(t *testing.T) {
	src := `<svg viewBox="0 0 10 10"><defs><rect width="10" height="10" fill="red"/></defs></svg>`
	c := draw(t, src, gfx.Hex(0x000000))
	if got := at(c, 10, 10); got != [3]uint8{255, 255, 255} {
		t.Errorf("shape inside defs was drawn: %v", got)
	}
}

func TestAspectRatioKept(t *testing.T) {
	ic := MustParse(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`)
	c := gfx.NewCanvas(40, 20, 1)
	c.Clear(gfx.Hex(0xffffff))
	ic.Draw(c, geom.Rect{W: 40, H: 20}, gfx.Hex(0x000000))
	if got := at(c, 20, 10); got[0] != 0 {
		t.Errorf("centre not drawn: %v", got)
	}
	if got := at(c, 2, 10); got[0] != 255 {
		t.Errorf("icon stretched to the edge: %v", got)
	}
}

func TestPathCommands(t *testing.T) {
	// Every path command, absolute and relative, drawing the same 10x10
	// square inside a 20x20 view box.
	for _, d := range []string{
		"M5 5 L15 5 L15 15 L5 15 Z",
		"m5 5 l10 0 l0 10 l-10 0 z",
		"M5 5 H15 V15 H5 Z",
		"M5 5 h10 v10 h-10 z",
		"M5 5 C5 5 15 5 15 5 S15 15 15 15 L5 15 Z",
		"M5 5 Q10 5 15 5 T15 15 L5 15 Z",
		"M5 5 15 5 15 15 5 15Z",
		"M5,5L15,5L15,15L5,15z",
	} {
		c := draw(t, `<svg viewBox="0 0 20 20"><path fill="currentColor" d="`+d+`"/></svg>`, gfx.Hex(0x000000))
		if got := at(c, 10, 10); got[0] != 0 {
			t.Errorf("%q: centre not filled: %v", d, got)
		}
		if got := at(c, 2, 2); got[0] != 255 {
			t.Errorf("%q: outside filled: %v", d, got)
		}
	}
}

func TestArcs(t *testing.T) {
	src := `<svg viewBox="0 0 20 20"><path fill="currentColor" d="M2 10 A8 8 0 0 1 18 10 A8 8 0 0 1 2 10 Z"/></svg>`
	c := draw(t, src, gfx.Hex(0x000000))
	if at(c, 10, 10)[0] != 0 || at(c, 10, 4)[0] != 0 || at(c, 10, 16)[0] != 0 {
		t.Errorf("arc circle not filled: centre %v top %v bottom %v", at(c, 10, 10), at(c, 10, 4), at(c, 10, 16))
	}
	if at(c, 1, 1)[0] != 255 {
		t.Error("arc circle filled its corner")
	}
}

func TestShapesAndStyles(t *testing.T) {
	red, green := [3]uint8{255, 0, 0}, [3]uint8{0, 128, 0}
	// Drawn with red as the current colour; black is the default fill, so
	// every case must paint something other than black to prove it parsed.
	for name, c := range map[string]struct {
		src  string
		want [3]uint8
	}{
		"polygon":      {`<polygon points="5,5 15,5 15,15 5,15" fill="currentColor"/>`, red},
		"ellipse":      {`<ellipse cx="10" cy="10" rx="6" ry="4" fill="currentColor"/>`, red},
		"style attr":   {`<rect x="5" y="5" width="10" height="10" style="fill: currentColor; stroke: none"/>`, red},
		"rounded rect": {`<rect x="5" y="5" width="10" height="10" rx="2" fill="currentColor"/>`, red},
		"inherited":    {`<g fill="currentColor"><rect x="5" y="5" width="10" height="10"/></g>`, red},
		"inherit kw":   {`<g fill="green"><rect x="5" y="5" width="10" height="10" fill="inherit"/></g>`, green},
		"scaled":       {`<g transform="scale(2)"><rect x="2.5" y="2.5" width="5" height="5" fill="currentColor"/></g>`, red},
		"matrix":       {`<rect transform="matrix(1 0 0 1 5 5)" width="10" height="10" fill="currentColor"/>`, red},
		"rotated":      {`<rect transform="rotate(45 10 10)" x="7" y="7" width="6" height="6" fill="currentColor"/>`, red},
		"stroked":      {`<polyline points="2,10 18,10" stroke="currentColor" stroke-width="4" fill="none"/>`, red},
		"rgb":          {`<rect x="5" y="5" width="10" height="10" fill="rgb(0, 128, 0)"/>`, green},
		"named":        {`<rect x="5" y="5" width="10" height="10" fill="green"/>`, green},
		"short hex":    {`<rect x="5" y="5" width="10" height="10" fill="#f00"/>`, red},
	} {
		cv := draw(t, `<svg viewBox="0 0 20 20">`+c.src+`</svg>`, gfx.Hex(0xff0000))
		if got := at(cv, 10, 10); got != c.want {
			t.Errorf("%s: centre is %v, want %v", name, got, c.want)
		}
		if got := at(cv, 1, 1); got != [3]uint8{255, 255, 255} {
			t.Errorf("%s: corner painted: %v", name, got)
		}
	}
}

func TestOpacityAndNone(t *testing.T) {
	c := draw(t, `<svg viewBox="0 0 20 20"><rect width="20" height="20" fill="currentColor" fill-opacity="0.5"/></svg>`, gfx.Hex(0x000000))
	if got := at(c, 10, 10)[0]; got < 120 || got > 135 {
		t.Errorf("half-opaque black over white = %d", got)
	}
	c = draw(t, `<svg viewBox="0 0 20 20"><rect width="20" height="20" fill="none"/></svg>`, gfx.Hex(0x000000))
	if got := at(c, 10, 10); got != [3]uint8{255, 255, 255} {
		t.Errorf("fill=none painted %v", got)
	}
}

func TestDrawCachesPerColour(t *testing.T) {
	ic := MustParse(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="#f00"/><circle cx="5" cy="5" r="2" fill="currentColor"/></svg>`)
	c := gfx.NewCanvas(10, 10, 1)
	ic.Draw(c, geom.Rect{W: 10, H: 10}, gfx.Hex(0x00ff00))
	ic.Draw(c, geom.Rect{W: 10, H: 10}, gfx.Hex(0x0000ff))
	if got := at(c, 5, 5); got != [3]uint8{0, 0, 255} {
		t.Errorf("second colour drew %v; the first colour's raster was reused", got)
	}
	ic.Draw(c, geom.Rect{}, gfx.Hex(0))
}

func TestFillRule(t *testing.T) {
	const square = `M0 0H20V20H0Z M5 5H15V15H5Z`
	for _, c := range []struct {
		src  string
		hole bool
	}{
		{`<svg viewBox="0 0 20 20"><path d="` + square + `"/></svg>`, false},
		{`<svg viewBox="0 0 20 20"><path fill-rule="evenodd" d="` + square + `"/></svg>`, true},
		{`<svg viewBox="0 0 20 20"><g fill-rule="evenodd"><path d="` + square + `"/></g></svg>`, true},
		{`<svg viewBox="0 0 20 20"><g style="fill-rule: evenodd"><path fill-rule="nonzero" d="` + square + `"/></g></svg>`, false},
		{`<svg viewBox="0 0 20 20"><g fill-rule="evenodd"><path fill-rule="inherit" d="` + square + `"/></g></svg>`, true},
	} {
		ic := MustParse(c.src)
		cv := gfx.NewCanvas(20, 20, 1)
		ic.Draw(cv, geom.Rect{W: 20, H: 20}, gfx.Color{A: 255})
		centre, ring := cv.Pix[(10*20+10)*4+3], cv.Pix[(10*20+2)*4+3]
		if ring != 255 || (centre == 0) != c.hole {
			t.Errorf("%s: centre alpha %d, ring %d, want hole %v", c.src, centre, ring, c.hole)
		}
	}
}

// An icon drawn far larger than the canvas used to be rasterized in full.
func TestHugeIconRasterizesOnlyWhatShows(t *testing.T) {
	ic := MustParse(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="currentColor"/></svg>`)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	c := gfx.NewCanvas(100, 100, 2)
	ic.Draw(c, geom.Rect{X: -1950, Y: -1950, W: 4000, H: 4000}, gfx.Color{A: 255})
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 4<<20 {
		t.Errorf("drawing allocated %d bytes", n)
	}
	if c.Pix[(50*100+50)*4+3] != 255 {
		t.Error("the middle of the circle is not drawn")
	}
	// Its edge, compared with drawing the whole icon at a smaller scale.
	small := gfx.NewCanvas(60, 60, 1)
	ic.Draw(small, geom.Rect{X: -1000 + 30, Y: -1000 + 30, W: 2000, H: 2000}, gfx.Color{A: 255})
	big := gfx.NewCanvas(2100, 2100, 1)
	ic.Draw(big, geom.Rect{X: 30, Y: 30, W: 2000, H: 2000}, gfx.Color{A: 255})
	for y := range 60 {
		for x := range 60 {
			a, b := small.Pix[(y*60+x)*4+3], big.Pix[((y+1000)*2100+x+1000)*4+3]
			if d := int(a) - int(b); d < -2 || d > 2 {
				t.Fatalf("pixel %d,%d: %d drawing what shows, %d drawing all", x, y, a, b)
			}
		}
	}
}
