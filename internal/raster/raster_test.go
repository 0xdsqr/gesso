package raster

import (
	"math"
	"math/rand/v2"
	"testing"
)

type pt struct{ x, y float32 }

func polygon(z *Rasterizer, pts ...pt) {
	z.MoveTo(pts[0].x, pts[0].y)
	for _, p := range pts[1:] {
		z.LineTo(p.x, p.y)
	}
	z.Close()
}

func rect(z *Rasterizer, x0, y0, x1, y1 float32) {
	polygon(z, pt{x0, y0}, pt{x1, y0}, pt{x1, y1}, pt{x0, y1})
}

func mask(z *Rasterizer, w, h int, rule Rule) []byte {
	m := make([]byte, w*h)
	for i := range m {
		m[i] = 77 // Mask must write every pixel
	}
	z.Mask(m, rule)
	return m
}

// want compares m with the exact area of each pixel that area gives, to
// within one level.
func want(t *testing.T, name string, m []byte, w int, area func(x, y float64) float64) {
	t.Helper()
	for i, v := range m {
		if a := area(float64(i%w), float64(i/w)) * 255; math.Abs(float64(v)-a) > 1 {
			t.Errorf("%s: pixel (%d, %d) is %d, want %.1f", name, i%w, i/w, v, a)
			return
		}
	}
}

// overlap is the length [a, b] and [c, d] have in common.
func overlap(a, b, c, d float64) float64 { return max(min(b, d)-max(a, c), 0) }

func TestRectangles(t *testing.T) {
	var z Rasterizer
	for _, r := range [][4]float32{
		{2, 1, 7, 5},
		{2.25, 1.5, 7.75, 5.25},
		{3.1, 3.2, 3.4, 3.9},
		{-5, -5, 100, 100},
		{-3, 2, 4, 3},
		{9, 1, 30, 4},
		{20, 1, 30, 4},
		{-30, 1, -20, 4},
		{2, 20, 8, 30},
		{0, 0, 10, 8},
		{4, 4, 4, 6},
		{9.5, 7.5, 10.5, 8.5},
	} {
		for _, rev := range []bool{false, true} {
			z.Reset(10, 8)
			if rev {
				polygon(&z, pt{r[0], r[1]}, pt{r[0], r[3]}, pt{r[2], r[3]}, pt{r[2], r[1]})
			} else {
				rect(&z, r[0], r[1], r[2], r[3])
			}
			want(t, "rect", mask(&z, 10, 8, NonZero), 10, func(x, y float64) float64 {
				return overlap(x, x+1, float64(r[0]), float64(r[2])) * overlap(y, y+1, float64(r[1]), float64(r[3]))
			})
		}
	}
}

// A shallow triangle, whose long edge crosses many pixels in each row.
func TestSlopes(t *testing.T) {
	var z Rasterizer
	const w, h = 700, 5
	z.Reset(w, h)
	polygon(&z, pt{0, 0}, pt{w, h}, pt{0, h})
	want(t, "triangle", mask(&z, w, h, NonZero), w, func(x, y float64) float64 {
		// The area under y = x*h/w within the pixel, from midpoints fine
		// enough to be exact for a line.
		const n = 64
		a := 0.0
		for i := range n {
			edge := (x + (float64(i)+0.5)/n) * h / w
			a += min(max(y+1-edge, 0), 1) / n
		}
		return a
	})
}

func TestRules(t *testing.T) {
	var z Rasterizer
	draw := func(rule Rule) []byte {
		z.Reset(30, 30)
		rect(&z, 0, 0, 30, 30)
		rect(&z, 10, 10, 20, 20)
		return mask(&z, 30, 30, rule)
	}
	if m := draw(NonZero); m[15*30+15] != 255 || m[0] != 255 {
		t.Error("the non-zero rule left a hole")
	}
	if m := draw(EvenOdd); m[15*30+15] != 0 || m[5*30+5] != 255 || m[29*30+29] != 255 {
		t.Error("the even-odd rule did not cut a hole")
	}
	z.Reset(30, 30)
	rect(&z, 0, 0, 30, 30)
	polygon(&z, pt{10, 10}, pt{10, 20}, pt{20, 20}, pt{20, 10}) // the other way round
	if m := mask(&z, 30, 30, NonZero); m[15*30+15] != 0 {
		t.Error("an outline running the other way did not cut a hole")
	}
}

func TestCurves(t *testing.T) {
	var z Rasterizer
	const r, c = 40, 50
	k := float32(r * 0.5522847498)
	z.Reset(2*c, 2*c)
	z.MoveTo(c+r, c)
	z.CubeTo(c+r, c+k, c+k, c+r, c, c+r)
	z.CubeTo(c-k, c+r, c-r, c+k, c-r, c)
	z.CubeTo(c-r, c-k, c-k, c-r, c, c-r)
	z.CubeTo(c+k, c-r, c+r, c-k, c+r, c)
	m := mask(&z, 2*c, 2*c, NonZero)
	sum := 0.0
	for _, v := range m {
		sum += float64(v) / 255
	}
	if want := math.Pi * r * r; math.Abs(sum-want) > want/500 {
		t.Errorf("a circle covers %.1f pixels, want %.1f", sum, want)
	}
	// A parabola: under y = x²/100 from 0 to 100 lies a third of the square.
	z.Reset(100, 100)
	z.MoveTo(0, 0)
	z.QuadTo(50, 0, 100, 100)
	z.LineTo(100, 0)
	sum = 0
	for _, v := range mask2(&z, 100, 100) {
		sum += float64(v) / 255
	}
	if math.Abs(sum-10000.0/3) > 10 {
		t.Errorf("a parabola covers %.1f pixels, want %.1f", sum, 10000.0/3)
	}
}

func mask2(z *Rasterizer, w, h int) []byte { z.Close(); return mask(z, w, h, NonZero) }

// Random polygons, reaching outside the mask, agree with counting crossings
// at many points in each pixel.
func TestAgainstSampling(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	var z Rasterizer
	for round := range 60 {
		w, h := 1+rng.IntN(24), 1+rng.IntN(12)
		pts := make([]pt, 3+rng.IntN(3))
		for i := range pts {
			pts[i] = pt{rng.Float32()*float32(w)*2 - float32(w)/2, rng.Float32()*float32(h)*2 - float32(h)/2}
			if rng.IntN(3) == 0 { // land on the grid often
				pts[i].x, pts[i].y = float32(int(pts[i].x)), float32(int(pts[i].y))
			}
		}
		z.Reset(w, h)
		polygon(&z, pts...)
		m := mask(&z, w, h, NonZero)
		const n = 32
		for y := range h {
			for x := range w {
				// The rasterizer takes the size of the mean winding, which
				// differs from the covered area where windings of opposite
				// sign share a pixel, so that is what to compare with.
				total := 0
				for k := range n * n {
					px := float32(x) + (float32(k%n)+0.5)/n
					py := float32(y) + (float32(k/n)+0.5)/n
					total += winding(pts, px, py)
				}
				want := min(math.Abs(float64(total))/(n*n), 1) * 255
				if got := float64(m[y*w+x]); math.Abs(got-want) > 12 {
					t.Fatalf("round %d: %v in %dx%d: pixel (%d, %d) is %v, sampling says %.1f", round, pts, w, h, x, y, got, want)
				}
			}
		}
	}
}

func winding(pts []pt, x, y float32) int {
	n := 0
	a := pts[len(pts)-1]
	for _, b := range pts {
		if (a.y <= y) != (b.y <= y) && a.x+(y-a.y)*(b.x-a.x)/(b.y-a.y) < x {
			if a.y < b.y {
				n++
			} else {
				n--
			}
		}
		a = b
	}
	return n
}

// Reset after an unread shape, and a smaller mask after a larger one, start
// clean.
func TestReset(t *testing.T) {
	var z Rasterizer
	z.Reset(600, 20)
	rect(&z, 0, 0, 600, 20)
	z.Reset(50, 50)
	for _, v := range mask(&z, 50, 50, NonZero) {
		if v != 0 {
			t.Fatal("a shape survived Reset")
		}
	}
	z.Reset(0, 0)
	rect(&z, 0, 0, 5, 5)
	z.Mask(nil, NonZero)
}

func TestNotFinite(t *testing.T) {
	inf, nan := float32(math.Inf(1)), float32(math.NaN())
	var z Rasterizer
	for _, v := range []float32{inf, -inf, nan, 1e30, -1e30, math.MaxFloat32} {
		z.Reset(20, 20)
		polygon(&z, pt{v, 1}, pt{5, v}, pt{v, v}, pt{3, 3})
		z.QuadTo(v, v, 4, v)
		z.CubeTo(v, 1, 2, v, v, v)
		z.Close()
		mask(&z, 20, 20, NonZero)
	}
	// An edge of hardly any height has a slope past the largest number.
	z.Reset(20, 20)
	polygon(&z, pt{0, 0}, pt{1e9, math.SmallestNonzeroFloat32}, pt{5, 5}, pt{0, 5})
	for i, v := range z.acc {
		if v != v {
			t.Fatalf("sum %d is not a number", i)
		}
	}
	// Edges that go on for ever still fill what they enclose.
	z.Reset(20, 20)
	polygon(&z, pt{10, -inf}, pt{inf, -inf}, pt{inf, inf}, pt{10, inf})
	if m := mask(&z, 20, 20, NonZero); m[5] != 0 || m[15] != 255 {
		t.Errorf("half the plane covers %d on the left and %d on the right, want 0 and 255", m[5], m[15])
	}
}

func FuzzRasterizer(f *testing.F) {
	f.Add(uint8(10), uint8(10), float32(1), float32(2), float32(9), float32(3), float32(4), float32(20))
	f.Fuzz(func(t *testing.T, w, h uint8, a, b, c, d, e, g float32) {
		var z Rasterizer
		z.Reset(int(w), int(h))
		polygon(&z, pt{a, b}, pt{c, d}, pt{e, g})
		z.CubeTo(a, b, c, d, e, g)
		mask2(&z, int(w), int(h))
		for i, v := range z.acc[:cap(z.acc)] {
			if v != 0 {
				t.Fatalf("sum %d was left at %v", i, v)
			}
		}
		for _, v := range z.touched[:cap(z.touched)] {
			if v != 0 {
				t.Fatal("a block was left marked")
			}
		}
	})
}

func BenchmarkGlyph(b *testing.B) {
	var z Rasterizer
	m := make([]byte, 16*20)
	b.ReportAllocs()
	for b.Loop() {
		z.Reset(16, 20)
		for _, r := range []float32{7, 5} {
			z.MoveTo(8+r, 10)
			z.QuadTo(8+r, 10+r, 8, 10+r)
			z.QuadTo(8-r, 10+r, 8-r, 10)
			z.QuadTo(8-r, 10-r, 8, 10-r)
			z.QuadTo(8+r, 10-r, 8+r, 10)
		}
		z.Mask(m, NonZero)
	}
}

func BenchmarkLargeCircle(b *testing.B) {
	var z Rasterizer
	m := make([]byte, 1000*1000)
	b.SetBytes(int64(len(m)))
	b.ReportAllocs()
	for b.Loop() {
		z.Reset(1000, 1000)
		z.MoveTo(1000, 500)
		z.CubeTo(1000, 776, 776, 1000, 500, 1000)
		z.CubeTo(224, 1000, 0, 776, 0, 500)
		z.CubeTo(0, 224, 224, 0, 500, 0)
		z.CubeTo(776, 0, 1000, 224, 1000, 500)
		z.Mask(m, NonZero)
	}
}
