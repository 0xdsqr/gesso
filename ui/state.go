package ui

type stateEntry struct {
	v   any
	gen uint32
}

// State returns a pointer to a T remembered by key across frames, starting
// at the zero value. A key asked for with a different type gets a fresh
// value. State not asked for during a frame is forgotten, so ask for it
// every frame it should survive.
func State[T any](cx *Ctx, key string) *T {
	r := cx.r
	if r.states == nil {
		r.states = map[string]*stateEntry{}
	}
	e := r.states[key]
	if e == nil {
		e = &stateEntry{v: new(T)}
		r.states[key] = e
	}
	e.gen = r.animGen
	p, ok := e.v.(*T)
	if !ok {
		p = new(T)
		e.v = p
	}
	return p
}

func (r *Root) pruneStates() {
	for k, e := range r.states {
		if e.gen != r.animGen {
			delete(r.states, k)
		}
	}
}
