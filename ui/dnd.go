package ui

import (
	"slices"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

const dragSlop = 4

// Drop describes something dropped, or about to be dropped, on a node.
type Drop struct {
	// Data is the value given to [Node.Draggable] for a drag that started in
	// the window.
	Data any
	// Paths are file paths dragged from another app, or given to
	// [Node.DragOutFiles].
	Paths []string
	// Text is text dragged from another app, or given to [Node.DragOutText].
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

	// The drag-out payload of the source, and whether the drag has been
	// handed to the system.
	paths []string
	text  string
	out   bool
	away  bool
	end   func(dropped bool)
}

// dragOuter is implemented by hosts that can hand a drag to the system, as
// [github.com/0xdsqr/gesso/platform.Window] does.
type dragOuter interface {
	DragOut(paths []string, text string, image *gfx.Canvas, frame geom.Rect) bool
}

// Draggable lets the node be dragged to a node with [Node.OnDrop], carrying
// data. A drag starts once the pointer moves a few points while pressed, and
// a copy of the node, with a shadow, follows the pointer. The node needs a key.
func (n *Node) Draggable(data any) *Node {
	e := n.extra()
	e.draggable, e.dragData = true, data
	return n
}

// DragOutFiles lets the node be dragged out of the window into other apps,
// carrying the files at paths, as when dragging a document to the Finder or
// into a mail. Within the window it drags like [Node.Draggable], and drop
// targets see the paths in [Drop.Paths]. Once the pointer leaves the window
// the system takes the drag over, showing an image of the node; the drag
// stays in [Ctx.Dragging] until it ends. If it comes back over the window,
// drop targets see what the system carries, with the data given to
// Draggable still in [Drop.Data].
//
// A node carries files or text, not both: DragOutFiles replaces an earlier
// [Node.DragOutText]. With no paths it does nothing, and where the window
// cannot hand drags to the system the drag stays inside the window. The
// node needs a key.
func (n *Node) DragOutFiles(paths ...string) *Node {
	if len(paths) == 0 {
		return n
	}
	e := n.extra()
	e.draggable, e.dragOut, e.outPaths, e.outText = true, true, paths, ""
	return n
}

// OnDragOutEnd calls fn when a drag that left the window from this node
// ends, reporting whether another app, or the window itself, took the drop.
// Use it to tidy up after the drag, such as removing a temporary file
// written for it. It is not called for drags that stay inside the window.
func (n *Node) OnDragOutEnd(fn func(dropped bool)) *Node {
	n.extra().outEnd = fn
	return n
}

// DragOutText is [Node.DragOutFiles] for text: the node can be dragged into
// other apps, carrying s. It replaces an earlier DragOutFiles, and does
// nothing when s is empty.
func (n *Node) DragOutText(s string) *Node {
	if s == "" {
		return n
	}
	e := n.extra()
	e.draggable, e.dragOut, e.outPaths, e.outText = true, true, nil, s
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
	return key != "" && (d.active || d.away) && d.src == key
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
		if n := r.top(ev.Pos).draggableAt(ev.Pos); n != nil && !tracksPointer(r.hit(ev.Pos), n) {
			d.src, d.data, d.start = n.key, n.ext.dragData, ev.Pos
			d.out, d.paths, d.text, d.end = n.ext.dragOut, slices.Clone(n.ext.outPaths), n.ext.outText, n.ext.outEnd
			f := n.Frame()
			d.offset = geom.Point{X: ev.Pos.X - f.X, Y: ev.Pos.Y - f.Y}
		}
	case input.MouseMove:
		if d.src == "" || d.away {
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
		if d.out && !(geom.Rect{W: r.size.W, H: r.size.H}).Contains(ev.Pos) && r.handOff() {
			return true, true, true
		}
		d.target = keyOf(r.dropAt(d.drop(ev.Pos)))
		return true, true, true
	case input.MouseUp:
		if d.away {
			return false, false, false
		}
		if !d.active {
			d.src = ""
			return false, false, false
		}
		drop := d.drop(ev.Pos)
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
		was := d.external
		d.external = true
		d.ext = d.incoming(ev)
		old := d.target
		d.target = keyOf(r.dropAt(d.ext))
		return d.target != "", d.target != old || !was, true
	case input.DragLeave:
		had := d.target != "" || d.external
		d.leave()
		return true, had, true
	case input.DragDrop:
		drop := d.incoming(ev)
		n := r.dropAt(drop)
		if n != nil {
			n.ext.onDrop(drop)
		}
		d.leave()
		return n != nil, true, true
	case input.DragEnd:
		had := d.away
		if had {
			end := d.end
			*d = dragState{}
			if end != nil {
				end(ev.Dropped)
			}
		}
		return had, had, true
	}
	return false, false, false
}

// drop describes the drag within the window at p.
func (d *dragState) drop(p geom.Point) Drop {
	return Drop{Data: d.data, Paths: d.paths, Text: d.text, At: p}
}

// incoming describes a drag the system reports over the window. The
// window's own drag, handed to the system, keeps its data.
func (d *dragState) incoming(ev input.Event) Drop {
	drop := Drop{Paths: ev.Paths, Text: ev.Text, At: ev.Pos}
	if d.away && ev.Own {
		drop.Data = d.data
	}
	return drop
}

// leave forgets a drag from the system, keeping the window's own drag if
// the system still has it.
func (d *dragState) leave() {
	if d.away {
		d.external, d.target, d.ext = false, "", Drop{}
		return
	}
	*d = dragState{}
}

// handOff gives the drag to the system as the pointer leaves the window,
// reporting whether the host took it.
func (r *Root) handOff() bool {
	d := &r.dnd
	h, ok := r.host.(dragOuter)
	n := r.find(d.src)
	if !ok || n == nil || r.scale <= 0 {
		return false
	}
	f := n.Frame()
	frame := geom.Rect{X: r.pointer.X - d.offset.X, Y: r.pointer.Y - d.offset.Y, W: f.W, H: f.H}
	img := r.snapshot(n)
	// Whatever the answer, ask only once per drag.
	d.out = false
	if img == nil {
		return false
	}
	// The host may end the drag before it returns, so be ready for that.
	d.active, d.away, d.target = false, true, ""
	if !h.DragOut(d.paths, d.text, img, frame) {
		d.active, d.away = true, false
		return false
	}
	return true
}

// snapshot paints n alone on a transparent canvas the size of its frame.
func (r *Root) snapshot(n *Node) *gfx.Canvas {
	f := n.Frame()
	w, h := int(f.W*r.scale+0.5), int(f.H*r.scale+0.5)
	if w <= 0 || h <= 0 {
		return nil
	}
	c := gfx.NewCanvas(w, h, r.scale)
	r.paintAt(c, n, geom.Rect{W: f.W, H: f.H})
	return c
}

// paintAt paints n as if shown at frame, in the points of the window, then puts
// it back.
func (r *Root) paintAt(c *gfx.Canvas, n *Node, frame geom.Rect) {
	orig := n.frame
	back := func(f geom.Rect) geom.Rect {
		return geom.Rect{X: f.X - n.offset.X, Y: f.Y - n.offset.Y, W: f.W, H: f.H}
	}
	was, scale := space, c.Scale
	space = n.shown()
	c.Scale *= space
	n.place(back(n.inner(frame)), r.scroll)
	n.Paint(c)
	n.place(back(orig), r.scroll)
	space, c.Scale = was, scale
}

func (r *Root) dropAt(d Drop) *Node { return r.top(d.At).dropTarget(d, d.At) }

func (n *Node) dropTarget(d Drop, p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if t := n.children[i].dropTarget(d, in); t != nil {
			return t
		}
	}
	if inside && n.key != "" && n.ext != nil && n.ext.onDrop != nil && (n.ext.acceptDrop == nil || n.ext.acceptDrop(d)) {
		return n
	}
	return nil
}

// tracksPointer reports whether hit, pressed inside the draggable n, follows
// the pointer itself, as a slider or text field does, so the press is not
// the start of a drag.
func tracksPointer(hit, n *Node) bool {
	return hit != nil && hit != n && hit.ext != nil && (hit.ext.onDrag != nil || hit.ext.onPointer != nil || hit.ext.field != nil || hit.ext.board != nil)
}

func (n *Node) draggableAt(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if t := n.children[i].draggableAt(in); t != nil {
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
	f := n.Frame()
	at := geom.Rect{X: r.pointer.X - d.offset.X, Y: r.pointer.Y - d.offset.Y, W: f.W, H: f.H}
	c.FillShadow(geom.Rect{X: at.X, Y: at.Y + 6, W: at.W, H: at.H}, n.radius*n.shown(), 18, r.Theme().Color.Shadow)
	r.paintAt(c, n, at)
}
