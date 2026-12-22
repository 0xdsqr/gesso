package ui

import (
	"strings"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

const ellipsis = "…"

// Paint draws the node and its children, skipping any outside the canvas's
// clip. [Root.Draw] calls it; call it directly only to render a tree laid
// out with [Node.Layout] yourself.
func (n *Node) Paint(c *gfx.Canvas) {
	clip := c.ClipRect()
	if n.reach.Intersect(clip).Empty() {
		return
	}
	if !n.visual().Inset(geom.All(-n.margin())).Intersect(clip).Empty() {
		n.paintSelf(c)
	}
	if n.clip {
		c.PushClip(n.frame)
	}
	if n.board() != nil && len(n.children) > 0 {
		// The children are laid out in points of another size, so all it takes
		// to zoom is to paint with that many pixels to a point.
		scale := c.Scale
		c.Scale *= n.children[0].space / n.space
		for _, ch := range n.children {
			ch.Paint(c)
		}
		c.Scale = scale
	} else {
		for _, ch := range n.children {
			ch.Paint(c)
		}
	}
	if n.clip {
		c.PopClip()
	}
	if n.borderW > 0 && n.border.A > 0 {
		c.StrokeRoundRect(n.frame, n.radius, n.borderW, n.border)
	}
}

// paintSelf paints the node without its children and border.
func (n *Node) paintSelf(c *gfx.Canvas) {
	if n.ext != nil && n.ext.shadow.A > 0 {
		f := n.frame
		f.Y += n.ext.shadowY
		var hole geom.Rect
		if n.bg.A == 255 {
			hole = n.frame.Inset(geom.All(n.radius*0.3 + 1))
		}
		c.FillShadowAround(f, n.radius, n.ext.shadowBlur, n.ext.shadow, hole)
	}
	if n.bg.A > 0 {
		var hole geom.Rect
		if len(n.children) > 0 {
			hole = n.covered(n.frame.Intersect(c.ClipRect()), c.Scale)
		}
		c.FillRoundRectAround(n.frame, n.radius, n.bg, hole)
	}
	if n.ext != nil && n.ext.grid > 0 && n.ext.gridCol.A > 0 {
		n.paintGrid(c)
	}
	if n.draw != nil {
		c.PushClip(n.frame.Inset(geom.All(-n.margin())))
		n.draw(c, n.frame)
		c.PopClip()
	}
	switch {
	case n.face != nil && n.wrap && n.label != "":
		n.paintText(c)
	case n.face != nil && n.label != "":
		n.paintLabel(c)
	}
}

// minHidden is the area, in square points, below which looking for what
// hides a background costs more than painting it.
const minHidden = 10000

// hidden returns the largest part of clip found that one of the nodes, or
// something in them, paints with a solid background. What is under it need
// not be painted.
func hidden(nodes []*Node, clip geom.Rect, scale float32) geom.Rect {
	var best geom.Rect
	for _, n := range nodes {
		vis := n.frame.Intersect(clip)
		if !(area(vis) > max(area(best), minHidden)) {
			continue
		}
		var r geom.Rect
		if n.bg.A == 255 {
			// Clear of the corners, and of edges that fall between pixels.
			r = n.frame.Inset(geom.All(n.radius*0.3 + 1/scale)).Intersect(clip)
		} else {
			r = n.covered(vis, scale)
		}
		if area(r) > area(best) {
			best = r
		}
	}
	return best
}

// covered returns what of clip is hidden by what is in n, in the points of n's
// frame.
func (n *Node) covered(clip geom.Rect, scale float32) geom.Rect {
	if n.board() == nil || len(n.children) == 0 {
		return hidden(n.children, clip, scale)
	}
	z := n.children[0].space / n.space
	return scaleRect(hidden(n.children, scaleRect(clip, 1/z), scale*z), z)
}

func (n *Node) paintLabel(c *gfx.Canvas) {
	box := n.frame.Inset(n.pad)
	s := n.face.Truncate(n.label, box.W, ellipsis)
	m := n.face.Metrics()
	baseline := box.Y + (box.H-m.LineHeight)/2 + m.Ascent
	c.PushClip(box)
	n.face.Draw(c, s, geom.Point{X: box.X, Y: baseline}, n.fg)
	c.PopClip()
}

func (n *Node) paintText(c *gfx.Canvas) {
	box := n.frame.Inset(n.pad)
	m := n.face.Metrics()
	lh := n.lineHeight()
	// Lines that overflow the frame are cut off, as partial repaint only
	// covers the frame.
	c.PushClip(n.frame.Inset(geom.All(-n.margin())))
	clip := c.ClipRect()
	y := box.Y + (lh-m.LineHeight)/2 + m.Ascent
	for _, l := range n.lines(box.W) {
		if y+m.Descent >= clip.Y && y-m.Ascent <= clip.MaxY() && l != "" {
			x := box.X
			if n.center {
				x += (box.W - n.face.Measure(l)) / 2
			}
			n.face.Draw(c, l, geom.Point{X: x, Y: y}, n.fg)
		}
		y += lh
	}
	c.PopClip()
}

func splitLines(s string) []string { return strings.Split(s, "\n") }

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
