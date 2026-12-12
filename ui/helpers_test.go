package ui

import (
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

// host records what a root asks of its window.
type host struct {
	invalidated, frames, drags, zooms int
	cursor                            input.Cursor
	after                             []time.Duration
}

func (h *host) Invalidate()                     { h.invalidated++ }
func (h *host) RequestFrame()                   { h.frames++ }
func (h *host) SetCursor(c input.Cursor)        { h.cursor = c }
func (h *host) StartDrag() bool                 { h.drags++; return true }
func (h *host) TitleBarDoubleClick()            { h.zooms++ }
func (h *host) InvalidateAfter(d time.Duration) { h.after = append(h.after, d) }
func body() *text.Face                          { return text.Fallback().Face(13) }
func at(n *Node) geom.Point                     { f := n.Frame(); return geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2} }

func down(p geom.Point) input.Event { return input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1} }

func up(p geom.Point) input.Event { return input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1} }

func move(p geom.Point) input.Event { return input.Event{Kind: input.MouseMove, Pos: p} }

func key(k input.Key, m input.Modifiers) input.Event {
	return input.Event{Kind: input.KeyDown, Key: k, Mods: m}
}

func typed(s string) input.Event {
	return input.Event{Kind: input.KeyDown, Key: input.Key([]rune(s)[0]), Text: s}
}

// app is a root on a canvas with a fake host.
type app struct {
	r *Root
	c *gfx.Canvas
	h *host
}

func newApp(w, h float32, view func(*Ctx) *Node) *app {
	a := &app{r: NewRoot(view), c: gfx.NewCanvas(int(w), int(h), 1), h: &host{}}
	a.r.SetHost(a.h)
	a.r.Draw(a.c)
	return a
}

// send dispatches events and redraws, as a window would.
func (a *app) send(evs ...input.Event) bool {
	handled := false
	for _, ev := range evs {
		handled = a.r.Dispatch(ev, a.h) || handled
		a.r.Draw(a.c)
	}
	return handled
}

func (a *app) node(k string) *Node {
	n := a.r.Find(k)
	if n == nil {
		panic("no node " + k)
	}
	return n
}

func (a *app) click(k string) {
	p := at(a.node(k))
	a.send(down(p), up(p))
}

// clock freezes the package clock for the test and returns a function that
// moves it forward.
func clock(t *testing.T) func(time.Duration) {
	t.Helper()
	at := time.Unix(1_000_000, 0)
	now = func() time.Time { return at }
	t.Cleanup(func() { now = time.Now })
	return func(d time.Duration) { at = at.Add(d) }
}
