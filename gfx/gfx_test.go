package gfx

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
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

// Strokes cover what geometry says they should: the ring of a circle and the
// band around a corner, whichever way they turn.
func TestStrokeShape(t *testing.T) {
	const size = 120
	coverage := func(draw func(p *Path), width float32) []float64 {
		c := NewCanvas(size, size, 1)
		var p Path
		draw(&p)
		c.StrokePath(&p, width, Color{A: 255})
		out := make([]float64, size*size)
		for i := range out {
			out[i] = float64(c.Pix[i*4+3]) / 255
		}
		return out
	}
	check := func(name string, got []float64, inside func(x, y float64) bool) {
		t.Helper()
		const n = 8
		for i, g := range got {
			hits := 0
			for k := range n * n {
				if inside(float64(i%size)+(float64(k%n)+0.5)/n, float64(i/size)+(float64(k/n)+0.5)/n) {
					hits++
				}
			}
			if want := float64(hits) / (n * n); math.Abs(g-want) > 0.15 {
				t.Errorf("%s: pixel (%d, %d) is %.2f covered, want %.2f", name, i%size, i/size, g, want)
				return
			}
		}
	}
	for _, w := range []float64{2, 5, 24} {
		ring := func(x, y float64) bool { return math.Abs(math.Hypot(x-60, y-60)-40) < w/2 }
		check("circle", coverage(func(p *Path) { p.Circle(60, 60, 40) }, float32(w)), ring)
		check("circle the other way", coverage(func(p *Path) {
			p.MoveTo(100, 60)
			p.Arc(60, 60, 40, 2*math.Pi, 0)
			p.Close()
		}, float32(w)), ring)

		near := func(x, y float64, pts ...[2]float64) bool {
			for i := 1; i < len(pts); i++ {
				a, b := pts[i-1], pts[i]
				dx, dy := b[0]-a[0], b[1]-a[1]
				u := min(max(((x-a[0])*dx+(y-a[1])*dy)/(dx*dx+dy*dy), 0), 1)
				if math.Hypot(x-a[0]-u*dx, y-a[1]-u*dy) < w/2 {
					return true
				}
			}
			return false
		}
		tri := [][2]float64{{20, 25}, {100, 40}, {45, 100}, {20, 25}}
		check("triangle", coverage(func(p *Path) {
			for i, q := range tri[:3] {
				if i == 0 {
					p.MoveTo(float32(q[0]), float32(q[1]))
				} else {
					p.LineTo(float32(q[0]), float32(q[1]))
				}
			}
			p.Close()
			// What follows a closed outline is not disturbed by it.
			p.MoveTo(100, 80)
			p.LineTo(100, 104)
		}, float32(w)), func(x, y float64) bool {
			return near(x, y, tri...) || near(x, y, [2]float64{100, 80}, [2]float64{100, 104})
		})
		bend := [][2]float64{{20, 60}, {50, 60}, {80, 57}, {100, 20}}
		check("bend", coverage(func(p *Path) {
			p.MoveTo(20, 60)
			p.LineTo(50, 60)
			p.LineTo(50, 60)
			p.LineTo(80, 57)
			p.LineTo(100, 20)
		}, float32(w)), func(x, y float64) bool { return near(x, y, bend...) })
	}
	dot := coverage(func(p *Path) { p.MoveTo(60, 60) }, 10)
	check("dot", dot, func(x, y float64) bool { return math.Hypot(x-60, y-60) < 5 })
}

// TestStrokeAnything strokes lines of every kind, many of them wider than
// they are long, and checks that a pixel is painted if it is within half the
// width of the line and not if it is further off.
func TestStrokeAnything(t *testing.T) {
	const size = 100
	check := func(name string, width float32, closed bool, pts ...geom.Point) {
		t.Helper()
		var p Path
		p.MoveTo(pts[0].X, pts[0].Y)
		for _, q := range pts[1:] {
			p.LineTo(q.X, q.Y)
		}
		if closed {
			p.Close()
			pts = append(pts, pts[0])
		}
		c := NewCanvas(size, size, 1)
		c.StrokePath(&p, width, Color{A: 255})
		for i := range size * size {
			x, y := float64(i%size)+0.5, float64(i/size)+0.5
			d := math.Inf(1)
			for k := 1; k < len(pts); k++ {
				ax, ay := float64(pts[k-1].X), float64(pts[k-1].Y)
				dx, dy := float64(pts[k].X)-ax, float64(pts[k].Y)-ay
				u := min(max(((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy), 0), 1)
				d = min(d, math.Hypot(x-ax-u*dx, y-ay-u*dy))
			}
			a, hw := c.Pix[4*i+3], float64(width)/2
			if d < hw-1 && a < 250 || d > hw+1 && a > 5 {
				t.Errorf("%s: pixel (%v, %v), %.1f from a line %v wide, has alpha %d", name, x, y, d, width, a)
				return
			}
		}
	}
	at := func(x, y float32) geom.Point { return geom.Point{X: x, Y: y} }
	for i := range 36 {
		s, c := math.Sincos(float64(i) * math.Pi / 18)
		end := at(50+25*float32(c), 50+25*float32(s))
		check(fmt.Sprint("there and back at ", 10*i), 20, false, at(50, 50), end, at(50, 50))
		check(fmt.Sprint("closed line at ", 10*i), 20, true, at(50, 50), end)
	}
	for _, w := range []float32{2, 9, 14, 18, 40} {
		check("small square", w, true, at(45, 45), at(55, 45), at(55, 55), at(45, 55))
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	for i := range 600 {
		pts := make([]geom.Point, 3+rnd.IntN(4))
		for k := range pts {
			pts[k] = at(25+50*rnd.Float32(), 25+50*rnd.Float32())
		}
		check(fmt.Sprint("random line ", i), 2+20*rnd.Float32(), i%2 == 0, pts...)
	}
}

func TestStrokeVeryWide(t *testing.T) {
	for _, w := range []float32{1e5, 1e13, 1e18, 1e30} {
		c := NewCanvas(20, 20, 1)
		var p Path
		p.MoveTo(5, 5)
		p.LineTo(15, 5)
		p.LineTo(10, 15)
		p.Close()
		c.StrokePath(&p, w, Color{A: 255})
		if c.Pix[3] != 255 || c.Pix[len(c.Pix)-1] != 255 {
			t.Errorf("a stroke %g wide leaves corners of alpha %d and %d", w, c.Pix[3], c.Pix[len(c.Pix)-1])
		}
	}
}
