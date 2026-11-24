package geom

type Point struct{ X, Y float32 }

type Size struct{ W, H float32 }

type Rect struct{ X, Y, W, H float32 }

type Insets struct{ Top, Right, Bottom, Left float32 }

func All(v float32) Insets { return Insets{v, v, v, v} }

func Sym(v, h float32) Insets { return Insets{v, h, v, h} }

func (i Insets) Horizontal() float32 { return i.Left + i.Right }

func (i Insets) Vertical() float32 { return i.Top + i.Bottom }

func (r Rect) MaxX() float32 { return r.X + r.W }

func (r Rect) MaxY() float32 { return r.Y + r.H }

func (r Rect) Size() Size { return Size{r.W, r.H} }

func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

func (r Rect) Inset(i Insets) Rect {
	out := Rect{r.X + i.Left, r.Y + i.Top, r.W - i.Horizontal(), r.H - i.Vertical()}
	out.W = max(out.W, 0)
	out.H = max(out.H, 0)
	return out
}

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.MaxX() && p.Y >= r.Y && p.Y < r.MaxY()
}

func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.MaxX(), o.MaxX()), min(r.MaxY(), o.MaxY())
	if x1 <= x0 || y1 <= y0 {
		return Rect{X: r.X, Y: r.Y}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}
