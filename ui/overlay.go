package ui

import (
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// Placement is where an overlay goes relative to its anchor. Overlays that
// would run off the window flip to the other side, and are kept inside it.
type Placement uint8

const (
	// Below places the overlay under the anchor, aligned to its left edge.
	Below Placement = iota
	// BelowEnd places the overlay under the anchor, aligned to its right edge.
	BelowEnd
	// BelowCenter places the overlay under the anchor, centred on it.
	BelowCenter
	// Above places the overlay over the anchor, aligned to its left edge.
	Above
	// RightOf places the overlay beside the anchor's right edge, aligned to its
	// top, as for submenus.
	RightOf
	// Centered places the overlay in the middle of the window, as for dialogs.
	Centered
)

// Overlay configures a layer drawn above the tree, such as a menu, popover
// or dialog.
type Overlay struct {
	// Anchor is the key of the node to place the overlay against. If set and no
	// such node exists, the overlay is not shown.
	Anchor string
	// At is the rectangle to place the overlay against when Anchor is empty,
	// such as the pointer position for a context menu.
	At geom.Rect
	// Place is where the overlay goes relative to the anchor.
	Place Placement
	// Gap is the space between the anchor and the overlay.
	Gap float32
	// MinWidth is the narrowest the overlay may be.
	MinWidth float32
	// MatchWidth makes the overlay at least as wide as the anchor.
	MatchWidth bool
	// Modal dims the window behind the overlay and blocks clicks, keys and Tab
	// from reaching it, even when a node behind it has focus.
	Modal bool
	// OnDismiss makes the overlay dismissable: it is called for a click outside
	// the overlay or Escape. The dismissing click does not reach the tree, and
	// keys and Tab stay within the overlay. Without it the overlay stays until
	// the view stops asking for it.
	OnDismiss func()
}

type overlayReq struct {
	o       Overlay
	build   func() *Node
	passive bool
}

type layer struct {
	node    *Node
	dismiss func()
	modal   bool
	passive bool
}

// blocks reports whether the layer keeps clicks, Tab and keys from what is
// below it.
func (l layer) blocks() bool { return !l.passive && (l.dismiss != nil || l.modal) }

const (
	overlayMargin = 8
	tooltipDelay  = 600 * time.Millisecond
)

// Overlay shows the node returned by build as a layer above the tree for
// this frame. Ask for it every frame it should stay open; [Ctx.Open] is a
// convenient place to remember that.
func (cx *Ctx) Overlay(o Overlay, build func() *Node) {
	cx.r.reqs = append(cx.r.reqs, overlayReq{o: o, build: build})
}

// Open reports whether the popup with key is open.
func (cx *Ctx) Open(key string) bool { return cx.r.open[key] }

// SetOpen opens or closes the popup with key and asks for a redraw.
func (cx *Ctx) SetOpen(key string, open bool) {
	r := cx.r
	if r.open == nil {
		r.open = map[string]bool{}
	}
	if open {
		r.open[key] = true
	} else {
		delete(r.open, key)
	}
	if r.host != nil {
		r.host.Invalidate()
	}
}

// Focus gives keyboard focus to the node with key, keeping the focus ring
// shown or hidden as it is.
func (cx *Ctx) Focus(key string) { cx.r.setFocus(key, cx.r.focusVisible) }

func (r *Root) placeLayers() {
	r.layers = r.layers[:0]
	for i := 0; i < len(r.reqs); i++ {
		r.placeLayer(r.reqs[i])
	}
	r.placeTooltip()
}

func (r *Root) placeLayer(q overlayReq) {
	anchor := q.o.At
	if q.o.Anchor != "" {
		n := r.find(q.o.Anchor)
		if n == nil {
			return
		}
		anchor = n.Frame()
	}
	n := q.build()
	if n == nil {
		return
	}
	r.markReveal(n)
	n.forget()
	w := max(n.intrinsic().W, q.o.MinWidth)
	if q.o.MatchWidth {
		w = max(w, anchor.W)
	}
	if n.fixedW {
		w = n.width
	}
	win := geom.Rect{W: r.size.W, H: r.size.H}
	w = min(w, max(win.W-2*overlayMargin, 0))
	h := min(n.heightFor(w), max(win.H-2*overlayMargin, 0))
	gap := q.o.Gap
	var x, y float32
	switch q.o.Place {
	case BelowEnd:
		x, y = anchor.MaxX()-w, anchor.MaxY()+gap
	case BelowCenter:
		x, y = anchor.X+(anchor.W-w)/2, anchor.MaxY()+gap
	case Above:
		x, y = anchor.X, anchor.Y-gap-h
	case RightOf:
		x, y = anchor.MaxX()+gap, anchor.Y
	case Centered:
		x, y = (win.W-w)/2, (win.H-h)/2
	default:
		x, y = anchor.X, anchor.MaxY()+gap
	}
	switch q.o.Place {
	case Below, BelowEnd, BelowCenter:
		if y+h > win.H-overlayMargin && anchor.Y-gap-h >= overlayMargin {
			y = anchor.Y - gap - h
		}
	case Above:
		if y < overlayMargin && anchor.MaxY()+gap+h <= win.H-overlayMargin {
			y = anchor.MaxY() + gap
		}
	case RightOf:
		if x+w > win.W-overlayMargin && anchor.X-gap-w >= overlayMargin {
			x = anchor.X - gap - w
		}
	}
	x = min(max(x, overlayMargin), win.W-overlayMargin-w)
	y = min(max(y, overlayMargin), win.H-overlayMargin-h)
	n.place(geom.Rect{X: x, Y: y, W: w, H: h}, r.scroll)
	r.layers = append(r.layers, layer{node: n, dismiss: q.o.OnDismiss, modal: q.o.Modal, passive: q.passive})
}

func (r *Root) placeTooltip() {
	if r.hover == "" || r.press != "" {
		return
	}
	n := r.find(r.hover)
	if n == nil || n.ext == nil || n.ext.tooltip == "" {
		return
	}
	if wait := tooltipDelay - now().Sub(r.hoverAt); wait > 0 {
		if w, ok := r.host.(waker); ok && r.tipWaker != r.hover {
			r.tipWaker = r.hover
			w.InvalidateAfter(wait + time.Millisecond)
		}
		return
	}
	t := r.Theme()
	tip := n.ext.tooltip
	r.placeLayer(overlayReq{
		o: Overlay{At: n.Frame(), Place: BelowCenter, Gap: 6},
		build: func() *Node {
			return Row(Label(tip, t.Type.Small, t.Color.Text)).H(24).Pad(geom.Sym(0, t.Space.S)).Align(Center).
				Radius(t.Radius.M).Bg(t.Color.Raised).Border(1, t.Color.Border).Shadow(t.Color.Shadow, 10, 3)
		},
		passive: true,
	})
}

// Find returns the node with key in the overlays, topmost first, or the
// tree, or nil.
func (r *Root) Find(key string) *Node { return r.find(key) }

func (r *Root) find(key string) *Node {
	for i := len(r.layers) - 1; i >= 0; i-- {
		if n := r.layers[i].node.Find(key); n != nil {
			return n
		}
	}
	if r.tree == nil {
		return nil
	}
	return r.tree.Find(key)
}

func (r *Root) target(p geom.Point) *Node {
	for i := len(r.layers) - 1; i >= 0; i-- {
		l := r.layers[i]
		if l.passive {
			continue
		}
		if l.node.frame.Contains(p) {
			return l.node
		}
		if l.blocks() {
			return nil
		}
	}
	return r.tree
}

func (r *Root) top(p geom.Point) *Node {
	if t := r.target(p); t != nil {
		return t
	}
	return &Node{}
}

func (r *Root) hit(p geom.Point) *Node {
	t := r.target(p)
	if t == nil {
		return nil
	}
	return t.hit(p)
}

// dismissTop dismisses the topmost layer that can be, unless a modal that
// cannot is above it, and reports whether there was one.
func (r *Root) dismissTop() bool {
	for i := len(r.layers) - 1; i >= 0; i-- {
		l := r.layers[i]
		if !l.passive && l.dismiss != nil {
			l.dismiss()
			return true
		}
		if l.blocks() {
			return false // a modal that must be answered
		}
	}
	return false
}

// Shadow draws a soft shadow of col under the node, blur points soft and
// moved down by dy.
func (n *Node) Shadow(col gfx.Color, blur, dy float32) *Node {
	e := n.extra()
	e.shadow, e.shadowBlur, e.shadowY = col, blur, dy
	return n
}

// Tooltip shows s in a small label under the node after the pointer rests on
// it. The node needs a key.
func (n *Node) Tooltip(s string) *Node { n.extra().tooltip = s; return n }

// OnContextMenu calls fn with the pointer position on a right click over the
// node.
func (n *Node) OnContextMenu(fn func(p geom.Point)) *Node { n.extra().onContext = fn; return n }
