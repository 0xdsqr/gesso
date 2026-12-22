package ui

import (
	"hash/maphash"
	"image"
	"math"
	"unsafe"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

const (
	damageMargin = 2
	fnvOffset    = 14695981039346656037
	fnvPrime     = 1099511628211
)

type mark struct {
	r geom.Rect
	h uint64
}

type damage struct {
	prev, cur []mark
	full      bool
	size      geom.Size
	scale     float32
	canvas    *gfx.Canvas
	frame     uint64
	rects     []geom.Rect

	// streams are the bitmaps on screen, and what of them has been painted.
	streams map[*gfx.Bitmap]stream
	parts   []image.Rectangle
	inside  []geom.Rect // changes within nodes that are otherwise the same
}

// stream is up to where a bitmap's changes were painted before this frame,
// and up to where they will be after it.
type stream struct{ from, to, frame uint64 }

// changes notes where the bitmap n shows has changed since it was painted.
func (d *damage) changes(n *Node, clip geom.Rect) {
	b := n.ext.bitmap
	s := d.streams[b]
	if s.frame != d.frame {
		s = stream{from: s.to, frame: d.frame}
		d.parts, s.to = b.ChangedSince(s.from, d.parts[:0])
		if d.streams == nil {
			d.streams = map[*gfx.Bitmap]stream{}
		}
		d.streams[b] = s
	} else { // the window shows it twice
		d.parts, _ = b.ChangedSince(s.from, d.parts[:0])
	}
	w, h := b.Size()
	box := n.frame.Inset(n.pad)
	at := n.ext.fit.Rect(box, float32(w), float32(h))
	for _, p := range d.parts {
		if r := gfx.Covers(w, h, p, at, d.scale*n.shown()).Intersect(box).Intersect(clip); !r.Empty() {
			d.inside = append(d.inside, n.outer(r))
		}
	}
}

// Version tells partial repaint what a [Draw] node depends on: the node is
// repainted only when v, its frame or its style changes. Build v with [Mix]
// and its helpers from everything the drawing reads.
func (n *Node) Version(v uint64) *Node {
	e := n.extra()
	e.version, e.versioned = v, true
	return n
}

// Mix folds v into the hash h, for building a [Node.Version].
func Mix(h uint64, v uint64) uint64 { return (h ^ v) * fnvPrime }

// MixFloat folds v into the hash h.
func MixFloat(h uint64, v float32) uint64 { return Mix(h, uint64(math.Float32bits(v))) }

// MixColor folds c into the hash h.
func MixColor(h uint64, c gfx.Color) uint64 {
	return Mix(h, uint64(c.R)|uint64(c.G)<<8|uint64(c.B)<<16|uint64(c.A)<<24)
}

// MixString folds s into the hash h.
func MixString(h uint64, s string) uint64 {
	return Mix(h, maphash.String(hashSeed, s))
}

var hashSeed = maphash.MakeSeed()

func mixRect(h uint64, r geom.Rect) uint64 {
	h = MixFloat(h, r.X)
	h = MixFloat(h, r.Y)
	h = MixFloat(h, r.W)
	return MixFloat(h, r.H)
}

func uintptrOf[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

// SetBackground sets the colour behind the tree, instead of the theme's
// window colour.
func (r *Root) SetBackground(c gfx.Color) { r.bg, r.hasBg = c, true }

func (r *Root) background() gfx.Color {
	if r.hasBg {
		return r.bg
	}
	return r.Theme().Color.Window
}

// RepaintAll makes the next frame repaint the whole window, for changes
// partial repaint cannot see, such as an image whose pixels changed in
// place.
func (r *Root) RepaintAll() { r.dmg.full = true }

func (n *Node) visual() geom.Rect {
	vis := n.frame
	if n.ext != nil && n.ext.shadow.A > 0 {
		vis = vis.Inset(geom.All(-n.ext.shadowBlur - abs(n.ext.shadowY)))
	}
	return vis
}

// margin is how far outside its frame a node may paint, for edges between
// pixels.
func (n *Node) margin() float32 {
	if n.space >= 1 || !(n.space > 0) {
		return damageMargin
	}
	return damageMargin / n.space
}

func (n *Node) fingerprint(frame uint64) uint64 {
	h := uint64(fnvOffset)
	h = mixRect(h, n.frame)
	if n.space != 1 {
		h = MixFloat(h, n.space)
	}
	h = MixColor(h, n.bg)
	h = MixColor(h, n.border)
	h = MixFloat(h, n.borderW)
	h = MixFloat(h, n.radius)
	if n.face != nil && n.label != "" {
		h = Mix(h, uint64(uintptrOf(n.face)))
		h = MixString(h, n.label)
		h = MixColor(h, n.fg)
		h = MixFloat(h, n.leading)
		h = mixRect(h, geom.Rect{X: n.pad.Top, Y: n.pad.Left, W: n.pad.Bottom, H: n.pad.Right})
		var flags uint64
		for i, b := range [...]bool{n.wrap, n.pre, n.center} {
			if b {
				flags |= 1 << i
			}
		}
		h = Mix(h, flags)
	}
	if e := n.ext; e != nil && e.shadow.A > 0 {
		h = MixColor(h, e.shadow)
		h = MixFloat(h, e.shadowBlur)
		h = MixFloat(h, e.shadowY)
	}
	if e := n.ext; e != nil && e.grid > 0 {
		h = MixColor(MixFloat(h, e.grid), e.gridCol)
		for _, v := range [...]float64{e.board.X, e.board.Y, e.board.zoom()} {
			h = Mix(h, math.Float64bits(v))
		}
	}
	if n.draw != nil {
		if n.ext != nil && n.ext.versioned {
			h = mixRect(Mix(h, n.ext.version), geom.Rect{X: n.pad.Top, Y: n.pad.Left, W: n.pad.Bottom, H: n.pad.Right})
		} else {
			h = Mix(h, frame)
		}
	}
	return h
}

func (n *Node) record(d *damage, out []mark, clip geom.Rect) []mark {
	if n.reach.Intersect(clip).Empty() {
		return out
	}
	if vis := n.visual().Inset(geom.All(-n.margin())).Intersect(clip); !vis.Empty() {
		out = append(out, mark{r: n.outer(vis), h: n.fingerprint(d.frame)})
		if n.ext != nil && n.ext.bitmap != nil {
			d.changes(n, clip)
		}
		if n.ext != nil && n.ext.parts != nil {
			from := len(out)
			out = n.ext.parts(out, n.frame, clip)
			for i := range out[from:] {
				out[from+i].r = n.outer(out[from+i].r)
			}
		}
	}
	if n.clip {
		clip = clip.Intersect(n.frame)
	}
	clip = n.inwardRect(clip)
	for _, c := range n.children {
		out = c.record(d, out, clip)
	}
	return out
}

func (r *Root) recordFocus(out []mark, root *Node, window geom.Rect) []mark {
	if !r.focusVisible || r.focus == "" {
		return out
	}
	n, clip, ok := root.findClipped(r.focus, window)
	if !ok || !n.focus {
		return out
	}
	w := r.Theme().Size.Focus + damageMargin
	h := MixString(fnvOffset, r.focus)
	f := n.Frame()
	h = mixRect(h, f)
	h = MixFloat(h, n.radius*n.shown())
	h = MixColor(h, r.Theme().Color.Focus)
	return append(out, mark{r: f.Inset(geom.All(-w)).Intersect(clip), h: h})
}

const maxDirty = 8

func (r *Root) damaged(c *gfx.Canvas) []geom.Rect {
	d := &r.dmg
	d.frame++
	window := geom.Rect{W: r.size.W, H: r.size.H}
	t := r.Theme()
	out := d.cur[:0]
	out = append(out, mark{r: window, h: MixColor(fnvOffset, r.background())})
	full := d.full || d.canvas != c || d.size != r.size || d.scale != c.Scale
	d.full, d.canvas, d.size, d.scale = false, c, r.size, c.Scale
	d.inside = d.inside[:0]
	out = r.tree.record(d, out, window)
	out = r.recordFocus(out, r.tree, window)
	for _, l := range r.layers {
		if l.modal {
			out = append(out, mark{r: window, h: MixColor(Mix(fnvOffset, 1), t.Color.Scrim)})
		}
		out = l.node.record(d, out, window)
		out = r.recordFocus(out, l.node, window)
	}
	if r.dnd.active {
		out = append(out, mark{r: window, h: d.frame})
	}
	d.cur = out
	for b, s := range d.streams {
		if s.frame != d.frame {
			delete(d.streams, b)
		}
	}
	d.rects = d.rects[:0]
	add := func(rc geom.Rect) {
		if rc = snap(rc.Intersect(window), c.Scale); !rc.Empty() {
			d.rects = addDirty(d.rects, rc)
		}
	}
	if full {
		add(window)
	} else {
		for i, m := range d.cur {
			if i < len(d.prev) {
				if p := d.prev[i]; p == m {
					continue
				} else {
					add(p.r)
				}
			}
			add(m.r)
		}
		for i := len(d.cur); i < len(d.prev); i++ {
			add(d.prev[i].r)
		}
		for _, rc := range d.inside {
			add(rc)
		}
	}
	d.prev, d.cur = d.cur, d.prev
	return d.rects
}

func area(r geom.Rect) float32 { return r.W * r.H }

func addDirty(rs []geom.Rect, rc geom.Rect) []geom.Rect {
	for {
		merged := false
		for i, o := range rs {
			u := union(o, rc)
			if area(u) <= (area(o)+area(rc))*1.25 {
				rc = u
				rs = append(rs[:i], rs[i+1:]...)
				merged = true
				break
			}
		}
		if !merged {
			break
		}
	}
	rs = append(rs, rc)
	for len(rs) > maxDirty {
		bi, bj, best := 0, 1, float32(-1)
		for i := range rs {
			for j := i + 1; j < len(rs); j++ {
				g := area(union(rs[i], rs[j])) - area(rs[i]) - area(rs[j])
				if best < 0 || g < best {
					bi, bj, best = i, j, g
				}
			}
		}
		u := union(rs[bi], rs[bj])
		rs = append(rs[:bj], rs[bj+1:]...)
		rs[bi] = u
	}
	return rs
}

func union(a, b geom.Rect) geom.Rect {
	switch {
	case b.Empty():
		return a
	case a.Empty():
		return b
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	return geom.Rect{X: x0, Y: y0, W: max(a.MaxX(), b.MaxX()) - x0, H: max(a.MaxY(), b.MaxY()) - y0}
}

func snap(r geom.Rect, scale float32) geom.Rect {
	if r.Empty() {
		return geom.Rect{}
	}
	x0 := float32(math.Floor(float64(r.X*scale))) / scale
	y0 := float32(math.Floor(float64(r.Y*scale))) / scale
	x1 := float32(math.Ceil(float64(r.MaxX()*scale))) / scale
	y1 := float32(math.Ceil(float64(r.MaxY()*scale))) / scale
	return geom.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
