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

// scrollTarget returns the node a scroll event moves: the innermost under the
// pointer that can still move that way, or failing that the innermost. A
// trackpad scroll and its momentum stay with the node they started on.
func (r *Root) scrollTarget(ev input.Event) *Node {
	top := r.top(ev.Pos)
	if ev.Phase == input.PhaseBegan && !ev.Momentum {
		r.scrolling = ""
	}
	if r.scrolling != "" && (ev.Phase != input.PhaseNone || ev.Momentum) {
		if n := top.Find(r.scrolling); n != nil && n.scroll {
			return n
		}
	}
	r.under = top.scrollsAt(ev.Pos, r.under[:0])
	if len(r.under) == 0 {
		return nil
	}
	if ev.Delta.Y == 0 {
		return r.under[0]
	}
	n := r.under[0]
	for _, s := range r.under {
		if r.canScroll(s, ev.Delta.Y) {
			n = s
			break
		}
	}
	r.scrolling = n.key
	return n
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
