package ui

import (
	"slices"
	"time"

	"github.com/0xdsqr/gesso/anim"
	"github.com/0xdsqr/gesso/input"
)

const glideFor = 160 * time.Millisecond

func (r *Root) scrollBy(n *Node, ev input.Event) bool {
	if ev.Delta.Y == 0 {
		return false
	}
	ev = n.innerEvent(ev)
	old := r.scroll[n.key]
	if ev.Precise {
		delete(r.glides, n.key)
		off := min(max(old-float64(ev.Delta.Y), 0), n.scrollMax)
		r.scroll[n.key] = off
		return off != old
	}
	if r.glides == nil {
		r.glides = map[string]*glide{}
	}
	g := r.glides[n.key]
	if g == nil {
		g = &glide{to: old}
		r.glides[n.key] = g
	}
	g.to = min(max(g.to-float64(ev.Delta.Y), 0), n.scrollMax)
	g.left = anim.At(float32(old - g.to))
	g.left.Set(0, now(), glideFor)
	return g.to != old
}

// glide is a smooth scroll to an offset, with the distance left to go.
type glide struct {
	to   float64
	left anim.Value
}

// canScroll reports whether n can move by the vertical distance dy, counting
// where a smooth scroll is already taking it.
func (r *Root) canScroll(n *Node, dy float32) bool {
	off := r.scroll[n.key]
	if g := r.glides[n.key]; g != nil {
		off = g.to
	}
	return dy > 0 && off > 0 || dy < 0 && off < n.scrollMax
}

func (n *Node) scrolls() bool { return n.scroll && n.scrollMax > 0 }

func (n *Node) handlesScroll() bool {
	return n.ext != nil && (n.ext.onScroll != nil || n.ext.board != nil)
}

// takeScroll offers a scroll to n's handler and then, if it is one, the board.
func (n *Node) takeScroll(ev input.Event) bool {
	ev = n.innerEvent(ev)
	return n.ext.onScroll != nil && n.ext.onScroll(ev, n.frame) || n.ext.board != nil && n.scrollBoard(ev)
}

// scrollEvent gives a scroll to the innermost node under the pointer that has a
// use for it: one whose handler takes it, or that can still move that way. If
// there is none it goes to the innermost that scrolls. A trackpad scroll and
// its momentum stay with the node they started on.
func (r *Root) scrollEvent(ev input.Event) (handled, redraw bool) {
	if !ev.Momentum {
		r.zooming = false
	}
	if r.zooming || r.zoomScroll(ev) {
		return true, !ev.Momentum
	}
	top := r.top(ev.Pos)
	if ev.Phase == input.PhaseBegan && !ev.Momentum {
		r.scrolling = ""
	}
	var declined *Node
	if r.scrolling != "" && (ev.Phase != input.PhaseNone || ev.Momentum) {
		if n := top.Find(r.scrolling); n != nil {
			if n.handlesScroll() {
				if n.takeScroll(ev) {
					return true, true
				}
				declined = n
			} else if n.scroll {
				return true, r.scrollBy(n, ev)
			}
		}
	}
	r.under = top.scrollsAt(ev.Pos, r.under[:0])
	// A scroll to the side is of no use to what scrolls up and down, if there is
	// a board around it.
	sideways := abs(ev.Delta.X) > abs(ev.Delta.Y) && slices.ContainsFunc(r.under, func(n *Node) bool { return n.board() != nil })
	var first *Node
	for _, n := range r.under {
		if n.handlesScroll() && n != declined && (first == nil || ev.Delta.Y != 0) && n.takeScroll(ev) {
			r.scrolling = n.key
			return true, true
		}
		if !n.scrolls() || sideways {
			continue
		}
		if first == nil {
			first = n
		}
		if r.canScroll(n, ev.Delta.Y) {
			first = n
			break
		}
	}
	if first == nil {
		return false, false
	}
	if ev.Delta.Y != 0 {
		r.scrolling = first.key
	}
	return true, r.scrollBy(first, ev)
}

// pruneScroll forgets the offsets of scrolling nodes the last build did not
// lay out.
func (r *Root) pruneScroll() {
	live := r.arenas[r.flip^1].scrolled
	for k := range r.scroll {
		if !slices.ContainsFunc(live, func(s scrolled) bool { return s.key == k }) {
			delete(r.scroll, k)
			delete(r.glides, k)
		}
	}
}

func (r *Root) glide() {
	if len(r.glides) == 0 {
		return
	}
	t := now()
	for k, g := range r.glides {
		r.scroll[k] = g.to + float64(g.left.Get(t))
		if !g.left.Active(t) {
			delete(r.glides, k)
		}
	}
}
