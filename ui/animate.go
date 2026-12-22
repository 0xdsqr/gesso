package ui

import (
	"strings"
	"time"

	"github.com/0xdsqr/gesso/anim"
)

type animEntry struct {
	v   anim.Value
	gen uint32
}

// Animate returns a value that eases toward target over dur, remembered by
// key. The first call starts at target; later calls with a new target ease
// from wherever the value is. While it moves the root keeps requesting
// frames. A value not asked for during a frame is forgotten.
func (cx *Ctx) Animate(key string, target float32, dur time.Duration) float32 {
	r := cx.r
	if target != target { // an undefined ratio, say: stay where the value is
		if e := r.anims[key]; e != nil {
			target = e.v.Target()
		} else {
			target = 0
		}
	}
	if r.anims == nil {
		r.anims = map[string]*animEntry{}
	}
	e := r.anims[key]
	t := now()
	if e == nil {
		e = &animEntry{v: anim.At(target)}
		// Copy the key so a caller's key+suffix stays on its stack.
		r.anims[strings.Clone(key)] = e
	} else if e.v.Target() != target {
		e.v.Set(target, t, dur)
	}
	e.gen = r.animGen
	if e.v.Active(t) {
		r.animating = true
	}
	return e.v.Get(t)
}

// KeepAnimating asks for another frame after this one, for animations the
// view drives itself.
func (cx *Ctx) KeepAnimating() { cx.r.animating = true }

// Now returns the time that [Ctx.Animate], scrolling and tooltips go by. Use
// it for animations the view drives itself, so they keep in step.
func (cx *Ctx) Now() time.Time { return now() }

// Animating reports whether the last frame asked for another.
func (r *Root) Animating() bool { return r.animating }

func (r *Root) pruneAnims() {
	for k, e := range r.anims {
		if e.gen != r.animGen {
			delete(r.anims, k)
		}
	}
}
