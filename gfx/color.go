package gfx

// Color is a straight (not premultiplied) sRGB colour with alpha.
type Color struct{ R, G, B, A uint8 }

// Hex returns the opaque colour 0xRRGGBB.
func Hex(rgb uint32) Color {
	return Color{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 0xff}
}

// WithAlpha returns c with its alpha set to a, clamped to [0, 1].
func (c Color) WithAlpha(a float32) Color {
	c.A = uint8(clamp01(a)*255 + 0.5)
	return c
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
