package svg

import (
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

const clock = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 21a9 9 0 1 1 0-18 9 9 0 0 1 0 18z"/><path d="M12 7v5l3 3"/><rect x="3" y="3" width="4" height="4" rx="1"/></svg>`

func BenchmarkParse(b *testing.B) {
	data := []byte(clock)
	for b.Loop() {
		if _, err := Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRasterize(b *testing.B) {
	ic := MustParse(clock)
	for b.Loop() {
		ic.rasters = ic.rasters[:0]
		ic.raster(32, 32, 0, 0, 32, 32, gfx.Color{})
	}
}

func BenchmarkDrawCached(b *testing.B) {
	ic := MustParse(clock)
	c := gfx.NewCanvas(2400, 1600, 2)
	r := geom.Rect{X: 100, Y: 100, W: 16, H: 16}
	col := gfx.Hex(0xededef)
	for b.Loop() {
		ic.Draw(c, r, col)
	}
}

func BenchmarkDrawToolbar(b *testing.B) {
	ic := MustParse(clock)
	c := gfx.NewCanvas(2400, 1600, 2)
	col := gfx.Hex(0xededef)
	for b.Loop() {
		for i := range 40 {
			ic.Draw(c, geom.Rect{X: float32(20 + i*28), Y: 20, W: 16, H: 16}, col)
		}
	}
}
