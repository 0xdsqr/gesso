package ui

import (
	"slices"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// outHost is a host that can hand drags to the system.
type outHost struct {
	host
	refuse bool
	calls  []outCall
}

type outCall struct {
	paths []string
	text  string
	image *gfx.Canvas
	frame geom.Rect
}

func (h *outHost) DragOut(paths []string, text string, image *gfx.Canvas, frame geom.Rect) bool {
	h.calls = append(h.calls, outCall{paths, text, image, frame})
	return !h.refuse
}

func newOutApp(view func(*Ctx) *Node) (*app, *outHost) {
	a := newApp(200, 100, view)
	h := &outHost{}
	a.h = &h.host
	a.r.SetHost(h)
	return a, h
}

func (a *app) dispatch(h Host, evs ...input.Event) {
	for _, ev := range evs {
		a.r.Dispatch(ev, h)
		a.r.Draw(a.c)
	}
}

func dragView(dragging *bool, got *[]Drop, file string) func(cx *Ctx) *Node {
	return func(cx *Ctx) *Node {
		*dragging = cx.Dragging("doc")
		return Row(
			Col().Key("doc").W(40).H(20).Bg(gfx.Hex(0xff0000)).Draggable("doc-1").DragOutFiles(file),
			Col().Key("bin").W(60).H(60).OnDrop(nil, func(d Drop) { *got = append(*got, d) }),
		)
	}
}

func TestDragOutHandsOffAtWindowEdge(t *testing.T) {
	var dragging bool
	var got []Drop
	a, h := newOutApp(dragView(&dragging, &got, "/tmp/a.txt"))
	p := at(a.node("doc"))
	a.dispatch(h, down(p), move(geom.Point{X: p.X + 10, Y: p.Y}))
	if !dragging || len(h.calls) != 0 {
		t.Fatalf("inside the window: dragging %v, hand-offs %d", dragging, len(h.calls))
	}
	a.dispatch(h, move(geom.Point{X: 210, Y: 40}))
	if len(h.calls) != 1 {
		t.Fatalf("hand-offs = %d, want 1", len(h.calls))
	}
	c := h.calls[0]
	if !slices.Equal(c.paths, []string{"/tmp/a.txt"}) || c.text != "" {
		t.Errorf("carried %q %q", c.paths, c.text)
	}
	if c.frame.W != 40 || c.frame.H != 20 || c.frame.X != 210-p.X {
		t.Errorf("frame = %+v", c.frame)
	}
	if c.image == nil || c.image.Width != 40 || c.image.Height != 20 || c.image.Pix[0] != 255 || c.image.Pix[3] != 255 {
		t.Errorf("image is not the node: %+v", c.image)
	}
	if !dragging || a.r.cx.DragActive() {
		t.Errorf("the source should stay dragging while the system has it")
	}

	// The system brings it back and drops it on the bin.
	bin := at(a.node("bin"))
	a.dispatch(h,
		input.Event{Kind: input.DragEnter, Pos: bin, Paths: []string{"/tmp/a.txt"}, Own: true},
		input.Event{Kind: input.DragLeave},
		input.Event{Kind: input.DragEnter, Pos: bin, Paths: []string{"/tmp/a.txt"}, Own: true},
		input.Event{Kind: input.DragDrop, Pos: bin, Paths: []string{"/tmp/a.txt"}, Own: true},
	)
	if len(got) != 1 || got[0].Data != "doc-1" || !slices.Equal(got[0].Paths, []string{"/tmp/a.txt"}) {
		t.Fatalf("drop = %+v, want the data and the path", got)
	}
	if !dragging {
		t.Errorf("drag ended before the system said so")
	}
	a.dispatch(h, input.Event{Kind: input.DragEnd})
	if dragging {
		t.Errorf("still dragging after DragEnd")
	}
	// A later drag from another app carries no stale data.
	a.dispatch(h, input.Event{Kind: input.DragDrop, Pos: bin, Text: "hi"})
	if len(got) != 2 || got[1].Data != nil || got[1].Text != "hi" {
		t.Errorf("foreign drop = %+v", got[1:])
	}
}

func TestDragOutStaysInsideWithoutSystem(t *testing.T) {
	var dragging bool
	var got []Drop
	view := dragView(&dragging, &got, "/tmp/b")
	// A host that cannot drag out, and one that refuses.
	plain := newApp(200, 100, view)
	p := at(plain.node("doc"))
	plain.send(down(p), move(geom.Point{X: 250, Y: 40}))
	if !dragging {
		t.Fatal("drag stopped at the edge without a system to take it")
	}
	a, h := newOutApp(view)
	h.refuse = true
	a.dispatch(h, down(p), move(geom.Point{X: 250, Y: 40}), move(at(a.node("bin"))))
	if len(h.calls) == 0 || !dragging {
		t.Fatalf("hand-offs %d, dragging %v", len(h.calls), dragging)
	}
	a.dispatch(h, up(at(a.node("bin"))))
	if len(got) != 1 || got[0].Data != "doc-1" || !slices.Equal(got[0].Paths, []string{"/tmp/b"}) {
		t.Errorf("internal drop = %+v", got)
	}
}

func TestDragOutText(t *testing.T) {
	a, h := newOutApp(func(cx *Ctx) *Node {
		return Col(Col().Key("t").W(30).H(30).DragOutText("hello"))
	})
	p := at(a.node("t"))
	a.dispatch(h, down(p), move(geom.Point{X: p.X, Y: -20}))
	if len(h.calls) != 1 || h.calls[0].text != "hello" || h.calls[0].paths != nil {
		t.Fatalf("calls = %+v", h.calls)
	}
	// While the system has the drag, stray mouse events do not restart it.
	a.dispatch(h, move(p), up(p))
	if len(h.calls) != 1 || !a.r.dnd.away {
		t.Errorf("mouse events disturbed the system's drag")
	}
}

func TestDragEndWithoutDragIsIgnored(t *testing.T) {
	a, h := newOutApp(func(cx *Ctx) *Node { return Col() })
	if a.r.Dispatch(input.Event{Kind: input.DragEnd}, h) {
		t.Error("DragEnd with no drag out was handled")
	}
}

// endingHost ends the drag before DragOut returns, as a host may.
type endingHost struct {
	outHost
	r *Root
}

func (h *endingHost) DragOut(paths []string, text string, image *gfx.Canvas, frame geom.Rect) bool {
	h.outHost.DragOut(paths, text, image, frame)
	h.r.Handle(input.Event{Kind: input.DragEnd})
	return true
}

func TestDragOutEdgeCases(t *testing.T) {
	var dragging bool
	var got []Drop
	var ended []bool
	view := func(cx *Ctx) *Node {
		dragging = cx.Dragging("doc")
		return Row(
			Col().Key("doc").W(40).H(20).Offset(10, 5).Bg(gfx.Hex(0xff0000)).Draggable("doc-1").DragOutFiles("/tmp/a").
				OnDragOutEnd(func(ok bool) { ended = append(ended, ok) }),
			Col().Key("bin").W(60).H(60).OnDrop(nil, func(d Drop) { got = append(got, d) }),
		)
	}
	out := geom.Point{X: 250, Y: 40}

	t.Run("offset", func(t *testing.T) {
		a, h := newOutApp(view)
		before := a.node("doc").Frame()
		p := at(a.node("doc"))
		a.dispatch(h, down(p), move(out))
		img := h.calls[0].image
		if img.Pix[3] != 255 || img.Pix[len(img.Pix)-1] != 255 {
			t.Errorf("snapshot is shifted: corner alphas %d %d", img.Pix[3], img.Pix[len(img.Pix)-1])
		}
		if f := a.node("doc").Frame(); f != before {
			t.Errorf("frame drifted from %+v to %+v", before, f)
		}
	})
	t.Run("refused once", func(t *testing.T) {
		a, h := newOutApp(view)
		h.refuse = true
		p := at(a.node("doc"))
		a.dispatch(h, down(p), move(out), move(geom.Point{X: 260, Y: 40}), move(geom.Point{X: 270, Y: 40}))
		if len(h.calls) != 1 {
			t.Errorf("asked %d times, want once per drag", len(h.calls))
		}
	})
	t.Run("ended during hand-off", func(t *testing.T) {
		a := newApp(200, 100, view)
		h := &endingHost{r: a.r}
		a.r.SetHost(h)
		p := at(a.node("doc"))
		a.dispatch(h, down(p), move(out))
		if dragging || a.r.dnd.away {
			t.Error("drag stuck after the host ended it")
		}
	})
	t.Run("foreign drag while away", func(t *testing.T) {
		got, ended = nil, nil
		a, h := newOutApp(view)
		p := at(a.node("doc"))
		a.dispatch(h, down(p), move(out))
		bin := at(a.node("bin"))
		a.dispatch(h, input.Event{Kind: input.DragDrop, Pos: bin, Paths: []string{"/other"}})
		if len(got) != 1 || got[0].Data != nil {
			t.Errorf("a drag from elsewhere picked up our data: %+v", got)
		}
		a.dispatch(h, input.Event{Kind: input.DragEnd, Dropped: true})
		if len(ended) != 1 || !ended[0] {
			t.Errorf("OnDragOutEnd calls = %v, want [true]", ended)
		}
	})
	t.Run("drag active redraws", func(t *testing.T) {
		a, h := newOutApp(func(cx *Ctx) *Node { return Col(Col().Key("x").W(10).H(10)) })
		h.invalidated = 0
		a.dispatch(h, input.Event{Kind: input.DragEnter, Pos: geom.Point{X: 50, Y: 50}})
		if h.invalidated == 0 || !a.r.cx.DragActive() {
			t.Error("DragActive turned on without a redraw")
		}
		h.invalidated = 0
		a.dispatch(h, input.Event{Kind: input.DragLeave})
		if h.invalidated == 0 || a.r.cx.DragActive() {
			t.Error("DragActive turned off without a redraw")
		}
	})
	t.Run("empty payload", func(t *testing.T) {
		n := Col().DragOutFiles().DragOutText("")
		if n.ext != nil && (n.ext.draggable || n.ext.dragOut) {
			t.Error("an empty payload made the node draggable")
		}
	})
}

func TestNilChildrenAreSkipped(t *testing.T) {
	var none *Node
	n := Row(none, Col(), none).Add(none, Col())
	if len(n.Children()) != 2 {
		t.Fatalf("children = %d, want 2", len(n.Children()))
	}
	a := newApp(100, 100, func(cx *Ctx) *Node { return Col(nil, Row(nil).Key("r").H(10), nil) })
	if a.node("r").Frame().H != 10 {
		t.Error("layout with nil children failed")
	}
}

func TestInnerDragInsideDraggable(t *testing.T) {
	var f TextField
	st := TextFieldStyle{Face: body(), Text: fg}
	var slid geom.Point
	dragging := false
	a := newApp(300, 200, func(cx *Ctx) *Node {
		dragging = cx.Dragging("card")
		return Col(
			Col(
				Col().Key("slider").W(200).H(20).OnDrag(func(p geom.Point, _ geom.Rect) { slid = p }),
				Row(f.Node(st, "", cx.Focused("field"))).Key("field").W(200).H(20).Focusable().OnPointer(func(ev input.Event, _ geom.Rect) { f.Pointer(ev) }),
				button("btn", nil),
			).Key("card").W(260).H(120).Pad(geom.All(10)).Draggable("card"),
			Spacer(),
		)
	})
	drag := func(k string) geom.Point {
		p := at(a.node(k))
		p.X -= 30
		to := geom.Point{X: p.X + 60, Y: p.Y}
		a.send(down(p), move(geom.Point{X: p.X + 2, Y: p.Y}), move(geom.Point{X: p.X + 30, Y: p.Y}), move(to))
		return to
	}
	if to := drag("slider"); dragging || slid != to {
		t.Errorf("slider got moves up to %v, want %v; card dragging %v", slid, to, dragging)
	}
	a.send(up(slid))
	f.SetText("some text to select")
	a.r.Draw(a.c)
	drag("field")
	if lo, hi := f.Selection(); dragging || lo == hi {
		t.Errorf("dragging in a field selected %d..%d; card dragging %v", lo, hi, dragging)
	}
	a.send(up(at(a.node("field"))))
	drag("btn")
	if !dragging {
		t.Error("dragging from a button in the card did not drag the card")
	}
}

func TestDragGhostKeepsOffset(t *testing.T) {
	a := newApp(300, 200, func(cx *Ctx) *Node {
		return Col(Col().Key("card").W(80).H(40).Offset(10, 10).Bg(gfx.Hex(0xff0000)).Draggable(1), Spacer())
	})
	before := a.node("card").Frame()
	src := at(a.node("card"))
	a.send(down(src), move(geom.Point{X: src.X + 100, Y: src.Y + 100}))
	if after := a.node("card").Frame(); after != before {
		t.Errorf("source frame after a drag frame = %v, laid out at %v", after, before)
	}
	// The ghost's top left corner follows the pointer from where it was
	// grabbed, so it lands 100 points right of and below the source.
	ghost := geom.Point{X: before.X + 100 + 2, Y: before.Y + 100 + 2}
	i := int(ghost.Y)*a.c.Stride + int(ghost.X)*4
	if px := a.c.Pix[i : i+4]; px[0] != 255 || px[1] != 0 || px[2] != 0 {
		t.Errorf("ghost pixel at %v = %v, want the card's red", ghost, px)
	}
}
