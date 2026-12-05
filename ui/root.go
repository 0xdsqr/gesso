package ui

import (
	"time"

	"github.com/0xdsqr/gesso/anim"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
)

type Root struct {
	view   func(*Ctx) *Node
	cx     Ctx
	arenas [2]arena
	flip   int
	theme  *theme.Theme
	tree   *Node
	size   geom.Size

	pointer    geom.Point
	hasPointer bool
	hover      string
	hoverAt    time.Time
	press      string
	cursor     input.Cursor
	scroll     scrollOffsets
	reveal     string

	focus        string
	focusVisible bool
	path         []*Node
	keys         []string

	host      Host
	clip      Clipboard
	dragKey   string
	anims     map[string]*animEntry
	animGen   uint32
	animating bool

	reqs     []overlayReq
	layers   []layer
	open     map[string]bool
	tipWaker string
	states   map[string]*stateEntry
	glides   map[string]*anim.Value
	dnd      dragState
	dmg      damage
	bg       gfx.Color
	hasBg    bool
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
	r := &Root{view: view, scroll: scrollOffsets{}, arenas: newArenas()}
	r.cx.r = r
	return r
}

func (r *Root) Draw(c *gfx.Canvas) {
	r.size = c.Size()
	r.animGen++
	r.animating = false
	r.glide()
	r.build()

	if r.hasPointer {
		if n := r.hit(r.pointer); keyOf(n) != r.hover {
			r.setHover(n)
			r.build()
		}
		r.cursor = cursorOf(r.hit(r.pointer))
	}
	if r.reveal != "" {
		if r.revealNow(r.reveal) {
			r.build()
		}
		r.reveal = ""
	}
	c.Damage = geom.Rect{}
	for _, dirty := range r.damaged(c) {
		c.Damage = union(c.Damage, dirty)
		c.PushClip(dirty)
		c.FillRect(dirty, r.background())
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
	if len(r.glides) > 0 {
		r.animating = true
	}
	if r.animating && r.host != nil {
		r.host.RequestFrame()
	}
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
					n.ext.onPointer(ev, n.frame)
					return true, true
				case n.ext.onDrag != nil:
					n.ext.onDrag(ev.Pos, n.frame)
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
		r.hoverAt = time.Now()
		changed := r.setFocus(keyOf(r.top(ev.Pos).focusAt(ev.Pos)), false)
		if hit != nil && hit.ext != nil {
			switch {
			case hit.ext.onPointer != nil:
				r.dragKey = hit.key
				hit.ext.onPointer(ev, hit.frame)
			case hit.ext.onDrag != nil:
				r.dragKey = hit.key
				hit.ext.onDrag(ev.Pos, hit.frame)
			}
		}
		return r.press != "" || changed, r.press != "" || changed
	case input.MouseUp:
		if ev.Button != input.ButtonLeft || r.press == "" {
			return false, false
		}
		n := r.hit(ev.Pos)
		pressed := r.press
		r.press = ""
		dragged := r.dragKey != ""
		if dragged {
			if d := r.find(r.dragKey); d != nil && d.ext != nil && d.ext.onPointer != nil {
				d.ext.onPointer(ev, d.frame)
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
	case input.KeyDown, input.Compose:
		return r.key(ev)
	case input.Scroll:
		n := r.top(ev.Pos).scrollAt(ev.Pos)
		if n == nil {
			return false, false
		}
		return true, r.scrollBy(n, ev)
	case input.Magnify, input.Rotate, input.Swipe, input.SmartMagnify:
		h := r.top(ev.Pos).gesture(ev)
		return h, h
	}
	return false, false
}

func (r *Root) WindowDragAt(p geom.Point) bool {
	if r.tree == nil || r.hit(p) != nil || r.top(p) != r.tree {
		return false
	}
	return r.tree.dragAt(p)
}

func (r *Root) Cursor() input.Cursor { return r.cursor }

func (r *Root) Tree() *Node { return r.tree }

func (r *Root) ScrollOffset(key string) float32 { return r.scroll[key] }

func (r *Root) SetScrollOffset(key string, off float32) { r.scroll[key] = off }

func (r *Root) build() {
	prev := building
	a := &r.arenas[r.flip]
	r.flip ^= 1
	a.reset()
	building = a
	r.reqs = r.reqs[:0]
	r.tree = r.view(&r.cx)
	r.tree.forget()
	r.tree.place(geom.Rect{W: r.size.W, H: r.size.H}, r.scroll)
	r.placeLayers()
	a.finish()
	building = prev
}

func (r *Root) setHover(n *Node) bool {
	r.cursor = cursorOf(n)
	k := keyOf(n)
	if k == r.hover {
		return false
	}
	r.hover = k
	r.hoverAt = time.Now()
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
	if inside && n.key != "" && (n.onClick != nil || n.ext != nil && (n.ext.onDrag != nil || n.ext.onPointer != nil || n.ext.draggable || n.ext.tooltip != "")) {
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

func (n *Node) gesture(ev input.Event) bool {
	inside := n.frame.Contains(ev.Pos)
	if n.clip && !inside {
		return false
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if n.children[i].gesture(ev) {
			return true
		}
	}
	return inside && n.ext != nil && n.ext.onGesture != nil && n.ext.onGesture(ev)
}

func (n *Node) contextAt(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if c := n.children[i].contextAt(p); c != nil {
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

type Host interface {
	Invalidate()
	RequestFrame()
	SetCursor(input.Cursor)
	StartDrag() bool
	TitleBarDoubleClick()
}

type waker interface {
	InvalidateAfter(d time.Duration)
}

func (r *Root) SetHost(h Host) { r.host = h }

func (r *Root) SetClipboard(cb Clipboard) { r.clip = cb }

func (cx *Ctx) Clipboard() Clipboard { return cx.r.clip }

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
