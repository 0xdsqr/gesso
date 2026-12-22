package gfx

import (
	"bytes"
	"image"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

func randomBitmap(r *rand.Rand, w, h int, order PixelOrder) *Bitmap {
	b := NewBitmap(w, h, order)
	pix := b.Lock()
	for i := range pix {
		pix[i] = byte(r.Uint32())
	}
	b.Changed(image.Rect(0, 0, w, h))
	b.Unlock()
	return b
}

func pixelAt(c *Canvas, x, y int) [4]byte { return [4]byte(c.Pix[y*c.Stride+x*4:]) }

func TestBitmapCopiesAtItsOwnSize(t *testing.T) {
	for _, order := range []PixelOrder{OrderRGBA, OrderBGRA} {
		b := NewBitmap(3, 1, order)
		b.Set(image.Rect(0, 0, 3, 1), []byte{1, 2, 3, 0, 4, 5, 6, 0, 7, 8, 9, 0}, 12)
		c := NewCanvas(3, 1, 1)
		c.DrawBitmap(b, geom.Rect{W: 3, H: 1})
		want := []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255}
		if order == OrderBGRA {
			want = []byte{3, 2, 1, 255, 6, 5, 4, 255, 9, 8, 7, 255}
		}
		if !bytes.Equal(c.Pix, want) {
			t.Errorf("order %d drew %v, want %v", order, c.Pix, want)
		}
	}
}

// TestBitmapAverages checks shrinking against a plain average over the area
// each pixel stands for.
func TestBitmapAverages(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		sw, sh := 1+r.IntN(60), 1+r.IntN(60)
		dw, dh := 1+r.IntN(sw), 1+r.IntN(sh)
		b := randomBitmap(r, sw, sh, OrderBGRA)
		c := NewCanvas(dw, dh, 1)
		c.DrawBitmap(b, geom.Rect{W: float32(dw), H: float32(dh)})
		kx, ky := float64(sw)/float64(dw), float64(sh)/float64(dh)
		overlap := func(j, i int, k float64) float64 {
			return max(min(float64(j+1), float64(i+1)*k)-max(float64(j), float64(i)*k), 0)
		}
		for y := range dh {
			for x := range dw {
				var want [3]float64
				for sy := range sh {
					for sx := range sw {
						w := overlap(sy, y, ky) * overlap(sx, x, kx) / (kx * ky)
						for k := range want {
							want[k] += w * float64(b.pix[(sy*sw+sx)*4+2-k])
						}
					}
				}
				got := pixelAt(c, x, y)
				for k := range want {
					if math.Abs(want[k]-float64(got[k])) > 3 {
						t.Fatalf("%dx%d to %dx%d at %d,%d: %v, want %v", sw, sh, dw, dh, x, y, got, want)
					}
				}
				if got[3] != 255 {
					t.Fatalf("alpha %d", got[3])
				}
			}
		}
	}
}

func TestBitmapFlatStaysFlat(t *testing.T) {
	b := NewBitmap(97, 61, OrderRGBA)
	pix := b.Lock()
	for i := range pix {
		pix[i] = []byte{255, 128, 1, 9}[i%4]
	}
	b.Unlock()
	for _, size := range []int{1, 7, 30, 61, 100, 211} {
		c := NewCanvas(size, size, 1)
		c.DrawBitmap(b, geom.Rect{W: float32(size), H: float32(size)})
		for i := 0; i < len(c.Pix); i += 4 {
			if [4]byte(c.Pix[i:]) != [4]byte{255, 128, 1, 255} {
				t.Fatalf("at size %d: %v", size, c.Pix[i:i+4])
			}
		}
	}
}

// TestBitmapPartialDraw changes part of a bitmap and draws only what Covers
// says that affects, which must give the same picture as drawing it all.
func TestBitmapPartialDraw(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 400 {
		w, h := 1+r.IntN(120), 1+r.IntN(120)
		b := randomBitmap(r, w, h, PixelOrder(r.IntN(2)))
		scale := float32(1 + r.IntN(2))
		c, full := NewCanvas(150, 130, scale), NewCanvas(150, 130, scale)
		at := geom.Rect{X: r.Float32()*40 - 20, Y: r.Float32()*40 - 20, W: 1 + r.Float32()*200, H: 1 + r.Float32()*200}
		switch i % 4 {
		case 0:
			at.W, at.H = float32(w)/scale, float32(h)/scale
		case 1:
			at.W, at.H = float32(w)/2/scale, float32(h)/2/scale
		}
		c.DrawBitmap(b, at)
		_, seen := b.ChangedSince(0, nil)
		for range 1 + r.IntN(3) {
			p := image.Pt(r.IntN(w), r.IntN(h))
			part := image.Rectangle{p, p.Add(image.Pt(1+r.IntN(20), 1+r.IntN(20)))}
			src := make([]byte, part.Dx()*part.Dy()*4)
			for i := range src {
				src[i] = byte(r.Uint32())
			}
			b.Set(part, src, part.Dx()*4)
		}
		changed, _ := b.ChangedSince(seen, nil)
		for _, part := range changed {
			c.PushClip(Covers(w, h, part, at, scale))
			c.DrawBitmap(b, at)
			c.PopClip()
		}
		full.DrawBitmap(b, at)
		if !bytes.Equal(c.Pix, full.Pix) {
			t.Fatalf("case %d: %dx%d at %v scale %v: drawing %v is not enough", i, w, h, at, scale, changed)
		}
	}
}

// TestBitmapDrawsInParallel draws enough to use every core and compares with
// drawing a row at a time.
func TestBitmapDrawsInParallel(t *testing.T) {
	b := randomBitmap(rand.New(rand.NewPCG(5, 6)), 1500, 1100, OrderBGRA)
	for _, size := range []geom.Rect{{W: 1500, H: 1100}, {W: 750, H: 550}, {W: 1201, H: 907}} {
		c, rows := NewCanvas(1500, 1100, 1), NewCanvas(1500, 1100, 1)
		c.DrawBitmap(b, size)
		for y := range 1100 {
			rows.PushClip(geom.Rect{Y: float32(y), W: 1500, H: 1})
			rows.DrawBitmap(b, size)
			rows.PopClip()
		}
		if !bytes.Equal(c.Pix, rows.Pix) {
			t.Errorf("drawn at %v, bands differ from rows", size)
		}
	}
}

func TestBitmapChangeLog(t *testing.T) {
	b := NewBitmap(1000, 1000, OrderRGBA)
	_, start := b.ChangedSince(0, nil)
	b.Lock()
	for i := range 500 {
		b.Changed(image.Rect(i*2, i, i*2+1, i+1))
	}
	b.Unlock()
	got, now := b.ChangedSince(start, nil)
	if len(got) == 0 || len(got) > maxBitmapLog {
		t.Fatalf("%d changes", len(got))
	}
	for i := range 500 {
		found := false
		for _, r := range got {
			found = found || image.Rect(i*2, i, i*2+1, i+1).In(r)
		}
		if !found {
			t.Fatalf("change %d was lost", i)
		}
	}
	if got, _ := b.ChangedSince(now, nil); len(got) != 0 {
		t.Errorf("nothing changed, but got %v", got)
	}
}

func TestBitmapOddSizes(t *testing.T) {
	c := NewCanvas(10, 10, 1)
	c.DrawBitmap(nil, geom.Rect{W: 5, H: 5})
	c.DrawBitmap(NewBitmap(0, 5, OrderRGBA), geom.Rect{W: 5, H: 5})
	b := NewBitmap(3000, 2, OrderRGBA)
	c.DrawBitmap(b, geom.Rect{W: 1, H: 1}) // weights of less than 1 in 256
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for _, r := range []geom.Rect{{W: 1e9, H: 1e9}, {X: -1e12, W: 2e12, H: 3}, {W: nan, H: 1}, {X: inf, W: 1, H: 1}, {W: inf, H: inf}, {W: -4, H: 4}} {
		c.DrawBitmap(b, r)
		Covers(3000, 2, image.Rect(0, 0, 9, 1), r, 2)
	}
	b.Set(image.Rect(-5, -5, 5, 5), make([]byte, 400), 40)
	b.Set(image.Rect(5000, 0, 5001, 1), make([]byte, 4), 4)
}

func TestBitmapDrawAllocatesNothing(t *testing.T) {
	b := NewBitmap(2560, 1440, OrderBGRA)
	c := NewCanvas(1600, 900, 1)
	at := geom.Rect{W: 1600, H: 900}
	c.DrawBitmap(b, at)
	if n := testing.AllocsPerRun(20, func() { c.DrawBitmap(b, at) }); n > 0 {
		t.Errorf("%v allocations a frame", n)
	}
}

func benchmarkBitmap(b *testing.B, sw, sh, dw, dh int, part image.Rectangle) {
	m := NewBitmap(sw, sh, OrderBGRA)
	c := NewCanvas(dw, dh, 2)
	at := geom.Rect{W: float32(dw) / 2, H: float32(dh) / 2}
	c.DrawBitmap(m, at)
	b.ReportAllocs()
	for b.Loop() {
		c.PushClip(Covers(sw, sh, part, at, 2))
		c.DrawBitmap(m, at)
		c.PopClip()
	}
}

var smallPart = image.Rect(700, 500, 860, 540)

func BenchmarkBitmapCopyFull(b *testing.B) {
	benchmarkBitmap(b, 2560, 1440, 2560, 1440, image.Rect(0, 0, 2560, 1440))
}

func BenchmarkBitmapCopySmall(b *testing.B) {
	benchmarkBitmap(b, 2560, 1440, 2560, 1440, smallPart)
}

func BenchmarkBitmapHalveFull(b *testing.B) {
	benchmarkBitmap(b, 5120, 2880, 2560, 1440, image.Rect(0, 0, 5120, 2880))
}

func BenchmarkBitmapShrinkFull(b *testing.B) {
	benchmarkBitmap(b, 5120, 2880, 3000, 1688, image.Rect(0, 0, 5120, 2880))
}

func BenchmarkBitmapShrinkSmall(b *testing.B) {
	benchmarkBitmap(b, 5120, 2880, 3000, 1688, smallPart)
}

func BenchmarkBitmapEnlargeFull(b *testing.B) {
	benchmarkBitmap(b, 1920, 1080, 3000, 1688, image.Rect(0, 0, 1920, 1080))
}
