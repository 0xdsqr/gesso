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
		off := min(max(old-ev.Delta.Y, 0), n.scrollMax)
		r.scroll[n.key] = off
		return off != old
	}
	if r.glides == nil {
		r.glides = map[string]*anim.Value{}
	}
	from := old
	g := r.glides[n.key]
	if g != nil {
		from = g.Target()
	} else {
		g = &anim.Value{}
		r.glides[n.key] = g
	}
	to := min(max(from-ev.Delta.Y, 0), n.scrollMax)
	*g = anim.At(old)
	g.Set(to, now(), glideFor)
	return to != old
}

// pruneScroll forgets the offsets of scrolling nodes the last build did not
// lay out.
func (r *Root) pruneScroll() {
	live := r.arenas[r.flip^1].scrolled
	for k := range r.scroll {
		if !slices.Contains(live, k) {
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
		r.scroll[k] = g.Get(t)
		if !g.Active(t) {
			delete(r.glides, k)
		}
	}
}
