package ui

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// TestBitmapRepaintsOnlyChanges streams small changes to a bitmap shown twice,
// under a label, and checks that each frame repaints little and looks as if
// everything had been repainted.
func TestBitmapRepaintsOnlyChanges(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	b := gfx.NewBitmap(640, 400, gfx.OrderBGRA)
	other := false
	view := func(cx *Ctx) *Node {
		second := Bitmap(b, Cover).W(50).H(70).Pad(geom.All(3))
		if other {
			second = nil
		}
		return Row(Stack(Bitmap(b, Contain), Label("over", body(), white)).Grow(1), second).Align(Start)
	}
	a := NewRoot(view)
	c := gfx.NewCanvas(600, 300, 2)
	a.Draw(c)
	for i := range 60 {
		p := image.Pt(r.IntN(600), r.IntN(380))
		part := image.Rectangle{p, p.Add(image.Pt(1+r.IntN(30), 1+r.IntN(15)))}
		src := make([]byte, part.Dx()*part.Dy()*4)
		for i := range src {
			src[i] = byte(r.Uint32())
		}
		b.Set(part, src, part.Dx()*4)
		other = i%7 == 6
		a.Draw(c)
		if other || i%7 == 0 {
			continue // the layout changed too
		}
		painted := float32(0)
		for _, d := range a.dmg.rects {
			painted += area(d)
		}
		if painted > 2000 {
			t.Fatalf("frame %d repainted %v square points: %v", i, painted, a.dmg.rects)
		}
		got := bytes.Clone(c.Pix)
		a.RepaintAll()
		a.Draw(c)
		if !bytes.Equal(got, c.Pix) {
			t.Fatalf("frame %d: the repaint missed something of %v", i, part)
		}
	}
	a.Draw(c)
	if !c.Damage.Empty() {
		t.Errorf("nothing changed but %v was repainted", c.Damage)
	}
}

func TestBitmapResizeRepaints(t *testing.T) {
	b := gfx.NewBitmap(100, 100, gfx.OrderRGBA)
	a := newApp(100, 100, func(*Ctx) *Node { return Col(Bitmap(b, Contain).Grow(1)) })
	b.Resize(100, 50)
	if n := stale(a); n > 0 {
		t.Errorf("%d bytes were left from before", n)
	}
}

func TestFitRect(t *testing.T) {
	box := geom.Rect{X: 10, Y: 10, W: 100, H: 50}
	for f, want := range map[Fit]geom.Rect{
		Contain: {X: 35, Y: 10, W: 50, H: 50},
		Cover:   {X: 10, Y: -15, W: 100, H: 100},
		Fill:    box,
	} {
		if got := f.Rect(box, 20, 20); got != want {
			t.Errorf("fit %d: %v, want %v", f, got, want)
		}
	}
}

func BenchmarkBitmapSmallChange(b *testing.B) {
	m := gfx.NewBitmap(5120, 2880, gfx.OrderBGRA)
	r := NewRoot(func(*Ctx) *Node { return Col(Bitmap(m, Contain).Grow(1)) })
	c := gfx.NewCanvas(3000, 1700, 2)
	part, src := image.Rect(700, 500, 860, 540), make([]byte, 160*40*4)
	r.Draw(c)
	b.ReportAllocs()
	for b.Loop() {
		m.Set(part, src, 160*4)
		r.Draw(c)
	}
}
