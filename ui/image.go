package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/svg"
)

// Fit is how an image fills its node.
type Fit uint8

const (
	// Contain scales the image to fit inside the node, keeping its aspect ratio.
	Contain Fit = iota
	// Cover scales the image to cover the node, keeping its aspect ratio and
	// cropping the overflow.
	Cover
	// Fill stretches the image to the node's size.
	Fill
)

// Image returns a node that draws img, sized to the image in points unless
// given another size. A nil img draws nothing. Rounded corners come from
// [Node.Radius].
func Image(img *gfx.Image, fit Fit) *Node {
	n := newNode()
	if img == nil {
		return n
	}
	w, h := img.Size()
	n.W(float32(w)).H(float32(h))
	n.draw = func(c *gfx.Canvas, r geom.Rect) {
		box := r.Inset(n.pad)
		switch fit {
		case Cover:
			c.DrawImageCover(img, box, n.radius)
		case Fill:
			c.DrawImage(img, box, n.radius)
		default:
			c.DrawImage(img, contain(box, float32(w), float32(h)), n.radius)
		}
	}
	return n.Version(Mix(uint64(uintptrOf(img)), uint64(fit)))
}

// Rect returns where a w by h picture goes in box. For [Cover] that is larger
// than the box when their shapes differ.
func (f Fit) Rect(box geom.Rect, w, h float32) geom.Rect {
	switch {
	case f == Fill || w <= 0 || h <= 0 || box.Empty():
		return box
	case f == Cover:
		s := max(box.W/w, box.H/h)
		return geom.Rect{X: box.X + (box.W-w*s)/2, Y: box.Y + (box.H-h*s)/2, W: w * s, H: h * s}
	}
	return contain(box, w, h)
}

// Bitmap returns a node that shows b, a picture that changes in place such as
// a video or a remote screen. When part of b changes, only the matching part
// of the node is scaled and painted again. It has no size of its own, so set
// one or let it [Node.Grow].
//
// Writing to b does not wake the window: ask it for a redraw afterwards, from
// another goroutine with platform.Post(window.Invalidate).
func Bitmap(b *gfx.Bitmap, fit Fit) *Node {
	n := newNode()
	if b == nil {
		return n
	}
	w, h := b.Size()
	n.draw = func(c *gfx.Canvas, r geom.Rect) {
		box := r.Inset(n.pad)
		w, h := b.Size()
		c.PushClip(box)
		c.DrawBitmap(b, fit.Rect(box, float32(w), float32(h)))
		c.PopClip()
	}
	e := n.extra()
	e.bitmap, e.fit = b, fit
	return n.Version(Mix(Mix(Mix(uint64(uintptrOf(b)), uint64(fit)), uint64(w)), uint64(h)))
}

func contain(box geom.Rect, w, h float32) geom.Rect {
	if w <= 0 || h <= 0 || box.Empty() {
		return box
	}
	s := min(box.W/w, box.H/h)
	dw, dh := w*s, h*s
	return geom.Rect{X: box.X + (box.W-dw)/2, Y: box.Y + (box.H-dh)/2, W: dw, H: dh}
}

// Icon returns a size by size node that draws ic, with col for its
// currentColor shapes.
func Icon(ic *svg.Icon, size float32, col gfx.Color) *Node {
	n := newNode()
	n.W(size).H(size)
	if ic == nil {
		return n
	}
	n.draw = func(c *gfx.Canvas, r geom.Rect) { ic.Draw(c, r.Inset(n.pad), col) }
	return n.Version(MixColor(uint64(uintptrOf(ic)), col))
}
