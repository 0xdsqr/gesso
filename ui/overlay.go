package ui

import (
	"time"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
)

type Placement uint8

const (
	Below Placement = iota
	BelowEnd
	BelowCenter
	Above
	RightOf
	Centered
)

type Overlay struct {
	Anchor     string
	At         geom.Rect
	Place      Placement
	Gap        float32
	MinWidth   float32
	MatchWidth bool
	Modal      bool
	OnDismiss  func()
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

const (
	overlayMargin = 8
	tooltipDelay  = 600 * time.Millisecond
)

func (cx *Ctx) Overlay(o Overlay, build func() *Node) {
	cx.r.reqs = append(cx.r.reqs, overlayReq{o: o, build: build})
}

func (cx *Ctx) Open(key string) bool { return cx.r.open[key] }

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
		anchor = n.frame
	}
	n := q.build()
	if n == nil {
		return
	}
	n.forget()
	w := max(n.intrinsic().W, q.o.MinWidth)
	if q.o.MatchWidth {
		w = max(w, anchor.W)
	}
	if n.width > 0 {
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
	if wait := tooltipDelay - time.Since(r.hoverAt); wait > 0 {
		if w, ok := r.host.(waker); ok && r.tipWaker != r.hover {
			r.tipWaker = r.hover
			w.InvalidateAfter(wait + time.Millisecond)
		}
		return
	}
	t := r.Theme()
	tip := n.ext.tooltip
	r.placeLayer(overlayReq{
		o: Overlay{At: n.frame, Place: BelowCenter, Gap: 6},
		build: func() *Node {
			return Row(Label(tip, t.Type.Small, t.Color.Text)).H(24).Pad(geom.Sym(0, t.Space.S)).Align(Center).
				Radius(t.Radius.M).Bg(t.Color.Raised).Border(1, t.Color.Border).Shadow(t.Color.Shadow, 10, 3)
		},
		passive: true,
	})
}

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
		if l.dismiss != nil || l.modal {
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

func (r *Root) dismissTop() bool {
	for i := len(r.layers) - 1; i >= 0; i-- {
		if l := r.layers[i]; !l.passive && l.dismiss != nil {
			l.dismiss()
			return true
		}
	}
	return false
}

func (n *Node) Shadow(col gfx.Color, blur, dy float32) *Node {
	e := n.extra()
	e.shadow, e.shadowBlur, e.shadowY = col, blur, dy
	return n
}

func (n *Node) Tooltip(s string) *Node { n.extra().tooltip = s; return n }

func (n *Node) OnContextMenu(fn func(p geom.Point)) *Node { n.extra().onContext = fn; return n }
