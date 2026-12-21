package svg

import (
	"math"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

func TestGradients(t *testing.T) {
	const redBlue = `<stop offset="0" stop-color="#f00"/><stop offset="100%" stop-color="#00f"/>`
	rect := func(paint string) string { return `<rect width="100" height="100" fill="` + paint + `"/>` }
	mid := gfx.Color{R: 128, B: 128, A: 255}
	red, blue := gfx.Color{R: 255, A: 255}, gfx.Color{B: 255, A: 255}
	type at struct{ x, y int }
	for _, c := range []struct {
		name, body string
		want       map[at]gfx.Color
	}{
		{
			"across the box", `<defs><linearGradient id="g">` + redBlue + `</linearGradient></defs>` + rect("url(#g)"),
			map[at]gfx.Color{{0, 50}: red, {50, 0}: mid, {50, 99}: mid, {99, 50}: blue},
		},
		{
			"defined after use, down", rect("url('#g')") + `<linearGradient id="g" x2="0" y2="1">` + redBlue + `</linearGradient>`,
			map[at]gfx.Color{{50, 0}: red, {5, 50}: mid, {50, 99}: blue},
		},
		{
			"the page's coordinates", `<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="40" x2="60">` + redBlue + `</linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{10, 50}: red, {39, 50}: red, {50, 50}: {R: 121, B: 134, A: 255}, {61, 50}: blue},
		},
		{
			"moved shape", `<linearGradient id="g">` + redBlue + `</linearGradient><g transform="translate(50 0)">` + rect("url(#g)") + `</g>`,
			map[at]gfx.Color{{10, 50}: {}, {50, 50}: red, {99, 50}: mid},
		},
		{
			"gradientTransform", `<linearGradient id="g" gradientTransform="rotate(90)">` + redBlue + `</linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{50, 0}: red, {50, 50}: mid, {50, 99}: blue},
		},
		{
			"radial", `<radialGradient id="g">` + redBlue + `</radialGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{50, 50}: red, {75, 50}: mid, {50, 25}: mid, {99, 50}: blue, {0, 0}: blue},
		},
		{
			"stops from another", `<linearGradient id="s">` + redBlue + `</linearGradient><linearGradient id="g" x2="0" y2="1" href="#s"/>` + rect("url(#g)"),
			map[at]gfx.Color{{50, 0}: red, {50, 99}: blue},
		},
		{
			"hard edge", `<linearGradient id="g"><stop stop-color="red"/><stop offset=".5" stop-color="red"/><stop offset=".5" stop-color="blue"/></linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{48, 50}: red, {52, 50}: blue},
		},
		{
			"see-through", `<linearGradient id="g"><stop style="stop-color:#f00;stop-opacity:.5"/></linearGradient><g opacity=".5">` + rect("url(#g)") + `</g>`,
			map[at]gfx.Color{{50, 50}: {R: 64, A: 64}},
		},
		{
			"stroke", `<linearGradient id="g">` + redBlue + `</linearGradient><rect x="10" y="10" width="80" height="80" fill="none" stroke="url(#g)" stroke-width="20"/>`,
			map[at]gfx.Color{{10, 50}: red, {50, 10}: mid, {89, 50}: blue, {50, 50}: {}},
		},
		{
			"no length", `<linearGradient id="g" x2="0">` + redBlue + `</linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{0, 50}: blue, {99, 50}: blue},
		},
		{
			"percentages of the page", `<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0%" x2="100%">` + redBlue + `</linearGradient><rect width="50" height="100" fill="url(#g)"/>`,
			map[at]gfx.Color{{0, 50}: red, {49, 50}: {R: 129, B: 126, A: 255}},
		},
		{
			"defaults on the page", `<radialGradient id="g" gradientUnits="userSpaceOnUse">` + redBlue + `</radialGradient><rect width="51" height="100" fill="url(#g)"/>`,
			map[at]gfx.Color{{50, 50}: red, {25, 50}: {R: 130, B: 125, A: 255}, {0, 50}: blue},
		},
		{
			"fading out", `<linearGradient id="g"><stop stop-color="orange"/><stop offset="1" stop-color="transparent"/></linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{0, 50}: {R: 254, G: 165, A: 254}, {99, 50}: {A: 1}},
		},
		{
			"the icon's colour", `<linearGradient id="g"><stop stop-color="currentColor"/><stop offset="1" stop-color="currentColor" stop-opacity="50%"/></linearGradient>` + rect("url(#g)"),
			map[at]gfx.Color{{0, 50}: {G: 255, A: 255}, {99, 50}: {G: 128, A: 128}},
		},
		{"missing, with the icon's colour", rect("url(#nope) currentColor"), map[at]gfx.Color{{50, 50}: {G: 255, A: 255}}},
		{"missing", rect("url(#nope)"), map[at]gfx.Color{{50, 50}: {}}},
		{"missing, with a fallback", rect("url(#nope) blue"), map[at]gfx.Color{{50, 50}: blue}},
		{"no stops", `<linearGradient id="g"/>` + rect("url(#g) red"), map[at]gfx.Color{{50, 50}: red}},
		{
			"circle of references", `<linearGradient id="a" href="#b"/><linearGradient id="b" href="#a"/>` + rect("url(#a)"),
			map[at]gfx.Color{{50, 50}: {}},
		},
	} {
		ic, err := Parse([]byte(`<svg viewBox="0 0 100 100">` + c.body + `</svg>`))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		cv := gfx.NewCanvas(100, 100, 1)
		ic.Draw(cv, geom.Rect{W: 100, H: 100}, gfx.Color{G: 255, A: 255})
		for p, want := range c.want {
			px := cv.Pix[p.y*cv.Stride+p.x*4:]
			for i, w := range []uint8{want.R, want.G, want.B, want.A} {
				if d := int(px[i]) - int(w); d < -4 || d > 4 {
					t.Errorf("%s: (%d, %d) is %v, want %v", c.name, p.x, p.y, px[:4], want)
					break
				}
			}
		}
	}
}

func TestPaints(t *testing.T) {
	for s, want := range map[string]gfx.Color{
		"#f80": {R: 255, G: 136, A: 255}, "#F808": {R: 255, G: 136, A: 136}, "#11223344": {R: 17, G: 34, B: 51, A: 68},
		"rgb(1, 2, 3)": {R: 1, G: 2, B: 3, A: 255}, "rgb(100%,0%,50%)": {R: 255, B: 128, A: 255},
		"rgba(1,2,3,.5)": {R: 1, G: 2, B: 3, A: 128}, "rgb(1 2 3 / 50%)": {R: 1, G: 2, B: 3, A: 128},
		"rgb(300,-5,0)": {R: 255, A: 255}, "Orange": {R: 255, G: 165, A: 255}, "rebeccapurple": {R: 102, G: 51, B: 153, A: 255},
		// Not colours, so the parent's stays.
		"#12": {R: 9, A: 9}, "#12345g": {R: 9, A: 9}, "rgb(1,2)": {R: 9, A: 9}, "rgb(1,2,3": {R: 9, A: 9}, "nope": {R: 9, A: 9},
	} {
		if got := parsePaint(s, paint{kind: paintColor, col: gfx.Color{R: 9, A: 9}}); got.kind != paintColor || got.col != want {
			t.Errorf("%q is %v, want %v", s, got.col, want)
		}
	}
	if n := len(named()); n != 148 {
		t.Errorf("%d colour names", n)
	}
	for _, f := range strings.Fields(colourNames) {
		if c, ok := named()[f]; ok && c.A != 255 {
			t.Errorf("%s is %v", f, c)
		}
	}
}

func TestBounds(t *testing.T) {
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }
	for d, want := range map[string]geom.Rect{
		"M10 20 L30 5 Z":          {X: 10, Y: 5, W: 20, H: 15},
		"M0 0 C0 40 100 40 100 0": {W: 100, H: 30},
		"M0 0 C100 0 100 10 0 10": {W: 75, H: 10},
		"M0 0 C10 10 20 20 30 30": {W: 30, H: 30},
	} {
		if got := bounds(parsePath(d)); !near(got.X, want.X) || !near(got.Y, want.Y) || !near(got.W, want.W) || !near(got.H, want.H) {
			t.Errorf("bounds(%s) = %v, want %v", d, got, want)
		}
	}
	if got := bounds(ellipseSegs(50, 50, 30, 20)); !near(got.X, 20) || !near(got.W, 60) || !near(got.H, 40) {
		t.Errorf("bounds of an ellipse = %v", got)
	}
}
