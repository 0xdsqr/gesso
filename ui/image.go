package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/svg"
)

type Fit uint8

const (
	Contain Fit = iota
	Cover
	Fill
)

func Image(img *gfx.Image, fit Fit) *Node {
	n := newNode()
	if img == nil {
		return n
	}
	w, h := img.Size()
	n.width, n.height = float32(w), float32(h)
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

func contain(box geom.Rect, w, h float32) geom.Rect {
	if w <= 0 || h <= 0 || box.Empty() {
		return box
	}
	s := min(box.W/w, box.H/h)
	dw, dh := w*s, h*s
	return geom.Rect{X: box.X + (box.W-dw)/2, Y: box.Y + (box.H-dh)/2, W: dw, H: dh}
}

func Icon(ic *svg.Icon, size float32, col gfx.Color) *Node {
	n := newNode()
	n.width, n.height = size, size
	if ic == nil {
		return n
	}
	n.draw = func(c *gfx.Canvas, r geom.Rect) { ic.Draw(c, r.Inset(n.pad), col) }
	return n.Version(MixColor(uint64(uintptrOf(ic)), col))
}
