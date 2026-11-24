package geom

import "testing"

var (
	sinkRect Rect
	sinkBool bool
)

func BenchmarkRectIntersect(b *testing.B) {
	r, o := Rect{10, 10, 400, 300}, Rect{200, 150, 400, 300}
	for b.Loop() {
		sinkRect = r.Intersect(o)
	}
}

func BenchmarkRectIntersectDisjoint(b *testing.B) {
	r, o := Rect{0, 0, 100, 100}, Rect{200, 200, 100, 100}
	for b.Loop() {
		sinkRect = r.Intersect(o)
	}
}

func BenchmarkRectInset(b *testing.B) {
	r, in := Rect{0, 0, 1200, 800}, Sym(12, 16)
	for b.Loop() {
		sinkRect = r.Inset(in)
	}
}

func BenchmarkRectContains(b *testing.B) {
	r, p := Rect{10, 10, 400, 300}, Point{200, 150}
	for b.Loop() {
		sinkBool = r.Contains(p)
	}
}

func BenchmarkHitTest1000(b *testing.B) {
	rects := make([]Rect, 1000)
	for i := range rects {
		rects[i] = Rect{8, float32(i) * 56, 400, 52}
	}
	p := Point{200, 10}
	for b.Loop() {
		for i := len(rects) - 1; i >= 0; i-- {
			if rects[i].Contains(p) {
				sinkBool = true
				break
			}
		}
	}
}
