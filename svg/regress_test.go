package svg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

func alphaAt(t *testing.T, body string, x, y int) int {
	t.Helper()
	ic, err := Parse([]byte(`<svg viewBox="0 0 20 20">` + body + `</svg>`))
	if err != nil {
		t.Fatal(err)
	}
	c := gfx.NewCanvas(20, 20, 1)
	ic.Draw(c, geom.Rect{W: 20, H: 20}, gfx.Hex(0))
	return int(c.Pix[y*c.Stride+x*4+3])
}

func TestStylesOfRealFiles(t *testing.T) {
	const full = `<rect width="20" height="20"/>`
	const gradient = `<linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>`
	for _, tt := range []struct {
		name, body string
		x, y, want int
	}{
		{"butt caps", `<path d="M6 10H14" stroke="#000" stroke-width="4"/>`, 15, 10, 0},
		{"round caps", `<g stroke-linecap="round"><path d="M6 10H14" stroke="#000" stroke-width="4"/></g>`, 14, 10, 255},
		{"square caps", `<path d="M6 10H14" stroke="#000" stroke-width="4" style="stroke-linecap:square"/>`, 15, 8, 255},
		{"miter joins", `<rect x="5" y="5" width="10" height="10" fill="none" stroke="#000" stroke-width="6"/>`, 2, 2, 255},
		{"bevel joins", `<rect x="5" y="5" width="10" height="10" fill="none" stroke="#000" stroke-width="6" stroke-linejoin="bevel"/>`, 2, 2, 0},
		{"dash", `<path d="M0 10H20" stroke="#000" stroke-width="4" stroke-dasharray="5 5"/>`, 2, 10, 255},
		{"gap", `<path d="M0 10H20" stroke="#000" stroke-width="4" stroke-dasharray="5,5"/>`, 7, 10, 0},
		{"dashes to scale", `<path d="M0 5H10" stroke="#000" stroke-width="2" stroke-dasharray="2" transform="scale(2)"/>`, 6, 10, 0},
		{"dash offset", `<path d="M0 10H20" stroke="#000" stroke-width="4" stroke-dasharray="5" stroke-dashoffset="5"/>`, 2, 10, 0},
		{"no dashes", `<g stroke-dasharray="5"><path d="M0 10H20" stroke="#000" stroke-width="4" stroke-dasharray="none"/></g>`, 7, 10, 255},
		{"move alone", `<path d="M5 5M10 15H15" stroke="#000" stroke-width="4" stroke-linecap="round"/>`, 5, 5, 0},
		{"dot", `<path d="M5 5h0" stroke="#000" stroke-width="4" stroke-linecap="round"/>`, 5, 5, 255},
		{"not displayed", `<g display="none">` + full + `</g>`, 5, 5, 0},
		{"after not displayed", `<g display="none">` + full + `</g>` + full, 5, 5, 255},
		{"hidden", `<g visibility="hidden">` + full + `</g>`, 5, 5, 0},
		{"visible in hidden", `<g visibility="hidden"><rect visibility="visible" width="20" height="20"/></g>`, 5, 5, 255},
		{"skewX", `<rect width="4" height="20" transform="skewX(45)"/>`, 13, 11, 255},
		{"skewY", `<rect width="20" height="4" transform="skewY(45)"/>`, 11, 13, 255},
		{"marker", `<marker>` + full + `</marker>`, 5, 5, 0},
		{"group opacity", `<g opacity=".5">` + full + full + `</g>`, 5, 5, 128},
		{"line and fill opacity", `<rect x="5" y="5" width="10" height="10" opacity=".5" stroke="#000" stroke-width="4"/>`, 6, 10, 128},
		{"opacity in opacity", `<g opacity=".5">` + full + `<g opacity=".5">` + full + full + `</g></g>`, 5, 5, 128},
		{"opacity twice", `<g opacity=".5"><g opacity=".5">` + full + full + `</g></g>`, 5, 5, 64},
		{"opacity of one", `<g opacity=".5"><rect width="20" height="20" opacity=".5"/></g>`, 5, 5, 64},
		{"opacity 0", `<g opacity="0">` + full + full + `</g>`, 5, 5, 0},
		{"after a layer", `<g opacity=".5">` + full + full + `</g>` + full, 5, 5, 255},
		{"gradients in a layer", gradient + `<g opacity=".5"><rect width="20" height="20" fill="url(#g)"/><circle cx="9" cy="9" r="9" fill="url(#g)"/></g>`, 9, 9, 128},
		{"deep layers", strings.Repeat(`<g opacity=".99">`+`<path d="M0 0h1v1z"/>`, 40) + full + strings.Repeat(`</g>`, 40), 9, 9, 171},
	} {
		if got := alphaAt(t, tt.body, tt.x, tt.y); got < tt.want-3 || got > tt.want+3 {
			t.Errorf("%s: %d at %d,%d, want %d", tt.name, got, tt.x, tt.y, tt.want)
		}
	}
}

// Layers and gradients are drawn on canvases used again, which one shape must
// leave empty for the next.
func TestLayersAreClean(t *testing.T) {
	body := `<linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="red"/></linearGradient>
		<g opacity=".5"><rect width="9.5" height="20" fill="url(#g)"/><rect width="5" height="20" fill="url(#g)"/></g>
		<g opacity=".5"><rect x="11" width="9" height="20" fill="url(#g)"/><rect x="11" width="5" height="20" fill="url(#g)"/></g>`
	for x, want := range map[int]int{5: 128, 9: 64, 10: 0, 15: 128} {
		if got := alphaAt(t, body, x, 10); got < want-3 || got > want+3 {
			t.Errorf("column %d is %d, want %d", x, got, want)
		}
	}
}

func BenchmarkManyGradients(b *testing.B) {
	var s strings.Builder
	s.WriteString(`<svg viewBox="0 0 1000 1000"><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>`)
	for i := range 200 {
		fmt.Fprintf(&s, `<circle cx="%d" cy="%d" r="5" fill="url(#g)"/>`, i*37%1000, i*5)
	}
	s.WriteString("</svg>")
	ic := MustParse(s.String())
	c := gfx.NewCanvas(1000, 1000, 1)
	for b.Loop() {
		ic.rasters = nil
		ic.Draw(c, geom.Rect{W: 1000, H: 1000}, gfx.Hex(0))
	}
}

// TestDashesShared checks that shapes do not each keep the dashes of the group
// they are in, and that a list too long to use is left out.
func TestDashesShared(t *testing.T) {
	group := func(dashes, shapes int) *Icon {
		return MustParse(`<svg viewBox="0 0 10 10"><g stroke="red" stroke-dasharray="` + strings.Repeat("1 ", dashes) + `">` +
			strings.Repeat(`<path d="M0 0h1" transform="scale(2)"/>`, shapes) + `</g></svg>`)
	}
	ic := group(6, 2)
	a, b := ic.shapes[0].line.Dash, ic.shapes[1].line.Dash
	if len(a) != 6 || &a[0] != &b[0] {
		t.Errorf("two shapes have lists of their own")
	}
	if n := len(group(maxDashes+1, 1).shapes[0].line.Dash); n != 0 {
		t.Errorf("kept %d dashes", n)
	}
}
