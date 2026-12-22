package ui

import (
	"slices"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
)

// Root drives an interface: it builds the tree from its view each frame,
// paints it, and routes input to it. Create one with [NewRoot].
type Root struct {
	view   func(*Ctx) *Node
	cx     Ctx
	arenas [2]arena
	flip   int
	theme  *theme.Theme
	tree   *Node
	size   geom.Size
	scale  float32

	pointer    geom.Point
	hasPointer bool
	hover      string
	hoverAt    time.Time
	press      string
	cursor     input.Cursor
	scroll     scrollOffsets
	reveal     string
	revealRow  string
	revealAt   int

	focus        string
	focusVisible bool
	composing    *TextField // the focused text field, as an input method last saw it
	path         []*Node
	keys         []string

	host      Host
	clip      Clipboard
	dragKey   string
	anims     map[string]*animEntry
	animGen   uint32
	animating bool

	reqs        []overlayReq
	layers      []layer
	open        map[string]bool
	tipWaker    string
	states      map[string]*stateEntry
	glides      map[string]*glide
	under       []*Node // the scrolling nodes under the pointer
	scrolling   string  // the node a trackpad scroll moves
	zooming     bool    // the trackpad scroll zooms a board, and so its momentum counts for nothing
	revealCaret bool    // after a key was typed
	dnd         dragState
	dmg         damage
	bg          gfx.Color
	hasBg       bool
	builds      uint64
	access      accessState
}

// Ctx is passed to the view function. It answers questions about the
// interface's state while the tree is built: what is hovered, pressed,
// focused or open, the window size, and the theme.
type Ctx struct{ r *Root }

// Hovered reports whether the pointer is over the node with key. Only nodes
// with a click, drag, pointer or tooltip handler can be hovered, and the
// innermost such node under the pointer wins.
func (cx *Ctx) Hovered(key string) bool { return key != "" && cx.r.hover == key }

// Pressed reports whether the left button went down on the node with key and
// is still held. As with [Ctx.Hovered], only nodes with handlers count.
func (cx *Ctx) Pressed(key string) bool { return key != "" && cx.r.press == key }

// Size returns the window's size in points.
func (cx *Ctx) Size() geom.Size { return cx.r.size }

// Theme returns the root's theme, or the default dark theme if none is set.
func (cx *Ctx) Theme() *theme.Theme {
	if cx.r.theme == nil {
		cx.r.theme = theme.Dark(theme.Fallback())
	}
	return cx.r.theme
}

// SetTheme sets the theme the view draws with. Ask the window to redraw
// afterwards.
func (r *Root) SetTheme(t *theme.Theme) { r.theme = t }

// Theme returns the root's theme, or the default dark theme if none is set.
func (r *Root) Theme() *theme.Theme { return r.cx.Theme() }

// NewRoot returns a root that builds its tree with view. The view is called
// at least once per frame, and again when hover changes mid-frame, so it
// should be quick and free of side effects.
func NewRoot(view func(*Ctx) *Node) *Root {
	r := &Root{view: view, scroll: scrollOffsets{}, arenas: newArenas()}
	r.cx.r = r
	return r
}

// Draw builds the tree for the canvas size, paints the regions that changed
// since the last frame, and sets c.Damage to their union. Call it from the
// window's Draw callback.
func (r *Root) Draw(c *gfx.Canvas) {
	r.size, r.scale = c.Size(), c.Scale
	r.animGen++
	r.animating = false
	r.glide()
	focus := r.focus
	r.build()
	if r.focus != focus {
		// A menu or dialog that opened took the focus, after the tree was
		// built with it still elsewhere.
		r.build()
	}

	if r.hasPointer {
		if n := r.hit(r.pointer); keyOf(n) != r.hover {
			r.setHover(n)
			r.build()
		}
		r.cursor = cursorOf(r.hit(r.pointer))
	}
	r.keepFocus()
	if r.reveal != "" {
		if r.revealNow(r.reveal) {
			r.build()
		}
		r.revealOnBoards(r.reveal)
		r.reveal = ""
	}
	if r.revealCaret {
		if r.caretIntoView() {
			r.build()
			r.focusPath()
		}
		if slices.ContainsFunc(r.path, func(n *Node) bool { return n.board() != nil }) {
			n := r.path[len(r.path)-1].fieldNode()
			if n != nil && r.revealIn(r.path, n.outer(n.ext.field.caretSpot(n.frame))) {
				r.animating = true
			}
		}
		r.revealCaret = false
	}
	r.revealRow = ""
	r.pruneScroll()
	c.Damage = geom.Rect{}
	for _, dirty := range r.damaged(c) {
		c.Damage = union(c.Damage, dirty)
		c.PushClip(dirty)
		c.FillRoundRectAround(dirty, 0, r.background(), hidden([]*Node{r.tree}, dirty, c.Scale))
		r.tree.Paint(c)
		r.paintFocus(c, r.tree)
		for _, l := range r.layers {
			if l.modal {
				c.FillRect(geom.Rect{W: r.size.W, H: r.size.H}, r.Theme().Color.Scrim)
			}
			l.node.Paint(c)
			r.paintFocus(c, l.node)
		}
		r.paintDrag(c)
		c.PopClip()
	}
	r.pruneAnims()
	r.pruneStates()
	if len(r.glides) > 0 || r.arenas[r.flip^1].moving {
		r.animating = true
	}
	if r.animating && r.host != nil {
		r.host.RequestFrame()
	}
}

// Pointer returns where the pointer is, and whether it is over the window.
func (cx *Ctx) Pointer() (geom.Point, bool) { return cx.r.pointer, cx.r.hasPointer }

// Reveal scrolls the nearest scrolling ancestor of the node with key so the
// node is in view, on the next frame.
func (cx *Ctx) Reveal(key string) { cx.r.Reveal(key) }

// Reveal scrolls the nearest scrolling ancestor of the node with key so the
// node is in view, on the next frame.
func (r *Root) Reveal(key string) { r.reveal = key }

func (r *Root) revealNow(key string) bool {
	var n, sc *Node
	for i := len(r.layers) - 1; i >= 0 && n == nil; i-- {
		n, sc = findInScroll(r.layers[i].node, key, nil, nil)
	}
	if n == nil {
		n, sc = findInScroll(r.tree, key, nil, nil)
	}
	return n != nil && sc != nil && r.scrollTo(sc, n.Frame())
}

// caretIntoView scrolls the focused text field's caret into view and reports
// whether anything moved.
func (r *Root) caretIntoView() bool {
	if r.focusPath(); len(r.path) == 0 {
		return false
	}
	var sc, board *Node
	for _, n := range r.path {
		if n.scroll && n.key != "" {
			sc, board = n, nil
		}
		if n.board() != nil && board == nil {
			board = n
		}
	}
	n := r.path[len(r.path)-1].fieldNode()
	if sc != nil && n != nil && board != nil { // which moves to show the field
		return r.scrollTo(sc, board.Frame())
	}
	return sc != nil && n != nil && r.scrollTo(sc, n.outer(n.ext.field.caretIn(n.frame)))
}

// scrollTo scrolls sc just enough to show what is at f in the window, and
// reports whether it had to.
func (r *Root) scrollTo(sc *Node, f geom.Rect) bool {
	f = sc.inner(f)
	view := sc.frame.Inset(sc.pad)
	off := r.scroll[sc.key]
	switch {
	case f.Y < view.Y:
		off -= float64(view.Y - f.Y)
	case f.MaxY() > view.MaxY():
		off += float64(f.MaxY() - view.MaxY())
	default:
		return false
	}
	r.scroll[sc.key] = min(max(off, 0), sc.scrollMax)
	delete(r.glides, sc.key)
	return true
}

// findInScroll returns the node with key and what scrolls around it. If the node
// is on a board inside that, it returns the board, which moves to show the node.
func findInScroll(n *Node, key string, sc, board *Node) (*Node, *Node) {
	if n.key == key {
		if board != nil {
			return board, sc
		}
		return n, sc
	}
	if n.scroll && n.key != "" {
		sc, board = n, nil
	}
	if n.board() != nil && board == nil {
		board = n
	}
	for _, c := range n.children {
		if f, s := findInScroll(c, key, sc, board); f != nil {
			return f, s
		}
	}
	return nil, nil
}

// Handle routes ev to the tree and reports whether anything handled it and
// whether the window needs redrawing. Most programs call [Root.Dispatch]
// instead.
func (r *Root) Handle(ev input.Event) (handled, redraw bool) {
	if r.tree == nil {
		return false, false
	}
	if h, rd, ok := r.handleDrag(ev); ok {
		return h, rd
	}
	switch ev.Kind {
	case input.MouseMove:
		r.pointer, r.hasPointer = ev.Pos, true
		if r.dragKey != "" {
			if n := r.find(r.dragKey); n != nil && n.ext != nil {
				switch {
				case n.ext.onPointer != nil:
					n.ext.onPointer(n.innerEvent(ev), n.frame)
					return true, true
				case n.ext.onDrag != nil:
					n.ext.onDrag(n.innerPoint(ev.Pos), n.frame)
					return true, true
				case n.ext.board != nil:
					n.pointBoard(n.innerEvent(ev))
					return true, true
				}
			}
		}
		return true, r.setHover(r.hit(ev.Pos))
	case input.MouseLeave:
		r.hasPointer = false
		r.cursor = input.CursorDefault
		return true, r.setHover(nil)
	case input.MouseDown:
		r.pointer, r.hasPointer = ev.Pos, true
		dismissed := false
		if r.target(ev.Pos) == nil {
			dismissed = r.dismissTop()
			if ev.Button == input.ButtonLeft {
				return dismissed, dismissed
			}
		}
		if ev.Button == input.ButtonRight {
			if n := r.top(ev.Pos).contextAt(ev.Pos); n != nil {
				n.ext.onContext(ev.Pos)
				return true, true
			}
			return dismissed, dismissed
		}
		if ev.Button != input.ButtonLeft {
			return false, false
		}
		hit := r.hit(ev.Pos)
		r.press = keyOf(hit)
		r.hoverAt, r.tipWaker = now(), ""
		changed := false
		if hit == nil || hit.ext == nil || !hit.ext.keepFocus {
			changed = r.setFocus(keyOf(r.top(ev.Pos).focusAt(ev.Pos)), false)
		}
		if hit != nil && hit.ext != nil {
			switch {
			case hit.ext.onPointer != nil:
				r.dragKey = hit.key
				hit.ext.onPointer(hit.innerEvent(ev), hit.frame)
			case hit.ext.onDrag != nil:
				r.dragKey = hit.key
				hit.ext.onDrag(hit.innerPoint(ev.Pos), hit.frame)
			case hit.ext.board != nil:
				r.dragKey = hit.key
				hit.pointBoard(hit.innerEvent(ev))
			}
		}
		return r.press != "", r.press != "" || changed
	case input.MouseUp:
		if ev.Button != input.ButtonLeft || r.press == "" {
			return false, false
		}
		n := r.hit(ev.Pos)
		pressed := r.press
		r.press = ""
		dragged := r.dragKey != ""
		if dragged {
			if d := r.find(r.dragKey); d != nil && d.ext != nil {
				switch {
				case d.ext.onPointer != nil:
					d.ext.onPointer(d.innerEvent(ev), d.frame)
				case d.ext.onDrag == nil && d.ext.board != nil:
					dragged = d.ext.board.drag
				}
			}
		}
		r.dragKey = ""
		if n != nil && n.key == pressed && !dragged {
			if ev.Clicks == 2 && n.ext != nil && n.ext.onDouble != nil {
				n.ext.onDouble()
			} else if n.onClick != nil {
				n.onClick()
			}
		}
		return true, true
	case input.KeyDown, input.Compose, input.KeyUp, input.ModifierKey, input.Deactivate:
		if r.rawKey(ev) {
			return true, true
		}
		if ev.Kind == input.KeyDown || ev.Kind == input.Compose {
			return r.key(ev)
		}
	case input.Scroll:
		return r.scrollEvent(ev)
	case input.Magnify, input.Rotate, input.Swipe, input.SmartMagnify:
		h := r.top(ev.Pos).gesture(ev, ev.Pos)
		return h, h
	}
	return false, false
}

// WindowDragAt reports whether a press at p would drag the window, because
// it lands on a [Node.DragWindow] node.
func (r *Root) WindowDragAt(p geom.Point) bool {
	if r.tree == nil || r.hit(p) != nil || r.top(p) != r.tree {
		return false
	}
	return r.tree.dragAt(p)
}

// Cursor returns the pointer shape for what is under the pointer.
func (r *Root) Cursor() input.Cursor { return r.cursor }

// Tree returns the tree built for the last frame, or nil before the first.
func (r *Root) Tree() *Node { return r.tree }

// ScrollOffset returns how far the scrolling node with key is scrolled, in
// points from the top.
func (r *Root) ScrollOffset(key string) float32 { return float32(r.scroll[key]) }

// SetScrollOffset scrolls the node with key to off points from the top. The
// offset is clamped to the content at the next layout.
func (r *Root) SetScrollOffset(key string, off float32) {
	r.scroll[key] = float64(off)
	delete(r.glides, key)
}

func (r *Root) build() {
	prev := building
	a := &r.arenas[r.flip]
	r.flip ^= 1
	a.reset()
	a.far = r.access.on
	building = a
	r.reqs = r.reqs[:0]
	r.tree = r.view(&r.cx)
	r.markReveal(r.tree)
	r.tree.forget()
	space, deviceScale = 1, max(r.scale, 0.01)
	r.tree.place(geom.Rect{W: r.size.W, H: r.size.H}, r.scroll)
	r.placeLayers()
	a.finish()
	building = prev
	r.builds++
}

func (r *Root) setHover(n *Node) bool {
	r.cursor = cursorOf(n)
	k := keyOf(n)
	if k == r.hover {
		return false
	}
	r.hover, r.tipWaker = k, ""
	r.hoverAt = now()
	return true
}

func (n *Node) hit(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if h := n.children[i].hit(in); h != nil {
			return h
		}
	}
	if inside && n.key != "" && (n.onClick != nil || n.ext != nil && (n.ext.onDouble != nil || n.ext.onDrag != nil || n.ext.onPointer != nil || n.ext.draggable || n.ext.tooltip != "" || n.ext.board != nil)) {
		return n
	}
	return nil
}

func (n *Node) dragAt(p geom.Point) bool {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return false
	}
	if inside && n.drag {
		return true
	}
	in := n.inward(p)
	for _, c := range n.children {
		if c.dragAt(in) {
			return true
		}
	}
	return false
}

// scrollsAt appends the nodes under p that scroll, or have a handler for it, to
// out, the innermost first.
func (n *Node) scrollsAt(p geom.Point, out []*Node) []*Node {
	if !n.frame.Contains(p) {
		return out
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if s := n.children[i].scrollsAt(in, out); len(s) > len(out) {
			out = s
			break
		}
	}
	if n.key != "" && (n.scrolls() || n.handlesScroll()) {
		out = append(out, n)
	}
	return out
}

// gesture offers ev, at p in the points of n's frame, to n and what is in it.
func (n *Node) gesture(ev input.Event, p geom.Point) bool {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return false
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if n.children[i].gesture(ev, in) {
			return true
		}
	}
	if !inside || n.ext == nil {
		return false
	}
	return n.ext.onGesture != nil && n.ext.onGesture(n.innerEvent(ev)) || n.ext.board != nil && n.gestureBoard(ev, p)
}

func (n *Node) contextAt(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if c := n.children[i].contextAt(in); c != nil {
			return c
		}
	}
	if inside && n.ext != nil && n.ext.onContext != nil {
		return n
	}
	return nil
}

func keyOf(n *Node) string {
	if n == nil {
		return ""
	}
	return n.key
}

func cursorOf(n *Node) input.Cursor {
	if n == nil {
		return input.CursorDefault
	}
	return n.cursor
}

// Host is what a root needs from its window.
// [github.com/0xdsqr/gesso/platform.Window] implements it.
type Host interface {
	// Invalidate asks for a redraw soon.
	Invalidate()
	// RequestFrame asks for a redraw on the next display refresh.
	RequestFrame()
	// SetCursor changes the pointer shape.
	SetCursor(input.Cursor)
	// StartDrag moves the window with the pointer, reporting whether it
	// could.
	StartDrag() bool
	// TitleBarDoubleClick zooms or minimises the window, as the user's
	// settings say.
	TitleBarDoubleClick()
}

type waker interface {
	InvalidateAfter(d time.Duration)
}

// SetHost sets the window the root asks for redraws and frames. [Root.Dispatch]
// sets it too.
func (r *Root) SetHost(h Host) { r.host = h }

// SetClipboard sets the clipboard text fields copy to and paste from.
func (r *Root) SetClipboard(cb Clipboard) { r.clip = cb }

// Clipboard returns the clipboard set with [Root.SetClipboard].
func (cx *Ctx) Clipboard() Clipboard { return cx.r.clip }

// Dispatch handles ev and then does what the window needs: drags or zooms it
// for presses on [Node.DragWindow] nodes, asks for a redraw, and updates the
// cursor. It returns whether the event was handled. Call it from the
// window's Event callback.
func (r *Root) Dispatch(ev input.Event, h Host) bool {
	r.host = h
	handled, redraw := r.Handle(ev)
	if !handled && ev.Kind == input.MouseDown && ev.Button == input.ButtonLeft && r.WindowDragAt(ev.Pos) {
		if ev.Clicks == 2 {
			h.TitleBarDoubleClick()
		} else {
			h.StartDrag()
		}
		handled = true
	}
	if redraw {
		h.Invalidate()
	}
	h.SetCursor(r.Cursor())
	return handled
}
