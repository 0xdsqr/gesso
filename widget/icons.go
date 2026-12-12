package widget

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// CheckIcon draws a tick mark filling r, for use as a [Button] or [MenuItem]
// icon.
func CheckIcon(c *gfx.Canvas, r geom.Rect, col gfx.Color) {
	var p gfx.Path
	p.MoveTo(r.X+r.W*0.2, r.Y+r.H*0.52)
	p.LineTo(r.X+r.W*0.42, r.Y+r.H*0.72)
	p.LineTo(r.X+r.W*0.8, r.Y+r.H*0.3)
	c.StrokePath(&p, 1.6, col)
}

// ChevronDownIcon draws a downward chevron filling r, as on a [Select].
func ChevronDownIcon(c *gfx.Canvas, r geom.Rect, col gfx.Color) {
	var p gfx.Path
	p.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.38)
	p.LineTo(r.X+r.W*0.5, r.Y+r.H*0.62)
	p.LineTo(r.X+r.W*0.75, r.Y+r.H*0.38)
	c.StrokePath(&p, 1.5, col)
}
