package ui

import (
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/input"
)

func TestOnScroll(t *testing.T) {
	var got []input.Event
	var frame geom.Rect
	take := true
	a := newApp(100, 200, func(*Ctx) *Node {
		return Col(Col(
			Col(Col(Col().H(100)).Key("inner").ScrollY().H(40)).Key("term").H(100).OnScroll(func(ev input.Event, f geom.Rect) bool {
				got, frame = append(got, ev), f
				return take
			}),
			Col().H(400),
		).Key("outer").ScrollY().H(200))
	})
	scroll := func(y, dy float32, p input.Phase, momentum bool) bool {
		t.Helper()
		got = got[:0]
		return a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 5, Y: y}, Delta: geom.Point{X: 3, Y: dy}, Precise: true, Phase: p, Momentum: momentum, Mods: input.Shift})
	}
	check := func(what string, calls int, inner, outer float32) {
		t.Helper()
		if i, o := a.r.ScrollOffset("inner"), a.r.ScrollOffset("outer"); len(got) != calls || i != inner || o != outer {
			t.Errorf("%s: %d calls, inner at %v, outer at %v; want %d, %v, %v", what, len(got), i, o, calls, inner, outer)
		}
	}
	if !scroll(80, -10, input.PhaseNone, false) || a.h.invalidated != 1 {
		t.Error("not handled, or not redrawn")
	}
	check("over the handler", 1, 0, 0)
	if e := got[0]; e.Delta != (geom.Point{X: 3, Y: -10}) || e.Mods != input.Shift || !e.Precise || frame != (geom.Rect{W: 100, H: 100}) {
		t.Errorf("got %+v at %v", e, frame)
	}
	scroll(20, -60, input.PhaseNone, false)
	check("something inside scrolls first", 0, 60, 0)
	scroll(20, -5, input.PhaseNone, false)
	check("until its end", 1, 60, 0)

	// A gesture stays where it started.
	scroll(80, 0, input.PhaseBegan, false)
	check("start", 1, 60, 0)
	scroll(20, 5, input.PhaseChanged, false)
	check("over the inner one", 1, 60, 0)
	scroll(150, -5, input.PhaseNone, true)
	check("momentum outside it", 1, 60, 0)
	take = false
	scroll(80, -10, input.PhaseNone, true)
	check("turned down", 1, 60, 10)
	take = true
	scroll(80, -10, input.PhaseNone, true)
	check("the rest stays outside", 0, 60, 20)

	// One that starts outside is not caught when the node slides under it.
	scroll(150, 0, input.PhaseBegan, false)
	scroll(150, -10, input.PhaseChanged, false)
	scroll(50, -10, input.PhaseChanged, false)
	check("started outside", 0, 60, 40)
}
