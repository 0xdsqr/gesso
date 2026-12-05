package gfx

import (
	"image"
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

const (
	retinaW, retinaH = 2400, 1600
	retinaScale      = 2
)

var (
	window = Hex(0x0b0b0c)
	panel  = Hex(0x18181a)
	card   = Hex(0x1f1f22)
	text   = Hex(0xededef)
	accent = Hex(0x8b6cf6)
)

func glyphMask(w, h int) []byte {
	m := make([]byte, w*h)
	for y := range h {
		for x := range w {
			if (x+y)%3 != 0 {
				m[y*w+x] = byte(64 + (x*y)%192)
			}
		}
	}
	return m
}

func iconPath() *Path {
	var p Path
	p.MoveTo(4, 5)
	p.LineTo(20, 5)
	p.QuadTo(22, 5, 22, 7)
	p.LineTo(22, 17)
	p.QuadTo(22, 19, 20, 19)
	p.LineTo(4, 19)
	p.QuadTo(2, 19, 2, 17)
	p.LineTo(2, 7)
	p.QuadTo(2, 5, 4, 5)
	p.MoveTo(9, 5)
	p.LineTo(9, 19)
	return &p
}

func BenchmarkClearRetinaWindow(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.Clear(window)
	}
}

func BenchmarkFillRoundRectRetinaWindow(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.Clear(window)
		c.FillRoundRect(geom.Rect{X: 220, Y: 8, W: 972, H: 784}, 12, panel)
	}
}

func BenchmarkFillRectRow(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.FillRect(geom.Rect{X: 228, Y: 60, W: 380, H: 52}, card)
	}
}

func BenchmarkFillRoundRectButton(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.FillRoundRect(geom.Rect{X: 600, Y: 300, W: 120, H: 32}, 8, accent)
	}
}

func BenchmarkStrokeRoundRectCard(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.StrokeRoundRect(geom.Rect{X: 640, Y: 200, W: 520, H: 200}, 10, 1, card)
	}
}

func BenchmarkBlendMaskGlyph(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	m := glyphMask(18, 26)
	for b.Loop() {
		c.BlendMask(m, 18, 26, 18, 500, 400, text)
	}
}

func BenchmarkBlendMaskLine(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	m := glyphMask(18, 26)
	for b.Loop() {
		for i := range 60 {
			c.BlendMask(m, 18, 26, 18, 460+i*16, 400, text)
		}
	}
}

func BenchmarkBlendImageIcon(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	icon := NewCanvas(192, 192, retinaScale)
	icon.FillRoundRect(geom.Rect{W: 96, H: 96}, 20, accent)
	for b.Loop() {
		c.BlendImage(icon, 1000, 500)
	}
}

func BenchmarkFillPathCircle(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	var p Path
	p.Circle(500, 300, 4)
	for b.Loop() {
		c.FillPath(&p, accent)
	}
}

func BenchmarkStrokePathIcon(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	p := iconPath()
	for b.Loop() {
		c.StrokePath(p, 1.5, text)
	}
}

func BenchmarkFillPathLinear(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	p := iconPath()
	for b.Loop() {
		c.FillPathLinear(p, geom.Point{X: 2, Y: 5}, geom.Point{X: 22, Y: 19}, accent, panel)
	}
}

func BenchmarkClippedFill(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	for b.Loop() {
		c.PushClip(geom.Rect{X: 220, Y: 60, W: 400, H: 700})
		c.FillRoundRect(geom.Rect{X: 200, Y: 40, W: 460, H: 760}, 12, panel)
		c.PopClip()
	}
}

func BenchmarkFrameList(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	m := glyphMask(18, 26)
	icon := iconPath()
	for b.Loop() {
		c.Clear(window)
		c.FillRoundRect(geom.Rect{X: 220, Y: 8, W: 972, H: 784}, 12, panel)
		c.PushClip(geom.Rect{X: 220, Y: 60, W: 400, H: 732})
		for row := range 13 {
			y := float32(64 + row*56)
			if row == 0 {
				c.FillRoundRect(geom.Rect{X: 228, Y: y, W: 384, H: 52}, 8, card)
			}
			c.StrokePath(icon, 1.5, accent)
			for i := range 40 {
				c.BlendMask(m, 18, 26, 18, 560+i*14, int(y*retinaScale)+16, text)
			}
		}
		c.PopClip()
	}
}

func BenchmarkFillShadowMenu(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	r := geom.Rect{X: 300, Y: 200, W: 220, H: 280}
	sh := Hex(0x000000).WithAlpha(0.4)
	for b.Loop() {
		c.FillShadow(r, 10, 24, sh)
	}
}

func BenchmarkFillShadowMenuHole(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	r := geom.Rect{X: 300, Y: 200, W: 220, H: 280}
	sh := Hex(0x000000).WithAlpha(0.4)
	hole := r.Inset(geom.All(4))
	r.Y += 4
	for b.Loop() {
		c.FillShadowAround(r, 10, 16, sh, hole)
	}
}

func BenchmarkFillScrimRetinaWindow(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	c.Clear(window)
	scrim := Hex(0x000000).WithAlpha(0.4)
	for b.Loop() {
		c.FillRect(geom.Rect{W: float32(retinaW) / retinaScale, H: float32(retinaH) / retinaScale}, scrim)
	}
}

func photo(w, h int) *Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = byte(i * 7)
	}
	for i := 3; i < len(m.Pix); i += 4 {
		m.Pix[i] = 255
	}
	return NewImage(m)
}

func BenchmarkDrawImagePhoto(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	img := photo(2400, 1600)
	r := geom.Rect{X: 40, Y: 40, W: 600, H: 400}
	c.DrawImage(img, r, 0)
	for b.Loop() {
		c.DrawImage(img, r, 0)
	}
}

func BenchmarkDrawImageRounded(b *testing.B) {
	c := NewCanvas(retinaW, retinaH, retinaScale)
	img := photo(256, 256)
	r := geom.Rect{X: 40, Y: 40, W: 48, H: 48}
	c.DrawImageCover(img, r, 24)
	for b.Loop() {
		c.DrawImageCover(img, r, 24)
	}
}

func BenchmarkResamplePhoto(b *testing.B) {
	img := photo(2400, 1600)
	for b.Loop() {
		resample(img.pix, img.w, img.h, 1200, 800)
	}
}

func BenchmarkResampleIcon(b *testing.B) {
	img := photo(256, 256)
	for b.Loop() {
		resample(img.pix, img.w, img.h, 96, 96)
	}
}
