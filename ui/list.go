package ui

import (
	"math"

	"github.com/0xdsqr/gesso/geom"
)

type listSpec struct {
	count  int
	rowH   float32
	row    func(i int) *Node
	first  int
	reveal int // row to scroll into view, plus one; 0 for none
}

// List returns a vertically scrolling list of count rows, each rowHeight
// points tall. Only the rows in view are built, by calling row with their
// index, so a list costs the same whatever its length. It has no height of
// its own, so give it one with [Node.H] or [Node.Grow]. The list needs a key,
// and forgets its scroll position when not shown for a frame. Like
// [Node.ScrollY], a focusable list scrolls from the keyboard, a row at a time
// with the arrow keys.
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
		off = offsets[n.key]
		if i := l.reveal - 1; i >= 0 && i < l.count {
			top := float32(i) * step
			off = min(max(off, top+l.rowH-inner.H), top)
		}
		off = min(max(off, 0), n.scrollMax)
		offsets[n.key] = off
		if building != nil {
			building.scrolled = append(building.scrolled, n.key)
		}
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

// RevealRow scrolls the list with listKey just enough to show row i, on the
// next frame. The row may be one added since the last frame.
func (r *Root) RevealRow(listKey string, i int) {
	if i < 0 {
		return
	}
	r.revealRow, r.revealAt = listKey, i
	delete(r.glides, listKey)
}

// markReveal hands a pending [Root.RevealRow] to its list if it is under n,
// for placeList to apply.
func (r *Root) markReveal(n *Node) {
	if r.revealRow == "" {
		return
	}
	if l := n.Find(r.revealRow); l != nil && l.list != nil {
		l.list.reveal, r.revealRow = r.revealAt+1, ""
	}
}
