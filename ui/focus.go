package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// Focused reports whether the node with key has keyboard focus.
func (cx *Ctx) Focused(key string) bool { return key != "" && cx.r.focus == key }

// FocusVisible reports whether the node with key has focus that came from
// the keyboard, so a focus ring should show.
func (cx *Ctx) FocusVisible(key string) bool { return cx.Focused(key) && cx.r.focusVisible }

// Focus gives keyboard focus to the node with key, shows its focus ring, and
// scrolls it into view.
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
	}
	changed := r.focus != key || r.focusVisible != visible
	r.focus, r.focusVisible = key, visible && key != ""
	if changed && key != "" && visible {
		r.reveal = key
	}
	return changed
}

func (r *Root) key(ev input.Event) (handled, redraw bool) {
	if cap(r.path) < 64 {
		r.path = make([]*Node, 0, 64)
	}
	r.path = r.path[:0]
	if r.focus != "" {
		for i := len(r.layers) - 1; i >= 0 && len(r.path) == 0; i-- {
			r.path = r.layers[i].node.pathTo(r.focus, r.path)
		}
		if len(r.path) == 0 {
			r.path = r.tree.pathTo(r.focus, r.path)
		}
	}
	if len(r.path) == 0 {
		root := r.tree
		for i := len(r.layers) - 1; i >= 0; i-- {
			if !r.layers[i].passive {
				root = r.layers[i].node
				break
			}
		}
		r.path = append(r.path, root)
	}
	for i := len(r.path) - 1; i >= 0; i-- {
		e := r.path[i].ext
		if e == nil {
			continue
		}
		if e.onKey != nil && e.onKey(ev) {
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
	}
	return false, false
}

func (r *Root) moveFocus(back bool) {
	scope := r.tree
	for i := len(r.layers) - 1; i >= 0; i-- {
		if l := r.layers[i]; !l.passive && (l.dismiss != nil || l.modal) {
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
	c.StrokeRoundRect(n.frame.Inset(geom.All(-w)), n.radius+w, w, t.Color.Focus)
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
	for i := len(n.children) - 1; i >= 0; i-- {
		if f := n.children[i].focusAt(p); f != nil {
			return f
		}
	}
	if inside && n.focus && n.key != "" {
		return n
	}
	return nil
}

func (n *Node) findClipped(key string, clip geom.Rect) (*Node, geom.Rect, bool) {
	if n.key == key {
		return n, clip, true
	}
	if n.clip {
		clip = clip.Intersect(n.frame)
	}
	for _, c := range n.children {
		if f, cl, ok := c.findClipped(key, clip); ok {
			return f, cl, true
		}
	}
	return nil, clip, false
}
