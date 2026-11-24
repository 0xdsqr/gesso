package ui

type stateEntry struct {
	v   any
	gen uint32
}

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
