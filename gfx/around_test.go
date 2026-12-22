package gfx

import (
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

// Leaving out a hole changes no pixel outside it, and saves painting inside.
func TestFillRoundRectAround(t *testing.T) {
	r := geom.Rect{X: 3.25, Y: 4, W: 60, H: 50.5}
	hole := geom.Rect{X: 10.2, Y: 12, W: 30, H: 80}
	for _, col := range []Color{Hex(0x336699), Hex(0x336699).WithAlpha(0.4)} {
		whole, around := NewCanvas(140, 120, 2), NewCanvas(140, 120, 2)
		whole.Clear(Hex(0xffffff))
		around.Clear(Hex(0xffffff))
		whole.FillRoundRect(r, 9, col)
		around.FillRoundRectAround(r, 9, col, hole)
		saved := 0
		for y := range 120 {
			for x := range 140 {
				at := y*whole.Stride + x*4
				if [4]byte(whole.Pix[at:]) == [4]byte(around.Pix[at:]) {
					continue
				}
				p := geom.Point{X: (float32(x) + 0.5) / 2, Y: (float32(y) + 0.5) / 2}
				if !hole.Contains(p) {
					t.Fatalf("pixel %d,%d outside the hole differs", x, y)
				}
				saved++
			}
		}
		if saved < 3500 {
			t.Errorf("only %d pixels were left out", saved)
		}
	}
}
