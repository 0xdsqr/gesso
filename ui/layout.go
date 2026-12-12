package ui

import "github.com/0xdsqr/gesso/geom"

// Layout places the node and its descendants in a size.W by size.H area at
// the origin. [Root.Draw] calls it; call it directly only to lay out a tree
// without a root, such as in a test.
func (n *Node) Layout(size geom.Size) {
	n.forget()
	n.place(geom.Rect{W: size.W, H: size.H}, nil)
}

func (n *Node) forget() {
	n.sized, n.hasH = false, false
	for _, c := range n.children {
		c.forget()
	}
}

type scrollOffsets map[string]float32

func (n *Node) intrinsic() geom.Size {
	if !n.sized {
		n.isize, n.sized = n.measure(), true
	}
	return n.isize
}

func (n *Node) measure() geom.Size {
	var s geom.Size
	switch {
	case n.list != nil:
	case n.face != nil && n.wrap:
		for _, l := range n.lines(-1) {
			s.W = max(s.W, n.face.Measure(l))
		}
		s.H = float32(len(n.lines(-1))) * n.lineHeight()
		s.W += n.pad.Horizontal()
		s.H += n.pad.Vertical()
	case n.face != nil:
		s = geom.Size{W: n.face.Measure(n.label), H: n.face.Metrics().LineHeight}
		s.W += n.pad.Horizontal()
		s.H += n.pad.Vertical()
	case len(n.children) > 0 && n.axis == Layered:
		for _, c := range n.children {
			cs := c.intrinsic()
			s.W, s.H = max(s.W, cs.W), max(s.H, cs.H)
		}
		s.W += n.pad.Horizontal()
		s.H += n.pad.Vertical()
	case len(n.children) > 0:
		var main, cross float32
		for _, c := range n.children {
			cs := c.intrinsic()
			cm, cc := split(n.axis, cs)
			main += cm
			cross = max(cross, cc)
		}
		main += n.gap * float32(len(n.children)-1)
		s = join(n.axis, main, cross)
		s.W += n.pad.Horizontal()
		s.H += n.pad.Vertical()
	}
	if n.scroll {
		s.H = 0
	}
	if n.width > 0 {
		s.W = n.width
	}
	if n.height > 0 {
		s.H = n.height
	}
	return s
}

func (n *Node) heightFor(w float32) float32 {
	if n.hasH && n.hForW == w {
		return n.hForH
	}
	h := n.measureHeight(w)
	n.hasH, n.hForW, n.hForH = true, w, h
	return h
}

func (n *Node) measureHeight(w float32) float32 {
	switch {
	case n.height > 0:
		return n.height
	case n.scroll:
		return 0
	case n.ext != nil && n.ext.heightFor != nil:
		return n.ext.heightFor(max(w-n.pad.Horizontal(), 0)) + n.pad.Vertical()
	case n.face != nil && n.wrap:
		return float32(len(n.lines(w-n.pad.Horizontal())))*n.lineHeight() + n.pad.Vertical()
	case n.face != nil:
		return n.face.Metrics().LineHeight + n.pad.Vertical()
	case len(n.children) == 0:
		return 0
	}
	inner := max(w-n.pad.Horizontal(), 0)
	var h float32
	switch n.axis {
	case Layered:
		for _, c := range n.children {
			cw := inner
			if c.width > 0 {
				cw = c.width
			}
			h = max(h, c.heightFor(cw))
		}
	case Vertical:
		for _, c := range n.children {
			h += c.heightFor(n.colChildWidth(c, inner))
		}
		h += n.gap * float32(len(n.children)-1)
	case Horizontal:
		n.rowWidths(inner)
		for _, c := range n.children {
			h = max(h, c.heightFor(c.main))
		}
	}
	return h + n.pad.Vertical()
}

func (n *Node) colChildWidth(c *Node, inner float32) float32 {
	switch {
	case c.width > 0:
		return c.width
	case n.align == Stretch:
		return inner
	}
	return min(c.intrinsic().W, inner)
}

func (n *Node) rowWidths(inner float32) {
	var used, grow, growW float32
	for _, c := range n.children {
		c.main = c.intrinsic().W
		used += c.main
		grow += c.grow
		if c.grow > 0 {
			growW += c.main
		}
	}
	used += n.gap * float32(len(n.children)-1)
	switch free := inner - used; {
	case free > 0 && grow > 0:
		for _, c := range n.children {
			c.main += free * c.grow / grow
		}
	case free < 0 && growW > 0:
		for _, c := range n.children {
			if c.grow > 0 {
				c.main = max(c.main+free*c.main/growW, 0)
			}
		}
	}
}

func (n *Node) place(r geom.Rect, offsets scrollOffsets) {
	r.X += n.offset.X
	r.Y += n.offset.Y
	n.frame = r
	n.scrollMax = 0
	if n.list != nil {
		n.placeList(r, offsets)
		return
	}
	if len(n.children) == 0 {
		return
	}
	inner := r.Inset(n.pad)
	if n.axis == Layered {
		for _, c := range n.children {
			c.place(n.alignIn(inner, c), offsets)
		}
		return
	}

	if n.axis == Horizontal {
		n.rowWidths(inner.W)
	} else {
		var used, grow float32
		for _, c := range n.children {
			c.main = c.heightFor(n.colChildWidth(c, inner.W))
			used += c.main
			grow += c.grow
		}
		used += n.gap * float32(len(n.children)-1)
		if n.scroll {
			n.scrollMax = max(used-inner.H, 0)
		}
		if free := max(inner.H-used, 0); grow > 0 {
			for _, c := range n.children {
				c.main += free * c.grow / grow
			}
		}
	}

	pos := float32(0)
	if n.scroll && offsets != nil {
		off := min(max(offsets[n.key], 0), n.scrollMax)
		offsets[n.key] = off
		pos = -off
		if building != nil {
			building.scrolled = append(building.scrolled, n.key)
		}
	}
	_, availCross := split(n.axis, inner.Size())
	for _, c := range n.children {
		m := c.main
		var cr float32
		fixed := false
		if n.axis == Vertical {
			fixed = c.width > 0
			cr = n.colChildWidth(c, availCross)
		} else {
			fixed = c.height > 0
			cr = c.heightFor(m)
		}
		off := float32(0)
		switch {
		case n.align == Stretch && !fixed:
			cr = availCross
		case n.align == Center:
			off = (availCross - cr) / 2
		case n.align == End:
			off = availCross - cr
		}
		var cr2 geom.Rect
		if n.axis == Vertical {
			cr2 = geom.Rect{X: inner.X + off, Y: inner.Y + pos, W: cr, H: m}
		} else {
			cr2 = geom.Rect{X: inner.X + pos, Y: inner.Y + off, W: m, H: cr}
		}
		c.place(cr2, offsets)
		pos += m + n.gap
	}
}

func (n *Node) alignIn(inner geom.Rect, c *Node) geom.Rect {
	r := inner
	if c.width > 0 {
		r.W = c.width
	}
	if c.height > 0 {
		r.H = c.height
	}
	switch n.align {
	case Center:
		r.X += (inner.W - r.W) / 2
		r.Y += (inner.H - r.H) / 2
	case End:
		r.X += inner.W - r.W
		r.Y += inner.H - r.H
	}
	return r
}

func (n *Node) lines(w float32) []string {
	if n.wrapped != nil && n.wrapW == w {
		return n.wrapped
	}
	switch {
	case w < 0:
		n.wrapped = splitLines(n.label)
	case n.pre:
		n.wrapped = n.face.WrapPre(n.label, max(w, 1))
	default:
		n.wrapped = n.face.Wrap(n.label, max(w, 1))
	}
	n.wrapW = w
	return n.wrapped
}

func (n *Node) lineHeight() float32 {
	if n.leading > 0 {
		return n.leading
	}
	return n.face.Metrics().LineHeight
}

func split(a Axis, s geom.Size) (float32, float32) {
	if a == Vertical {
		return s.H, s.W
	}
	return s.W, s.H
}

func join(a Axis, main, cross float32) geom.Size {
	if a == Vertical {
		return geom.Size{W: cross, H: main}
	}
	return geom.Size{W: main, H: cross}
}
