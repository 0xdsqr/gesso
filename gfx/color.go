package gfx

type Color struct{ R, G, B, A uint8 }

func Hex(rgb uint32) Color {
	return Color{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 0xff}
}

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
