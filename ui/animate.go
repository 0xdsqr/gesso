package ui

import (
	"time"

	"github.com/0xdsqr/vellum/anim"
)

type animEntry struct {
	v   anim.Value
	gen uint32
}

func (cx *Ctx) Animate(key string, target float32, dur time.Duration) float32 {
	r := cx.r
	if r.anims == nil {
		r.anims = map[string]*animEntry{}
	}
	e := r.anims[key]
	now := time.Now()
	if e == nil {
		e = &animEntry{v: anim.At(target)}
		r.anims[key] = e
	} else if e.v.Target() != target {
		e.v.Set(target, now, dur)
	}
	e.gen = r.animGen
	if e.v.Active(now) {
		r.animating = true
	}
	return e.v.Get(now)
}

func (cx *Ctx) KeepAnimating() { cx.r.animating = true }

func (r *Root) Animating() bool { return r.animating }

func (r *Root) pruneAnims() {
	for k, e := range r.anims {
		if e.gen != r.animGen {
			delete(r.anims, k)
		}
	}
}
