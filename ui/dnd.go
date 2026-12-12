package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

const dragSlop = 4

// Drop describes something dropped, or about to be dropped, on a node.
type Drop struct {
	// Data is the value given to [Node.Draggable] for a drag within the window.
	Data any
	// Paths are file paths dragged from another app.
	Paths []string
	// Text is text dragged from another app.
	Text string
	// At is the pointer position in window coordinates.
	At geom.Point
}

type dragState struct {
	src      string
	data     any
	start    geom.Point
	offset   geom.Point
	active   bool
	external bool
	target   string
	ext      Drop
}

// Draggable lets the node be dragged to a node with [Node.OnDrop], carrying
// data. A drag starts once the pointer moves a few points while pressed, and
// a copy of the node, with a shadow, follows the pointer. The node needs a key.
func (n *Node) Draggable(data any) *Node {
	e := n.extra()
	e.draggable, e.dragData = true, data
	return n
}

// OnDrop makes the node a drop target. accept is asked whether to take each
// drag as it passes over, and drop is called when an accepted drag is
// released over the node. Drags from other apps arrive with Paths or Text
// set. The node needs a key.
func (n *Node) OnDrop(accept func(d Drop) bool, drop func(d Drop)) *Node {
	e := n.extra()
	e.acceptDrop, e.onDrop = accept, drop
	return n
}

// Dragging reports whether the node with key is being dragged.
func (cx *Ctx) Dragging(key string) bool {
	d := &cx.r.dnd
	return key != "" && d.active && d.src == key
}

// DragActive reports whether anything is being dragged over the window.
func (cx *Ctx) DragActive() bool { return cx.r.dnd.active || cx.r.dnd.external }

// DropHover reports whether an accepted drag is over the drop target with
// key.
func (cx *Ctx) DropHover(key string) bool {
	d := &cx.r.dnd
	return key != "" && d.target == key && (d.active || d.external)
}

func (r *Root) handleDrag(ev input.Event) (handled, redraw, ok bool) {
	d := &r.dnd
	switch ev.Kind {
	case input.MouseDown:
		*d = dragState{}
		if ev.Button != input.ButtonLeft || r.target(ev.Pos) == nil {
			return false, false, false
		}
		if n := r.top(ev.Pos).draggableAt(ev.Pos); n != nil {
			d.src, d.data, d.start = n.key, n.ext.dragData, ev.Pos
			d.offset = geom.Point{X: ev.Pos.X - n.frame.X, Y: ev.Pos.Y - n.frame.Y}
		}
	case input.MouseMove:
		if d.src == "" {
			return false, false, false
		}
		if !d.active {
			dx, dy := ev.Pos.X-d.start.X, ev.Pos.Y-d.start.Y
			if dx*dx+dy*dy < dragSlop*dragSlop {
				return false, false, false
			}
			d.active, r.press, r.dragKey = true, "", ""
		}
		r.pointer, r.hasPointer = ev.Pos, true
		d.target = keyOf(r.dropAt(Drop{Data: d.data, At: ev.Pos}))
		return true, true, true
	case input.MouseUp:
		if !d.active {
			d.src = ""
			return false, false, false
		}
		drop := Drop{Data: d.data, At: ev.Pos}
		if n := r.dropAt(drop); n != nil {
			n.ext.onDrop(drop)
		}
		*d = dragState{}
		r.press = ""
		return true, true, true
	case input.KeyDown:
		if d.active && ev.Key == input.KeyEscape {
			*d = dragState{}
			return true, true, true
		}
	case input.DragEnter, input.DragMove:
		d.external = true
		d.ext = Drop{Paths: ev.Paths, Text: ev.Text, At: ev.Pos}
		old := d.target
		d.target = keyOf(r.dropAt(d.ext))
		return d.target != "", d.target != old, true
	case input.DragLeave:
		had := d.target != ""
		*d = dragState{}
		return true, had, true
	case input.DragDrop:
		drop := Drop{Paths: ev.Paths, Text: ev.Text, At: ev.Pos}
		n := r.dropAt(drop)
		if n != nil {
			n.ext.onDrop(drop)
		}
		*d = dragState{}
		return n != nil, true, true
	}
	return false, false, false
}

func (r *Root) dropAt(d Drop) *Node { return r.top(d.At).dropTarget(d) }

func (n *Node) dropTarget(d Drop) *Node {
	inside := n.frame.Contains(d.At)
	if n.clip && !inside {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if t := n.children[i].dropTarget(d); t != nil {
			return t
		}
	}
	if inside && n.key != "" && n.ext != nil && n.ext.onDrop != nil && (n.ext.acceptDrop == nil || n.ext.acceptDrop(d)) {
		return n
	}
	return nil
}

func (n *Node) draggableAt(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if t := n.children[i].draggableAt(p); t != nil {
			return t
		}
	}
	if inside && n.key != "" && n.ext != nil && n.ext.draggable {
		return n
	}
	return nil
}

func (r *Root) paintDrag(c *gfx.Canvas) {
	d := &r.dnd
	if !d.active {
		return
	}
	n := r.find(d.src)
	if n == nil {
		return
	}
	orig := n.frame
	at := geom.Rect{X: r.pointer.X - d.offset.X, Y: r.pointer.Y - d.offset.Y, W: orig.W, H: orig.H}
	c.FillShadow(geom.Rect{X: at.X, Y: at.Y + 6, W: at.W, H: at.H}, n.radius, 18, r.Theme().Color.Shadow)
	n.place(at, nil)
	n.Paint(c)
	n.place(orig, r.scroll)
}
