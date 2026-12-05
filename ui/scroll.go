package ui

import (
	"time"

	"github.com/0xdsqr/gesso/anim"
	"github.com/0xdsqr/gesso/input"
)

const glideFor = 160 * time.Millisecond

func (r *Root) scrollBy(n *Node, ev input.Event) bool {
	old := r.scroll[n.key]
	if ev.Precise || ev.Delta.Y == 0 {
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
	g.Set(to, time.Now(), glideFor)
	return to != old
}

func (r *Root) glide() {
	if len(r.glides) == 0 {
		return
	}
	now := time.Now()
	for k, g := range r.glides {
		r.scroll[k] = g.Get(now)
		if !g.Active(now) {
			delete(r.glides, k)
		}
	}
}
