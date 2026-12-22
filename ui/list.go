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

	// While assistive technology listens, the rows of the children, and some
	// out of view on either side.
	rows []int
	far  []farRow
}

// farRow is a row that is not in view.
type farRow struct {
	i int
	n *Node
}

// mostFar is how many rows out of view are built on either side.
const mostFar = 50

// List returns a vertically scrolling list of count rows, each rowHeight
// points tall. Only the rows in view are built, by calling row with their
// index, so a list costs the same whatever its length. It has no height of
// its own, so give it one with [Node.H], [Node.MaxH] or [Node.Grow]. The list needs a key,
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

// content returns the height of all the rows with gap between them.
func (l *listSpec) content(gap float32) float64 {
	if l.count == 0 {
		return 0
	}
	return float64(l.count)*float64(l.rowH+gap) - float64(gap)
}

func (n *Node) placeList(r geom.Rect, offsets scrollOffsets) {
	l := n.list
	inner := r.Inset(n.pad)
	// Offsets are float64: a float32 cannot tell points apart in a list of a
	// million rows.
	step, height := float64(l.rowH+n.gap), float64(inner.H)
	n.scrollMax = max(l.content(n.gap)-height, 0)
	off := 0.0
	if offsets != nil {
		off = offsets[n.key]
		if i := l.reveal - 1; i >= 0 && i < l.count {
			top := float64(i) * step
			off = min(max(off, top+float64(l.rowH)-height), top)
		}
		off = min(max(off, 0), n.scrollMax)
		offsets[n.key] = off
		if building != nil {
			building.scrolled = append(building.scrolled, scrolled{n.key, off})
		}
	}
	first := max(int(math.Floor(off/step)), 0)
	last := min(int(math.Ceil((off+height)/step)), l.count)
	l.first = first
	n.children = n.children[:0]
	at := func(i int) geom.Rect {
		return geom.Rect{X: inner.X, Y: inner.Y + float32(float64(i)*step-off), W: inner.W, H: l.rowH}
	}
	far := building != nil && building.far
	for i := first; i < last; i++ {
		c := l.row(i)
		if c == nil {
			continue
		}
		n.Add(c)
		c.forget()
		c.place(at(i), offsets)
		if far {
			l.rows = append(l.rows, i)
		}
	}
	if !far {
		return
	}
	add := func(i int) {
		if c := l.row(i); c != nil {
			c.forget()
			c.place(at(i), nil)
			l.far = append(l.far, farRow{i, c})
		}
	}
	more := min(max(last-first, 1), mostFar)
	for i := max(first-more, 0); i < first; i++ {
		add(i)
	}
	for i := max(last, first); i < min(last+more, l.count); i++ {
		add(i)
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
