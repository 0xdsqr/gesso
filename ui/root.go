package ui

import (
	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/theme"
)

type Root struct {
	view  func(*Ctx) *Node
	cx    Ctx
	theme *theme.Theme
	tree  *Node
	size  geom.Size

	pointer    geom.Point
	hasPointer bool
	hover      string
	press      string
	cursor     input.Cursor
	scroll     scrollOffsets
	reveal     string

	focus        string
	focusVisible bool
	path         []*Node
	keys         []string
}

type Ctx struct{ r *Root }

func (cx *Ctx) Hovered(key string) bool { return key != "" && cx.r.hover == key }

func (cx *Ctx) Pressed(key string) bool { return key != "" && cx.r.press == key }

func (cx *Ctx) Size() geom.Size { return cx.r.size }

func (cx *Ctx) Theme() *theme.Theme {
	if cx.r.theme == nil {
		cx.r.theme = theme.Dark(theme.Fallback())
	}
	return cx.r.theme
}

func (r *Root) SetTheme(t *theme.Theme) { r.theme = t }

func (r *Root) Theme() *theme.Theme { return r.cx.Theme() }

func NewRoot(view func(*Ctx) *Node) *Root {
	r := &Root{view: view, scroll: scrollOffsets{}}
	r.cx.r = r
	return r
}

func (r *Root) Draw(c *gfx.Canvas) {
	r.size = c.Size()
	r.build()

	if r.hasPointer {
		if n := r.tree.hit(r.pointer); keyOf(n) != r.hover {
			r.hover = keyOf(n)
			r.build()
		}
		r.cursor = cursorOf(r.tree.hit(r.pointer))
	}
	if r.reveal != "" {
		if r.revealNow(r.reveal) {
			r.build()
		}
		r.reveal = ""
	}
	r.tree.Paint(c)
	r.paintFocus(c)
}

func (r *Root) Reveal(key string) { r.reveal = key }

func (r *Root) revealNow(key string) bool {
	n, sc := findInScroll(r.tree, key, nil)
	if n == nil || sc == nil {
		return false
	}
	view := sc.frame.Inset(sc.pad)
	off := r.scroll[sc.key]
	switch {
	case n.frame.Y < view.Y:
		off -= view.Y - n.frame.Y
	case n.frame.MaxY() > view.MaxY():
		off += n.frame.MaxY() - view.MaxY()
	default:
		return false
	}
	r.scroll[sc.key] = min(max(off, 0), sc.scrollMax)
	return true
}

func findInScroll(n *Node, key string, sc *Node) (*Node, *Node) {
	if n.scroll && n.key != "" {
		sc = n
	}
	if n.key == key {
		return n, sc
	}
	for _, c := range n.children {
		if f, s := findInScroll(c, key, sc); f != nil {
			return f, s
		}
	}
	return nil, nil
}

func (r *Root) Handle(ev input.Event) (handled, redraw bool) {
	if r.tree == nil {
		return false, false
	}
	switch ev.Kind {
	case input.MouseMove:
		r.pointer, r.hasPointer = ev.Pos, true
		return true, r.setHover(r.tree.hit(ev.Pos))
	case input.MouseLeave:
		r.hasPointer = false
		r.cursor = input.CursorDefault
		return true, r.setHover(nil)
	case input.MouseDown:
		if ev.Button != input.ButtonLeft {
			return false, false
		}
		r.pointer, r.hasPointer = ev.Pos, true
		r.press = keyOf(r.tree.hit(ev.Pos))
		changed := r.setFocus(keyOf(r.tree.focusAt(ev.Pos)), false)
		return r.press != "", r.press != "" || changed
	case input.MouseUp:
		if ev.Button != input.ButtonLeft || r.press == "" {
			return false, false
		}
		n := r.tree.hit(ev.Pos)
		pressed := r.press
		r.press = ""
		if n != nil && n.key == pressed {
			if ev.Clicks == 2 && n.ext != nil && n.ext.onDouble != nil {
				n.ext.onDouble()
			} else {
				n.onClick()
			}
		}
		return true, true
	case input.KeyDown:
		return r.key(ev)
	case input.Scroll:
		n := r.tree.scrollAt(ev.Pos)
		if n == nil {
			return false, false
		}
		old := r.scroll[n.key]
		off := min(max(old-ev.Delta.Y, 0), n.scrollMax)
		r.scroll[n.key] = off
		return true, off != old
	}
	return false, false
}

func (r *Root) WindowDragAt(p geom.Point) bool {
	if r.tree == nil || r.tree.hit(p) != nil {
		return false
	}
	return r.tree.dragAt(p)
}

func (r *Root) Cursor() input.Cursor { return r.cursor }

func (r *Root) Tree() *Node { return r.tree }

func (r *Root) ScrollOffset(key string) float32 { return r.scroll[key] }

func (r *Root) SetScrollOffset(key string, off float32) { r.scroll[key] = off }

func (r *Root) build() {
	r.tree = r.view(&r.cx)
	r.tree.forget()
	r.tree.place(geom.Rect{W: r.size.W, H: r.size.H}, r.scroll)
}

func (r *Root) setHover(n *Node) bool {
	r.cursor = cursorOf(n)
	k := keyOf(n)
	if k == r.hover {
		return false
	}
	r.hover = k
	return true
}

func (n *Node) hit(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if h := n.children[i].hit(p); h != nil {
			return h
		}
	}
	if inside && n.onClick != nil && n.key != "" {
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
	for _, c := range n.children {
		if c.dragAt(p) {
			return true
		}
	}
	return false
}

func (n *Node) scrollAt(p geom.Point) *Node {
	if !n.frame.Contains(p) {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if s := n.children[i].scrollAt(p); s != nil {
			return s
		}
	}
	if n.scroll && n.key != "" && n.scrollMax > 0 {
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

type Host interface {
	Invalidate()
	RequestFrame()
	SetCursor(input.Cursor)
	StartDrag() bool
	TitleBarDoubleClick()
}

func (r *Root) Dispatch(ev input.Event, h Host) bool {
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
