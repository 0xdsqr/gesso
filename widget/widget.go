package widget

import (
	"github.com/0xdsqr/vellum/gfx"
)

func over(bg, layer gfx.Color) gfx.Color {
	if bg.A == 0 {
		return layer
	}
	top := layer
	top.A = 255
	out := gfx.Lerp(bg, top, float32(layer.A)/255)
	out.A = bg.A
	return out
}

func fade(c gfx.Color, f float32) gfx.Color {
	c.A = uint8(float32(c.A)*f + 0.5)
	return c
}

func clamp(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

const disabledAlpha = 0.45
