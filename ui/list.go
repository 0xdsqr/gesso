package ui

import (
	"math"

	"github.com/0xdsqr/gesso/geom"
)

type listSpec struct {
	count int
	rowH  float32
	row   func(i int) *Node
	first int
}

// List returns a vertically scrolling list of count rows, each rowHeight
// points tall. Only the rows in view are built, by calling row with their
// index, so a list costs the same whatever its length. It has no height of
// its own, so give it one with [Node.H] or [Node.Grow]. The list needs a key.
func List(count int, rowHeight float32, row func(i int) *Node) *Node {
	n := newNode()
	n.axis, n.scroll, n.clip = Vertical, true, true
	if building != nil {
		n.list = building.lists.one()
	} else {
		n.list = &listSpec{}
	}
	*n.list = listSpec{count: max(count, 0), rowH: max(rowHeight, 1), row: row}
	return n
}

func (n *Node) placeList(r geom.Rect, offsets scrollOffsets) {
	l := n.list
	inner := r.Inset(n.pad)
	step := l.rowH + n.gap
	content := float32(l.count)*step - n.gap
	if l.count == 0 {
		content = 0
	}
	n.scrollMax = max(content-inner.H, 0)
	off := float32(0)
	if offsets != nil {
		off = min(max(offsets[n.key], 0), n.scrollMax)
		offsets[n.key] = off
	}
	first := max(int(math.Floor(float64(off/step))), 0)
	last := min(int(math.Ceil(float64((off+inner.H)/step))), l.count)
	l.first = first
	n.children = n.children[:0]
	for i := first; i < last; i++ {
		c := l.row(i)
		if c == nil {
			continue
		}
		n.Add(c)
		c.forget()
		c.place(geom.Rect{X: inner.X, Y: inner.Y - off + float32(i)*step, W: inner.W, H: l.rowH}, offsets)
	}
}

// RevealRow scrolls the list with listKey just enough to show row i.
func (r *Root) RevealRow(listKey string, i int) {
	if r.tree == nil {
		return
	}
	n := r.tree.Find(listKey)
	if n == nil || n.list == nil || i < 0 || i >= n.list.count {
		return
	}
	view := n.frame.Inset(n.pad)
	step := n.list.rowH + n.gap
	top, bottom := float32(i)*step, float32(i)*step+n.list.rowH
	off := r.scroll[listKey]
	switch {
	case top < off:
		off = top
	case bottom > off+view.H:
		off = bottom - view.H
	default:
		return
	}
	r.scroll[listKey] = min(max(off, 0), n.scrollMax)
}
