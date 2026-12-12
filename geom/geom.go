// Package geom holds the small value types used for layout and drawing:
// points, sizes, rectangles and insets, all in float32 logical points.
//
// Coordinates grow right and down from the top-left corner of a window.
package geom

// Point is a position in logical points.
type Point struct{ X, Y float32 }

// Size is a width and height in logical points.
type Size struct{ W, H float32 }

// Rect is an axis-aligned rectangle with its origin at the top-left corner.
// A rectangle with a zero or negative width or height is empty.
type Rect struct{ X, Y, W, H float32 }

// Insets are distances in from each edge of a rectangle, used for padding.
type Insets struct{ Top, Right, Bottom, Left float32 }

// All returns insets of v on every edge.
func All(v float32) Insets { return Insets{v, v, v, v} }

// Sym returns insets of v on the top and bottom and h on the left and right.
func Sym(v, h float32) Insets { return Insets{v, h, v, h} }

// Horizontal returns the sum of the left and right insets.
func (i Insets) Horizontal() float32 { return i.Left + i.Right }

// Vertical returns the sum of the top and bottom insets.
func (i Insets) Vertical() float32 { return i.Top + i.Bottom }

// MaxX returns the x coordinate of the right edge.
func (r Rect) MaxX() float32 { return r.X + r.W }

// MaxY returns the y coordinate of the bottom edge.
func (r Rect) MaxY() float32 { return r.Y + r.H }

// Size returns the rectangle's width and height.
func (r Rect) Size() Size { return Size{r.W, r.H} }

// Empty reports whether the rectangle has no area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Inset shrinks the rectangle by i, never below zero width or height.
func (r Rect) Inset(i Insets) Rect {
	out := Rect{r.X + i.Left, r.Y + i.Top, r.W - i.Horizontal(), r.H - i.Vertical()}
	out.W = max(out.W, 0)
	out.H = max(out.H, 0)
	return out
}

// Contains reports whether p lies inside the rectangle. The left and top
// edges are inside; the right and bottom edges are not.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.MaxX() && p.Y >= r.Y && p.Y < r.MaxY()
}

// Intersect returns the area the two rectangles share. When they do not
// overlap it returns an empty rectangle at r's origin.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.MaxX(), o.MaxX()), min(r.MaxY(), o.MaxY())
	if x1 <= x0 || y1 <= y0 {
		return Rect{X: r.X, Y: r.Y}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}
