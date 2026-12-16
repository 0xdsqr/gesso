package gfx

import (
	"math"
	"runtime"
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

func alphaRow(c *Canvas, y int) []uint8 {
	out := make([]uint8, c.Width)
	for x := range out {
		out[x] = px(c, x, y)[3]
	}
	return out
}

// A vertex far off the canvas used to send the rasterizer walking every row
// out to it, slowly and with float drift, or overflow its int conversions.
func TestFarOffCanvasPath(t *testing.T) {
	for _, far := range []float32{-1e3, -1e6, -1e9, -1e20, -1e30, -math.MaxFloat32} {
		c := NewCanvas(32, 32, 1)
		var p Path
		p.MoveTo(0, far)
		p.LineTo(20, 20)
		p.LineTo(0, 20)
		p.Close()
		c.FillPath(&p, white)
		row := alphaRow(c, 5)
		for x := range 19 {
			if row[x] != 255 {
				t.Errorf("vertex at y=%g: pixel %d of row 5 has alpha %d, want 255: %v", far, x, row[x], row)
				break
			}
		}
		for x := 21; x < 32; x++ {
			if row[x] != 0 {
				t.Errorf("vertex at y=%g: pixel %d of row 5 painted: %v", far, x, row)
				break
			}
		}
	}
	// A stroke along a line reaching far off the canvas.
	c := NewCanvas(20, 20, 1)
	var p Path
	p.MoveTo(-1e9, 10)
	p.LineTo(1e9, 10)
	c.StrokePath(&p, 2, white)
	if px(c, 0, 9)[3] != 255 || px(c, 19, 10)[3] != 255 || px(c, 10, 5)[3] != 0 {
		t.Errorf("far stroke: %v %v %v", px(c, 0, 9), px(c, 19, 10), px(c, 10, 5))
	}
}

func TestNonFiniteGeometry(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	painted := func(c *Canvas) int {
		n := 0
		for i := 3; i < len(c.Pix); i += 4 {
			if c.Pix[i] != 0 {
				n++
			}
		}
		return n
	}
	for _, v := range []float32{nan, inf, -inf} {
		c := NewCanvas(16, 16, 2)
		var p Path
		p.MoveTo(1, 1)
		p.LineTo(v, 5)
		p.LineTo(10, 7)
		p.Close()
		c.FillPath(&p, white)
		c.FillPathLinear(&p, geom.Point{}, geom.Point{X: v, Y: v}, white, red)
		p.EvenOdd = true
		c.FillPath(&p, white)
		if n := painted(c); n != 0 {
			t.Errorf("a subpath through %v painted %d pixels", v, n)
		}
		c.StrokePath(&p, 2, white)
		c.StrokePath(&p, v, white)
		c.FillRoundRect(geom.Rect{X: 1, Y: 1, W: 4, H: 4}, v, white)
		c.FillShadow(geom.Rect{X: 1, Y: 1, W: 4, H: 4}, 2, v, white)
		c.FillShadowAround(geom.Rect{X: 1, Y: 1, W: 4, H: 4}, 2, 2, white, geom.Rect{X: v, W: v, H: 2})
		c.DrawImage(NewImage(c.Image()), geom.Rect{X: v, W: 4, H: 4}, v)
	}

	c := NewCanvas(10, 4, 1)
	c.FillRect(geom.Rect{W: inf, H: inf}, white)
	if painted(c) != 40 {
		t.Errorf("an infinite rect painted %d of 40 pixels", painted(c))
	}
	c = NewCanvas(10, 4, 1)
	c.FillRect(geom.Rect{X: nan, W: 5, H: 4}, white)
	c.FillRect(geom.Rect{W: nan, H: 4}, white)
	if painted(c) != 0 {
		t.Error("a rect with a NaN painted")
	}
	c.PushClip(geom.Rect{X: nan, Y: 0, W: 5, H: 4})
	if cr := c.ClipRect(); !cr.Empty() {
		t.Errorf("clip after a NaN rect = %+v, want empty", cr)
	}
	c.FillRect(geom.Rect{W: 10, H: 4}, white)
	c.PopClip()
	if painted(c) != 0 {
		t.Error("drew through a NaN clip")
	}
}

// Rect edges far off the canvas lost precision in float32 arithmetic.
func TestFarRectEdges(t *testing.T) {
	for _, x := range []float32{-1e4, -1e6, -1e7} {
		c := NewCanvas(20, 4, 1)
		c.FillRect(geom.Rect{X: x, Y: -1e7, W: -x + 10, H: 2e7}, white)
		c.FillRoundRect(geom.Rect{X: x, Y: 2, W: -x + 10, H: 1e7}, 3, white)
		if row := alphaRow(c, 1); row[9] != 255 || row[10] != 0 {
			t.Errorf("FillRect from x=%g: right edge not at 10: %v", x, row)
		}
		c = NewCanvas(20, 4, 1)
		c.FillShadow(geom.Rect{X: x, Y: -10, W: -x + 10, H: 24}, 0, 2, white)
		if row := alphaRow(c, 1); row[8] != 255 || row[9] < 150 || row[9] > 240 || row[10] == 0 || row[10] > 100 || row[12] != 0 {
			t.Errorf("FillShadow from x=%g: edge not centred on 10: %v", x, row)
		}
	}
}

func TestEvenOdd(t *testing.T) {
	// Two squares wound the same way: nonzero fills both, even-odd cuts the
	// inner one out.
	var rings Path
	for _, r := range []geom.Rect{{X: 2, Y: 2, W: 16, H: 16}, {X: 6, Y: 6, W: 8, H: 8}} {
		rings.MoveTo(r.X, r.Y)
		rings.LineTo(r.MaxX(), r.Y)
		rings.LineTo(r.MaxX(), r.MaxY())
		rings.LineTo(r.X, r.MaxY())
		rings.Close()
	}
	// A pentagram crosses itself, so its centre is enclosed twice.
	var star Path
	for i := range 5 {
		a := -math.Pi/2 + float64(i)*4*math.Pi/5
		x, y := float32(10+9*math.Cos(a)), float32(10+9*math.Sin(a))
		if i == 0 {
			star.MoveTo(x, y)
		} else {
			star.LineTo(x, y)
		}
	}
	star.Close()
	for _, c := range []struct {
		name string
		p    *Path
		in   [2]int
	}{{"rings", &rings, [2]int{4, 10}}, {"star", &star, [2]int{10, 3}}} {
		for _, eo := range []bool{false, true} {
			cv := NewCanvas(20, 20, 1)
			c.p.EvenOdd = eo
			cv.FillPath(c.p, white)
			centre, filled, outside := px(cv, 10, 10)[3], px(cv, c.in[0], c.in[1])[3], px(cv, 0, 19)[3]
			if filled < 200 || outside != 0 || (centre == 0) != eo || !eo && centre != 255 {
				t.Errorf("%s, even-odd %v: centre %d, filled part %d, outside %d", c.name, eo, centre, filled, outside)
			}
		}
	}
	// Even-odd and nonzero agree on a simple shape, edges included.
	a, b := NewCanvas(24, 24, 2), NewCanvas(24, 24, 2)
	var circle Path
	circle.Circle(6, 6, 4.3)
	a.FillPath(&circle, white)
	circle.EvenOdd = true
	b.FillPath(&circle, white)
	for i := 3; i < len(a.Pix); i += 4 {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d < -2 || d > 2 {
			t.Fatalf("even-odd circle differs from nonzero by %d at pixel %d", d, i/4)
		}
	}
}

func TestArcHugeSweep(t *testing.T) {
	for _, a1 := range []float32{1e30, -1e30, float32(math.Inf(1)), float32(math.NaN()), 7 * math.Pi} {
		var p Path
		p.Arc(10, 10, 5, 0, a1)
		n := 0
		for _, s := range p.subs {
			n += len(s.pts)
		}
		if n > 200 {
			t.Errorf("Arc to %g made %d points", a1, n)
		}
	}
	// Seven half turns fill like three: the same circle, same parity.
	var p, q Path
	p.Arc(10, 10, 5, 0, 7*math.Pi)
	q.Arc(10, 10, 5, 0, 3*math.Pi)
	if len(p.subs[0].pts) == 0 || len(q.subs[0].pts) == 0 {
		t.Fatal("no arc drawn")
	}
}

// An image drawn far larger than the canvas used to be scaled in full: 8000
// by 8000 pixels for an 8 by 8 image, to show 100 by 100 of them.
func TestHugeImageScalesOnlyWhatShows(t *testing.T) {
	src := NewCanvas(8, 8, 1)
	for y := range 8 {
		for x := range 8 {
			o := y*src.Stride + x*4
			src.Pix[o], src.Pix[o+1], src.Pix[o+2], src.Pix[o+3] = uint8(x*30), uint8(y*30), 128, 255
		}
	}
	img := NewImage(src.Image())
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	c := NewCanvas(100, 100, 2)
	r := geom.Rect{X: -1500, Y: -1700, W: 4000, H: 4000}
	c.DrawImage(img, r, 300)
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 4<<20 {
		t.Errorf("drawing allocated %d bytes", n)
	}
	// The same image drawn by a canvas big enough to scale all of it.
	big := NewCanvas(400, 400, 0.05)
	big.DrawImage(img, geom.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, 300)
	small := NewCanvas(100, 100, 0.05)
	small.PushClip(geom.Rect{W: 2000, H: 2000})
	small.DrawImage(NewImage(src.Image()), r, 300)
	for y := range 100 {
		for x := range 100 {
			if px(small, x, y) != px(big, x, y) {
				t.Fatalf("pixel %d,%d: %v scaling what shows, %v scaling all", x, y, px(small, x, y), px(big, x, y))
			}
		}
	}
	// Far off, with rounded corners in view.
	c = NewCanvas(40, 40, 1)
	c.Clear(red)
	c.DrawImage(img, geom.Rect{X: -1e7 + 30, Y: -1e7 + 30, W: 1e7, H: 1e7}, 20)
	// The image covers up to (30, 30), its corner there rounded away.
	if px(c, 35, 35) != [4]uint8{255, 0, 0, 255} || px(c, 29, 0)[2] != 128 || px(c, 29, 29)[2] == 128 {
		t.Errorf("far image: inside %v, corner %v, outside %v", px(c, 29, 0), px(c, 29, 29), px(c, 35, 35))
	}
}
