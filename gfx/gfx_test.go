package gfx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

var (
	white = Hex(0xffffff)
	red   = Hex(0xff0000)
	blue  = Hex(0x0000ff)
)

func px(c *Canvas, x, y int) [4]uint8 {
	o := y*c.Stride + x*4
	return [4]uint8{c.Pix[o], c.Pix[o+1], c.Pix[o+2], c.Pix[o+3]}
}

func TestColor(t *testing.T) {
	if got := Hex(0x123456); got != (Color{0x12, 0x34, 0x56, 0xff}) {
		t.Errorf("Hex = %v", got)
	}
	if got := red.WithAlpha(0.5).A; got != 128 {
		t.Errorf("WithAlpha(0.5).A = %d, want 128", got)
	}
	if red.WithAlpha(2).A != 255 || red.WithAlpha(-1).A != 0 {
		t.Error("WithAlpha does not clamp")
	}
	if got := Lerp(Color{0, 0, 0, 0}, Color{200, 100, 50, 255}, 0.5); got != (Color{100, 50, 25, 128}) {
		t.Errorf("Lerp = %v", got)
	}
}

func TestCanvasSize(t *testing.T) {
	c := NewCanvas(200, 100, 2)
	if c.Size() != (geom.Size{W: 100, H: 50}) || c.Stride != 800 || len(c.Pix) != 200*100*4 {
		t.Fatalf("canvas = %vx%v stride %v len %v", c.Width, c.Height, c.Stride, len(c.Pix))
	}
	c.Resize(10, 0, 1)
	if c.Width != 10 || c.Height != 1 {
		t.Errorf("Resize to zero height gave %dx%d, want 10x1", c.Width, c.Height)
	}
}

func TestClearAndFillRect(t *testing.T) {
	c := NewCanvas(20, 20, 2)
	c.Clear(white)
	if px(c, 19, 19) != [4]uint8{255, 255, 255, 255} {
		t.Fatalf("Clear left %v", px(c, 19, 19))
	}
	c.FillRect(geom.Rect{X: 2, Y: 2, W: 4, H: 4}, red)
	if got := px(c, 8, 8); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("inside fill = %v", got)
	}
	if got := px(c, 2, 2); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("outside fill = %v", got)
	}
	c.FillRect(geom.Rect{X: 0, Y: 0, W: 10, H: 10}, blue.WithAlpha(0.5))
	if got := px(c, 1, 1); got[0] < 126 || got[0] > 129 || got[2] != 255 || got[3] != 255 {
		t.Errorf("half blue over white = %v, want about {127 127 255 255}", got)
	}
}

func TestPremultiplied(t *testing.T) {
	c := NewCanvas(4, 4, 1)
	c.Clear(Color{})
	c.FillRect(geom.Rect{W: 4, H: 4}, red.WithAlpha(0.5))
	got := px(c, 1, 1)
	if got[3] != 128 || got[0] != 128 {
		t.Errorf("half red on transparent = %v, want premultiplied {128 0 0 128}", got)
	}
}

func TestClip(t *testing.T) {
	c := NewCanvas(10, 10, 1)
	c.Clear(white)
	c.PushClip(geom.Rect{X: 0, Y: 0, W: 5, H: 10})
	if c.ClipRect() != (geom.Rect{W: 5, H: 10}) {
		t.Errorf("ClipRect = %v", c.ClipRect())
	}
	c.PushClip(geom.Rect{X: 3, Y: 0, W: 10, H: 10})
	c.FillRect(geom.Rect{W: 10, H: 10}, red)
	c.PopClip()
	c.PopClip()
	if px(c, 4, 4)[1] != 0 || px(c, 2, 4)[1] != 255 || px(c, 6, 4)[1] != 255 {
		t.Errorf("nested clip: x=2 %v x=4 %v x=6 %v", px(c, 2, 4), px(c, 4, 4), px(c, 6, 4))
	}
	if c.ClipRect() != (geom.Rect{W: 10, H: 10}) {
		t.Errorf("clip not restored: %v", c.ClipRect())
	}
}

func TestRoundRect(t *testing.T) {
	c := NewCanvas(40, 40, 1)
	c.Clear(Color{})
	c.FillRoundRect(geom.Rect{W: 40, H: 40}, 12, red)
	if px(c, 0, 0)[3] != 0 {
		t.Errorf("corner painted: %v", px(c, 0, 0))
	}
	if px(c, 20, 20)[3] != 255 || px(c, 20, 0)[3] != 255 {
		t.Errorf("centre or edge unpainted: %v %v", px(c, 20, 20), px(c, 20, 0))
	}

	c.Clear(Color{})
	c.StrokeRoundRect(geom.Rect{W: 40, H: 40}, 4, 2, red)
	if px(c, 20, 0)[3] != 255 || px(c, 20, 1)[3] != 255 {
		t.Errorf("stroke edge = %v %v", px(c, 20, 0), px(c, 20, 1))
	}
	if px(c, 20, 3)[3] != 0 || px(c, 20, 20)[3] != 0 {
		t.Errorf("stroke filled the inside: %v %v", px(c, 20, 3), px(c, 20, 20))
	}
}

func TestPaths(t *testing.T) {
	c := NewCanvas(20, 20, 1)
	c.Clear(Color{})
	var p Path
	p.MoveTo(0, 0)
	p.LineTo(20, 0)
	p.LineTo(0, 20)
	p.Close()
	c.FillPath(&p, red)
	if px(c, 3, 3)[3] != 255 || px(c, 17, 17)[3] != 0 {
		t.Errorf("triangle: inside %v outside %v", px(c, 3, 3), px(c, 17, 17))
	}

	c.Clear(Color{})
	var circle Path
	circle.Circle(10, 10, 5)
	c.FillPathLinear(&circle, geom.Point{X: 5}, geom.Point{X: 15}, red, blue)
	l, r := px(c, 6, 10), px(c, 14, 10)
	if l[0] <= l[2] || r[2] <= r[0] {
		t.Errorf("gradient: left %v right %v", l, r)
	}
	if px(c, 1, 1)[3] != 0 {
		t.Error("gradient painted outside the circle")
	}

	c.Clear(Color{})
	var line Path
	line.MoveTo(2, 10)
	line.LineTo(18, 10)
	c.StrokePath(&line, 2, red)
	if px(c, 10, 9)[3] == 0 || px(c, 10, 14)[3] != 0 {
		t.Errorf("stroke: on %v off %v", px(c, 10, 9), px(c, 10, 14))
	}
}

func TestShadow(t *testing.T) {
	c := NewCanvas(60, 60, 1)
	c.Clear(Color{})
	r := geom.Rect{X: 20, Y: 20, W: 20, H: 20}
	c.FillShadow(r, 4, 10, Hex(0x000000))
	in, edge, far := px(c, 30, 30)[3], px(c, 18, 30)[3], px(c, 2, 30)[3]
	if !(in > edge && edge > far) || far != 0 {
		t.Errorf("shadow alpha inside %d, near edge %d, far %d", in, edge, far)
	}
	c.Clear(Color{})
	c.FillShadowAround(r, 4, 10, Hex(0x000000), r)
	if px(c, 30, 30)[3] != 0 || px(c, 18, 30)[3] == 0 {
		t.Errorf("hole: inside %v edge %v", px(c, 30, 30), px(c, 18, 30))
	}
}

func TestBlendMask(t *testing.T) {
	c := NewCanvas(4, 4, 1)
	c.Clear(white)
	mask := []byte{255, 128, 0, 0}
	c.BlendMask(mask, 2, 2, 2, 1, 1, red)
	if got := px(c, 1, 1); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("full coverage = %v", got)
	}
	if got := px(c, 2, 1); got[1] < 125 || got[1] > 129 {
		t.Errorf("half coverage = %v", got)
	}
	if got := px(c, 1, 2); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("zero coverage = %v", got)
	}
}

func TestImages(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		for y := range 2 {
			col := color.RGBA{255, 0, 0, 255}
			if x >= 2 {
				col = color.RGBA{0, 0, 255, 255}
			}
			src.Set(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	img, err := DecodeImage(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := img.Size(); w != 4 || h != 2 {
		t.Fatalf("Size = %d, %d", w, h)
	}

	c := NewCanvas(8, 8, 1)
	c.Clear(white)
	c.DrawImage(img, geom.Rect{W: 8, H: 8}, 0)
	if l, r := px(c, 1, 4), px(c, 6, 4); l[0] != 255 || l[2] != 0 || r[2] != 255 || r[0] != 0 {
		t.Errorf("stretched: left %v right %v", l, r)
	}

	c.Clear(white)
	c.DrawImageCover(img, geom.Rect{W: 8, H: 8}, 0)
	if l, r := px(c, 1, 4), px(c, 6, 4); l[0] != 255 || r[2] != 255 {
		t.Errorf("cover: left %v right %v", l, r)
	}

	c.Clear(white)
	c.DrawImage(img, geom.Rect{W: 8, H: 8}, 4)
	if px(c, 0, 0) != [4]uint8{255, 255, 255, 255} {
		t.Errorf("rounded corner drawn: %v", px(c, 0, 0))
	}

	c.DrawImage(nil, geom.Rect{W: 8, H: 8}, 0)

	if _, err := DecodeImage(bytes.NewReader([]byte("not an image"))); err == nil {
		t.Error("decoding garbage succeeded")
	}
}

func TestImageView(t *testing.T) {
	c := NewCanvas(3, 2, 1)
	im := c.Image()
	if im.Bounds() != image.Rect(0, 0, 3, 2) || &im.Pix[0] != &c.Pix[0] {
		t.Error("Image does not share the canvas pixels")
	}
}
