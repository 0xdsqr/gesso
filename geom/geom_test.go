package geom

import "testing"

func TestInsets(t *testing.T) {
	if got := All(3); got != (Insets{3, 3, 3, 3}) {
		t.Errorf("All(3) = %v", got)
	}
	i := Sym(2, 5)
	if i != (Insets{Top: 2, Right: 5, Bottom: 2, Left: 5}) {
		t.Errorf("Sym(2, 5) = %v", i)
	}
	if i.Horizontal() != 10 || i.Vertical() != 4 {
		t.Errorf("Horizontal, Vertical = %v, %v; want 10, 4", i.Horizontal(), i.Vertical())
	}
}

func TestRectInset(t *testing.T) {
	r := Rect{10, 20, 100, 50}
	if got := r.Inset(Insets{Top: 1, Right: 2, Bottom: 3, Left: 4}); got != (Rect{14, 21, 94, 46}) {
		t.Errorf("Inset = %v", got)
	}
	if got := r.Inset(All(60)); got.W != 0 || got.H != 0 {
		t.Errorf("over-inset = %v, want zero size", got)
	}
}

func TestRectContains(t *testing.T) {
	r := Rect{0, 0, 10, 10}
	for _, c := range []struct {
		p    Point
		want bool
	}{
		{Point{0, 0}, true},
		{Point{9.9, 9.9}, true},
		{Point{10, 5}, false},
		{Point{5, 10}, false},
		{Point{-0.1, 5}, false},
	} {
		if got := r.Contains(c.p); got != c.want {
			t.Errorf("Contains(%v) = %v, want %v", c.p, got, c.want)
		}
	}
}

func TestRectIntersect(t *testing.T) {
	a := Rect{0, 0, 10, 10}
	if got := a.Intersect(Rect{5, 5, 10, 10}); got != (Rect{5, 5, 5, 5}) {
		t.Errorf("overlap = %v", got)
	}
	if got := a.Intersect(Rect{20, 20, 5, 5}); !got.Empty() {
		t.Errorf("disjoint = %v, want empty", got)
	}
	if got := a.Intersect(Rect{10, 0, 5, 5}); !got.Empty() {
		t.Errorf("touching = %v, want empty", got)
	}
}

func TestRectAccessors(t *testing.T) {
	r := Rect{1, 2, 3, 4}
	if r.MaxX() != 4 || r.MaxY() != 6 || r.Size() != (Size{3, 4}) {
		t.Errorf("MaxX, MaxY, Size = %v, %v, %v", r.MaxX(), r.MaxY(), r.Size())
	}
	if r.Empty() || !(Rect{W: 0, H: 5}).Empty() || !(Rect{W: 5, H: -1}).Empty() {
		t.Error("Empty is wrong")
	}
}
