package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// Focused reports whether the node with key has keyboard focus.
func (cx *Ctx) Focused(key string) bool { return key != "" && cx.r.focus == key }

// FocusWithin reports whether the node with key, or something in it, has
// keyboard focus. It goes by the last tree built, so a node takes a frame to
// count.
func (cx *Ctx) FocusWithin(key string) bool {
	r := cx.r
	if key == "" || r.focus == "" || r.tree == nil {
		return false
	}
	if r.focus == key {
		return true
	}
	n := r.find(key)
	return n != nil && n.Find(r.focus) != nil
}

// FocusVisible reports whether the node with key has focus that came from
// the keyboard, so a focus ring should show.
func (cx *Ctx) FocusVisible(key string) bool { return cx.Focused(key) && cx.r.focusVisible }

// Focus gives keyboard focus to the node with key, shows its focus ring, and
// scrolls it into view. Focus is dropped when the node stops being built.
func (r *Root) Focus(key string) { r.setFocus(key, true) }

// Blur removes keyboard focus.
func (r *Root) Blur() { r.setFocus("", false) }

// FocusedKey returns the key of the focused node, or "".
func (r *Root) FocusedKey() string { return r.focus }

func (r *Root) setFocus(key string, visible bool) bool {
	if r.focus != key && r.focus != "" {
		if n := r.find(r.focus); n != nil {
			if f := n.field(); f != nil {
				f.unmark()
			}
		}
		r.composing = nil
	}
	changed := r.focus != key || r.focusVisible != visible
	r.focus, r.focusVisible = key, visible && key != ""
	if changed && key != "" && visible {
		r.reveal = key
	}
	return changed
}

// keepFocus drops focus from a node that is no longer built, ending any
// composition in its text field.
func (r *Root) keepFocus() {
	if r.focus == "" {
		return
	}
	if n := r.find(r.focus); n != nil {
		if r.composing != nil && n.field() != r.composing {
			// Another text field has taken the place of the one being
			// composed in.
			r.composing.unmark()
			r.composing = nil
		}
		return
	}
	if r.composing != nil {
		r.composing.unmark()
	}
	r.focus, r.focusVisible, r.composing = "", false, nil
}

// focusPath sets r.path to the path from a root to the focused node, or
// empties it when nothing has focus or an overlay that blocks the tree, such
// as a modal, is above the focused node.
func (r *Root) focusPath() {
	if cap(r.path) < 64 {
		r.path = make([]*Node, 0, 64)
	}
	r.path = r.path[:0]
	if r.focus == "" {
		return
	}
	for i := len(r.layers) - 1; i >= 0; i-- {
		l := r.layers[i]
		if r.path = l.node.pathTo(r.focus, r.path); len(r.path) > 0 || l.blocks() {
			return
		}
	}
	r.path = r.tree.pathTo(r.focus, r.path)
}

// rawKey offers ev to the focused node's OnRawKey handler.
func (r *Root) rawKey(ev input.Event) bool {
	r.focusPath()
	if len(r.path) == 0 {
		return false
	}
	e := r.path[len(r.path)-1].ext
	return e != nil && e.onRawKey != nil && e.onRawKey(ev)
}

func (r *Root) key(ev input.Event) (handled, redraw bool) {
	r.focusPath()
	if ev.Kind == input.Compose && len(r.path) > 0 {
		r.composing = r.path[len(r.path)-1].field()
	}
	if len(r.path) == 0 {
		// Every layer down to the first that keeps keys from those below gets
		// a turn, the topmost first.
		at := len(r.layers) - 1
		for at >= 0 && !r.layers[at].blocks() {
			at--
		}
		if at < 0 {
			r.path = append(r.path, r.tree)
			at = 0
		}
		for ; at < len(r.layers); at++ {
			if !r.layers[at].passive {
				r.path = append(r.path, r.layers[at].node)
			}
		}
	}
	for i := len(r.path) - 1; i >= 0; i-- {
		e := r.path[i].ext
		if e == nil {
			continue
		}
		if e.onKey != nil && e.onKey(ev) {
			r.revealCaret = true
			return true, true
		}
		for _, s := range e.shortcuts {
			if s.key == ev.Key && s.mods == ev.Mods {
				s.run()
				return true, true
			}
		}
	}
	switch {
	case ev.Key == input.KeyTab && ev.Mods&^input.Shift == 0:
		r.moveFocus(ev.Mods&input.Shift != 0)
		return true, true
	case ev.Key == input.KeyEscape && ev.Mods == 0 && r.dismissTop():
		return true, true
	case ev.Key == input.KeyEscape && ev.Mods == 0 && r.focus != "":
		r.Blur()
		return true, true
	case (ev.Key == input.KeyEnter || ev.Key == input.KeySpace) && ev.Mods == 0 && r.focus != "":
		if n := r.path[len(r.path)-1]; n.key == r.focus && n.onClick != nil {
			n.onClick()
			return true, true
		}
	case ev.Mods == 0 && r.focus != "":
		if n := r.path[len(r.path)-1]; n.key == r.focus && n.scroll && r.scrollKey(n, ev.Key) {
			return true, true
		}
	}
	return false, false
}

// scrollKey scrolls a focused scrolling node by a line for the arrow keys, by
// a page for Page Up and Page Down, and to either end for Home and End.
func (r *Root) scrollKey(n *Node, k input.Key) bool {
	line := 40.0
	if n.list != nil {
		line = float64(n.list.rowH + n.gap)
	}
	page := max(float64(n.frame.Inset(n.pad).H)-line, line)
	off := r.scroll[n.key]
	switch k {
	case input.KeyArrowUp:
		off -= line
	case input.KeyArrowDown:
		off += line
	case input.KeyPageUp:
		off -= page
	case input.KeyPageDown:
		off += page
	case input.KeyHome:
		off = 0
	case input.KeyEnd:
		off = n.scrollMax
	default:
		return false
	}
	delete(r.glides, n.key)
	r.scroll[n.key] = min(max(off, 0), n.scrollMax)
	return true
}

func (r *Root) moveFocus(back bool) {
	scope := r.tree
	for i := len(r.layers) - 1; i >= 0; i-- {
		if l := r.layers[i]; l.blocks() {
			scope = l.node
			break
		}
	}
	r.keys = scope.focusables(r.keys[:0])
	keys := r.keys
	if len(keys) == 0 {
		return
	}
	at := -1
	for i, k := range keys {
		if k == r.focus {
			at = i
			break
		}
	}
	switch {
	case at < 0 && back:
		at = len(keys) - 1
	case at < 0:
		at = 0
	case back:
		at = (at + len(keys) - 1) % len(keys)
	default:
		at = (at + 1) % len(keys)
	}
	r.setFocus(keys[at], true)
}

func (r *Root) paintFocus(c *gfx.Canvas, root *Node) {
	if !r.focusVisible || r.focus == "" {
		return
	}
	n, clip, ok := root.findClipped(r.focus, geom.Rect{W: r.size.W, H: r.size.H})
	if !ok || !n.focus {
		return
	}
	t := r.Theme()
	w := t.Size.Focus
	c.PushClip(clip)
	c.StrokeRoundRect(n.Frame().Inset(geom.All(-w)), n.radius*n.shown()+w, w, t.Color.Focus)
	c.PopClip()
}

func (n *Node) pathTo(key string, path []*Node) []*Node {
	path = append(path, n)
	if n.key == key {
		return path
	}
	for _, c := range n.children {
		if p := c.pathTo(key, path); len(p) > len(path) && p[len(p)-1].key == key {
			return p
		}
	}
	return path[:len(path)-1]
}

func (n *Node) focusables(keys []string) []string {
	if n.focus && n.key != "" && !n.frame.Empty() {
		keys = append(keys, n.key)
	}
	for _, c := range n.children {
		keys = c.focusables(keys)
	}
	return keys
}

func (n *Node) focusAt(p geom.Point) *Node {
	inside := n.frame.Contains(p)
	if n.clip && !inside {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if f := n.children[i].focusAt(in); f != nil {
			return f
		}
	}
	if inside && n.focus && n.key != "" {
		return n
	}
	return nil
}

// findClipped finds the node with key and what clips it. Both rectangles are in
// the points of the window.
func (n *Node) findClipped(key string, clip geom.Rect) (*Node, geom.Rect, bool) {
	if n.key == key {
		return n, clip, true
	}
	if n.clip {
		clip = clip.Intersect(n.Frame())
	}
	for _, c := range n.children {
		if f, cl, ok := c.findClipped(key, clip); ok {
			return f, cl, true
		}
	}
	return nil, clip, false
}
