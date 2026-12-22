package ui

import (
	"bytes"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

func wheel(p, d geom.Point, m input.Modifiers) input.Event {
	return input.Event{Kind: input.Scroll, Pos: p, Delta: d, Mods: m, Precise: true, Phase: input.PhaseChanged}
}

func near(a, b geom.Rect) bool {
	const e = 0.02
	return abs(a.X-b.X) < e && abs(a.Y-b.Y) < e && abs(a.W-b.W) < e && abs(a.H-b.H) < e
}

func wantFrame(t *testing.T, a *app, key string, want geom.Rect) {
	t.Helper()
	if got := a.node(key).Frame(); !near(got, want) {
		t.Errorf("%s at %v, want %v", key, got, want)
	}
}

// boardApp is a board below a bar 20 points high, with a box at 10,10 and one
// far off.
func boardApp(cam *Camera, clicks map[string]int) *app {
	box := func(k string, x, y float32) *Node {
		return Col().Key(k).W(50).H(40).Bg(panel).At(x, y).OnClick(func() { clicks[k]++ }).Focusable()
	}
	return newApp(200, 220, func(*Ctx) *Node {
		return Col(Col().H(20), Board(cam, box("a", 10, 10), box("far", 1000, 500)).Key("board").Grow(1))
	})
}

func TestBoardPanAndZoom(t *testing.T) {
	cam, clicks := &Camera{}, map[string]int{}
	a := boardApp(cam, clicks)
	wantFrame(t, a, "a", geom.Rect{X: 10, Y: 30, W: 50, H: 40})
	p := geom.Point{X: 100, Y: 120}
	a.send(wheel(p, geom.Point{X: 5, Y: -8}, 0))
	wantFrame(t, a, "a", geom.Rect{X: 15, Y: 22, W: 50, H: 40})
	cam.X, cam.Y = 0, 0

	// The point under the pointer stays there.
	at := geom.Point{X: 10, Y: 30}
	a.send(input.Event{Kind: input.Magnify, Pos: at, Delta: geom.Point{X: 1}})
	if cam.Zoom != 2 {
		t.Fatalf("zoom %v, want 2", cam.Zoom)
	}
	wantFrame(t, a, "a", geom.Rect{X: 10, Y: 30, W: 100, H: 80})
	a.send(down(geom.Point{X: 105, Y: 105}), up(geom.Point{X: 105, Y: 105}))
	a.send(down(geom.Point{X: 115, Y: 105}), up(geom.Point{X: 115, Y: 105}))
	if clicks["a"] != 1 {
		t.Errorf("%d clicks on the zoomed box, want 1", clicks["a"])
	}
	// Scrolling moves it by as much as the fingers at any zoom.
	a.send(wheel(p, geom.Point{X: 7}, 0))
	wantFrame(t, a, "a", geom.Rect{X: 17, Y: 30, W: 100, H: 80})

	a.send(wheel(p, geom.Point{Y: 10}, input.Command))
	if want := 2 * math.Exp(0.1); math.Abs(cam.Zoom-want) > 1e-6 {
		t.Errorf("zoom %v with Command, want %v", cam.Zoom, want)
	}
	for range 50 {
		a.send(input.Event{Kind: input.Magnify, Pos: at, Delta: geom.Point{X: -5}})
	}
	if cam.Zoom != minZoom {
		t.Errorf("zoomed out to %v, want %v", cam.Zoom, minZoom)
	}
	for _, z := range []float64{math.NaN(), math.Inf(1), -1, 0} {
		cam.Zoom = z
		a.r.Draw(a.c)
		if f := a.node("a").Frame(); f.W != 50 {
			t.Errorf("zoom %v shows the box %v wide", z, f.W)
		}
	}
}

func TestBoardDrag(t *testing.T) {
	cam, clicks := &Camera{Zoom: 2}, 0
	a := newApp(200, 200, func(*Ctx) *Node {
		return Board(cam, Col().Key("a").W(10).H(10).At(5, 5)).Key("board").OnClick(func() { clicks++ })
	})
	from := geom.Point{X: 150, Y: 150}
	a.send(down(from), move(geom.Point{X: 160, Y: 130}), up(geom.Point{X: 160, Y: 130}))
	wantFrame(t, a, "a", geom.Rect{X: 20, Y: -10, W: 20, H: 20})
	if clicks != 0 {
		t.Error("a drag clicked the board")
	}
	a.send(down(from), up(from))
	if clicks != 1 {
		t.Error("a click on the background did not reach the board")
	}
}

func TestBoardWheelGlides(t *testing.T) {
	step := clock(t)
	cam := &Camera{}
	a := boardApp(cam, map[string]int{})
	ev := input.Event{Kind: input.Scroll, Pos: geom.Point{X: 100, Y: 100}, Delta: geom.Point{Y: -30}}
	a.send(ev, ev)
	if !a.r.Animating() || cam.Y != 0 {
		t.Fatalf("at %v and animating %v at once", cam.Y, a.r.Animating())
	}
	step(boardGlide)
	a.r.Draw(a.c)
	a.r.Draw(a.c)
	if cam.Y != 60 || a.r.Animating() || cam.Moving() {
		t.Errorf("came to rest at %v, animating %v; want 60", cam.Y, a.r.Animating())
	}
}

func TestBoardShow(t *testing.T) {
	step := clock(t)
	cam := &Camera{Zoom: 0.5}
	cam.Show(geom.Rect{X: 1000, Y: 500, W: 50, H: 40}, 0) // before there is a view
	a := boardApp(cam, map[string]int{})
	settle := func() {
		a.r.Draw(a.c)
		step(boardGlide)
		a.r.Draw(a.c)
	}
	settle()
	wantFrame(t, a, "far", geom.Rect{X: 75, Y: 100, W: 50, H: 40})
	cam.Show(geom.Rect{W: 1050, H: 540}, 0)
	settle()
	if want := 168.0 / 1050; math.Abs(cam.Zoom-want) > 1e-6 {
		t.Errorf("zoom %v to fit all, want %v", cam.Zoom, want)
	}
	cam.ZoomTo(1)
	settle()
	if v := cam.View(); math.Abs(float64(v.X+v.W/2)-525) > 0.1 || cam.Zoom != 1 {
		t.Errorf("zoomed to %v showing %v", cam.Zoom, v)
	}

	// Moving halfway, nothing overshoots.
	cam.X, cam.Y, cam.Zoom = 0, 0, 1
	a.r.Draw(a.c)
	cam.Show(geom.Rect{X: 10, Y: 10, W: 50, H: 40}, 3)
	for range 20 {
		step(boardGlide / 20)
		a.r.Draw(a.c)
		if f := a.node("a").Frame(); f.X < 9.9 || f.W < 50 || f.MaxX() > 200 {
			t.Fatalf("strayed to %v on the way", f)
		}
	}

	// Focus from the keyboard brings its node in.
	a.r.Focus("far")
	a.r.Draw(a.c)
	settle()
	if f := a.node("far").Frame(); f.X < 0 || f.MaxX() > 200 || f.Y < 20 || f.MaxY() > 220 {
		t.Errorf("the focused node is at %v", f)
	}
	at := a.node("a").Frame()
	a.r.Focus("a")
	a.r.Draw(a.c)
	step(boardGlide / 2)
	a.send(wheel(geom.Point{X: 100, Y: 100}, geom.Point{X: 1}, 0)) // takes over
	if cam.Moving() || a.node("a").Frame() == at {
		t.Error("scrolling did not take over")
	}
}

func TestBoardDoubleTap(t *testing.T) {
	step := clock(t)
	cam := &Camera{Zoom: 0.5}
	a := boardApp(cam, map[string]int{})
	was := a.node("a").Frame()
	tap := input.Event{Kind: input.SmartMagnify, Pos: at(a.node("a"))}
	settle := func() {
		a.r.Draw(a.c)
		step(boardGlide)
		a.r.Draw(a.c)
	}
	a.send(tap)
	settle()
	wantFrame(t, a, "a", geom.Rect{X: 75, Y: 100, W: 50, H: 40})
	a.send(tap)
	settle()
	wantFrame(t, a, "a", was)
}

func TestBoardScrollsInside(t *testing.T) {
	cam := &Camera{Zoom: 0.5}
	a := newApp(200, 200, func(*Ctx) *Node {
		return Board(cam, List(100, 20, func(i int) *Node { return Col().Key("r" + strconv.Itoa(i)) }).Key("list").W(100).H(200)).Key("board")
	})
	p := geom.Point{X: 20, Y: 20}
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{Y: -10}, Precise: true, Phase: input.PhaseBegan})
	if off := a.r.ScrollOffset("list"); off != 20 || cam.Y != 0 {
		t.Errorf("list at %v, board at %v; want 20 and 0", off, cam.Y)
	}
	a.r.SetScrollOffset("list", 1800)
	a.r.Draw(a.c)
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{Y: -10}, Precise: true, Phase: input.PhaseBegan})
	if cam.Y != 20 {
		t.Errorf("board at %v past the end of the list, want 20", cam.Y)
	}
	a.send(wheel(p, geom.Point{Y: 10}, input.Command))
	if cam.Zoom <= 0.5 {
		t.Error("Command did not zoom over a list")
	}
}

func TestBoardMomentum(t *testing.T) {
	step := clock(t)
	cam := &Camera{}
	a := boardApp(cam, map[string]int{})
	p := geom.Point{X: 100, Y: 100}
	flick := input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{X: 9}, Precise: true, Momentum: true, Phase: input.PhaseChanged}
	a.send(wheel(p, geom.Point{X: 5}, 0), flick)
	cam.Show(geom.Rect{X: 1000, Y: 500, W: 50, H: 40}, 0)
	for range 12 {
		step(boardGlide / 10)
		a.send(flick)
	}
	if cam.X != 925 {
		t.Errorf("momentum left the view at %v, want 925", cam.X)
	}
	was := cam.Y
	a.send(wheel(p, geom.Point{Y: 10}, input.Command))
	x, y := cam.X, cam.Y
	flick.Delta = geom.Point{Y: 10}
	a.send(flick)
	if cam.X != x || cam.Y != y || was == y {
		t.Error("the momentum of a zoom moved the board")
	}
	a.send(wheel(p, geom.Point{X: 5}, 0))
	if cam.X == x {
		t.Error("a new scroll does not move the board")
	}
}

func TestBoardSideways(t *testing.T) {
	cam := &Camera{}
	a := newApp(200, 200, func(*Ctx) *Node {
		return Board(cam, List(100, 20, func(int) *Node { return Col() }).Key("list").W(150).H(150)).Key("board")
	})
	a.send(wheel(geom.Point{X: 50, Y: 50}, geom.Point{X: -10, Y: -1}, 0))
	if cam.X != 10 || a.r.ScrollOffset("list") != 0 {
		t.Errorf("board at %v and list at %v, want 10 and 0", cam.X, a.r.ScrollOffset("list"))
	}
}

func TestBoardInScroll(t *testing.T) {
	step := clock(t)
	cam := &Camera{}
	reveal := false
	a := newApp(200, 200, func(cx *Ctx) *Node {
		if reveal {
			cx.Reveal("far")
		}
		return Col(
			Col().H(150),
			Board(cam, Col().Key("far").W(20).H(20).At(0, 3000).Focusable()).Key("board").H(100),
			Col().H(4000),
		).Key("page").ScrollY()
	})
	a.r.Focus("far")
	a.r.Draw(a.c)
	step(boardGlide)
	a.r.Draw(a.c)
	if off := a.r.ScrollOffset("page"); off != 50 {
		t.Errorf("page at %v, want 50", off)
	}
	if f := a.node("far").Frame(); f.Y < 100 || f.MaxY() > 200 {
		t.Errorf("node at %v", f)
	}
	// Asked for all the time, it costs no frames once there.
	reveal = true
	for range 3 {
		a.r.Draw(a.c)
	}
	if a.r.Animating() {
		t.Error("animating with nothing to do")
	}
}

func TestBoardCaretInView(t *testing.T) {
	step := clock(t)
	f := &TextField{}
	cam := &Camera{Zoom: 2, X: 300}
	a := newApp(300, 200, func(cx *Ctx) *Node {
		return Board(cam, Col(f.Node(TextFieldStyle{Face: body(), Text: fg}, "", true).Grow(1)).Key("f").W(500).H(30).
			Focusable().OnKey(func(ev input.Event) bool { h, _ := f.Key(ev, Clipboard{}); return h })).Key("board")
	})
	f.SetText("some words that are long enough to run on for quite some way across")
	a.r.Focus("f")
	a.r.Draw(a.c)
	step(boardGlide)
	a.send(typed("x"))
	step(boardGlide)
	a.r.Draw(a.c)
	a.r.Draw(a.c)
	if _, caret := a.r.TextInput(); caret.X < 0 || caret.MaxX() > 300 {
		t.Errorf("the caret is at %v", caret)
	}
}

func TestKeepFocus(t *testing.T) {
	a := newApp(100, 100, func(*Ctx) *Node {
		return Col(Col().Key("a").H(20).Focusable(), Col().Key("b").H(20).OnClick(func() {}).KeepFocus(), Col().Key("c").H(20).OnClick(func() {}))
	})
	a.click("a")
	a.click("b")
	if a.r.FocusedKey() != "a" {
		t.Error("lost the focus")
	}
	a.click("c")
	if a.r.FocusedKey() != "" {
		t.Error("kept the focus")
	}
}

func TestBoardHandlers(t *testing.T) {
	var got, frame geom.Rect
	var menu geom.Point
	var drops int
	cam := &Camera{Zoom: 2, X: 10}
	a := newApp(300, 300, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Anchor: "s"}, func() *Node { return Col().Key("pop").W(30).H(30) })
		return Board(cam,
			Col().Key("s").W(40).H(10).At(20, 20).OnDrag(func(p geom.Point, f geom.Rect) { got, frame = geom.Rect{X: p.X, Y: p.Y}, f }).
				OnContextMenu(func(p geom.Point) { menu = p }),
			Col().Key("src").W(10).H(10).At(20, 40).Bg(accent).Draggable("x"),
			Col().Key("dst").W(20).H(20).At(80, 40).OnDrop(nil, func(Drop) { drops++ }),
		).Key("board")
	})
	wantFrame(t, a, "s", geom.Rect{X: 20, Y: 40, W: 80, H: 20})
	wantFrame(t, a, "pop", geom.Rect{X: 20, Y: 60, W: 30, H: 30})
	a.send(down(geom.Point{X: 60, Y: 50}))
	if part := (got.X - frame.X) / frame.W; abs(part-0.5) > 0.001 {
		t.Errorf("dragged to %v of %v", got, frame)
	}
	a.send(up(geom.Point{X: 60, Y: 50}))
	a.send(input.Event{Kind: input.MouseDown, Button: input.ButtonRight, Pos: geom.Point{X: 60, Y: 50}})
	if menu != (geom.Point{X: 60, Y: 50}) {
		t.Errorf("menu at %v", menu)
	}
	from, to := at(a.node("src")), at(a.node("dst"))
	a.send(down(from), move(geom.Point{X: 100, Y: 100}))
	if c := a.c.Pix[(100*a.c.Width+100)*4+2]; c != accent.B {
		t.Error("the dragged node is not under the pointer")
	}
	if c := a.c.Pix[(105*a.c.Width+107)*4+2]; c != accent.B {
		t.Error("the dragged node is not as large as it is shown")
	}
	a.send(move(to), up(to))
	if drops != 1 {
		t.Errorf("%d drops", drops)
	}
}

func TestBoardTextField(t *testing.T) {
	clock(t)
	f := &TextField{}
	cam := &Camera{Zoom: 2}
	a := newApp(300, 200, func(cx *Ctx) *Node {
		return Board(cam, Col(f.Node(TextFieldStyle{Face: body(), Text: fg}, "", true).Grow(1)).Key("f").W(100).H(30).At(20, 20).
			Focusable().OnPointer(func(ev input.Event, _ geom.Rect) { f.Pointer(ev) })).Key("board")
	})
	f.SetText("hello world")
	a.r.Draw(a.c)
	p := geom.Point{X: 40 + 2*body().Measure("hello"), Y: 70}
	a.send(down(p), up(p))
	if lo, _ := f.Selection(); lo != 5 {
		t.Errorf("clicked before character %d, want 5", lo)
	}
	on, caret := a.r.TextInput()
	if !on || abs(caret.X-p.X) > 2 || caret.H < 2*body().Metrics().LineHeight-1 {
		t.Errorf("caret at %v, want x %v", caret, p.X)
	}
}

func TestBoardAccess(t *testing.T) {
	step := clock(t)
	cam := &Camera{Zoom: 2}
	a := boardApp(cam, map[string]int{})
	tree := a.r.AccessTree()
	var far uint64
	for _, e := range tree.Elements {
		if near(e.Frame, geom.Rect{X: 2000, Y: 1020, W: 100, H: 80}) {
			far = e.ID
			if !e.Visible.Empty() {
				t.Errorf("visible at %v", e.Visible)
			}
		}
	}
	if far == 0 {
		t.Fatalf("no element for the box out of view in\n%s", tree)
	}
	if !a.r.AccessDo(far, access.Request{Action: access.Reveal}) {
		t.Fatal("cannot be revealed")
	}
	a.r.Draw(a.c)
	step(boardGlide)
	a.r.Draw(a.c)
	if f := a.node("far").Frame(); f.MaxX() > 200 || f.MaxY() > 220 {
		t.Errorf("revealed at %v", f)
	}
}

// TestBoardPartialRepaint moves about at random and checks that repainting what
// changed gives the same picture as painting everything.
func TestBoardPartialRepaint(t *testing.T) {
	step := clock(t)
	rnd := rand.New(rand.NewPCG(1, 2))
	l := newList(40)
	inner, cam := &Camera{Zoom: 0.7}, &Camera{}
	hot := 0
	tile := func(cx *Ctx, i int) *Node {
		k := "t" + strconv.Itoa(i)
		n := Col(
			Label("Tile "+strconv.Itoa(i), body(), fg),
			List(len(l.titles), 52, func(j int) *Node { return l.row(cx, j).Key(k + "row" + strconv.Itoa(j)) }).Key(k+"list").Grow(1),
		).Key(k).W(180).H(150).Pad(geom.All(6)).Radius(9).Bg(panel).Border(1, muted).Shadow(gfx.Color{A: 120}, 12, 4).Focusable()
		if i == hot {
			n.Bg(selected)
		}
		return n
	}
	view := func(cx *Ctx) *Node {
		var tiles []*Node
		for i := range 6 {
			tiles = append(tiles, tile(cx, i).At(float32(i%3)*200, float32(i/3)*170))
		}
		tiles = append(tiles, Board(inner, Col().W(80).H(60).Radius(8).Bg(accent).At(10, 10), Label("nested", body(), fg).At(20, 80)).Key("nested").Bg(selected).W(150).H(120).At(90, 60))
		return Col(Col().H(30).Bg(selected), Board(cam, tiles...).Key("board").Grow(1).Bg(gfx.Hex(0x202030)).Grid(24, muted)).Pad(geom.All(5))
	}
	a := &app{r: NewRoot(view), c: gfx.NewCanvas(900, 700, 2), h: &host{}}
	a.r.SetHost(a.h)
	a.r.Draw(a.c)
	for i := range 250 {
		p := geom.Point{X: rnd.Float32() * 450, Y: rnd.Float32() * 350}
		d := geom.Point{X: rnd.Float32()*40 - 20, Y: rnd.Float32()*40 - 20}
		switch rnd.IntN(8) {
		case 0:
			a.r.Dispatch(input.Event{Kind: input.Magnify, Pos: p, Delta: geom.Point{X: rnd.Float32()*0.6 - 0.3}}, a.h)
		case 1:
			a.r.Dispatch(wheel(p, d, 0), a.h)
		case 2:
			a.r.Focus("t" + strconv.Itoa(rnd.IntN(6)))
		case 3:
			hot = rnd.IntN(7)
		case 4:
			cam.Show(geom.Rect{X: rnd.Float32() * 400, W: 180, H: 150}, 0.3+2*rnd.Float64())
		case 5, 6:
			a.r.Dispatch(move(p), a.h)
		case 7:
			a.r.Dispatch(wheel(p, d, input.Command), a.h)
		}
		step(30 * time.Millisecond)
		a.r.Draw(a.c)
		got := bytes.Clone(a.c.Pix)
		a.r.RepaintAll()
		a.r.Draw(a.c)
		if !bytes.Equal(got, a.c.Pix) {
			for j := range got {
				if got[j] != a.c.Pix[j] {
					t.Fatalf("step %d: pixel %d,%d is %d, want %d; zoom %v", i, j/4%a.c.Width, j/4/a.c.Width, got[j], a.c.Pix[j], cam.Zoom)
				}
			}
		}
	}
}

// TestBoardPaintsAsScaled checks that a board at twice the size is the same
// picture as a canvas with twice the pixels.
func TestBoardPaintsAsScaled(t *testing.T) {
	l := newList(8)
	content := func(cx *Ctx) *Node { return Col(l.view(cx)).W(300).H(200) }
	want := newApp(600, 400, content)
	want.c = gfx.NewCanvas(600, 400, 2)
	want.r.Draw(want.c)
	got := newApp(600, 400, func(cx *Ctx) *Node { return Board(&Camera{Zoom: 2}, content(cx)).Key("board") })
	if !bytes.Equal(got.c.Pix, want.c.Pix) {
		t.Error("zooming to 2 is not the same as painting at 2")
	}
}

func BenchmarkBoardPan(b *testing.B)  { benchBoard(b, false) }
func BenchmarkBoardZoom(b *testing.B) { benchBoard(b, true) }

func benchBoard(b *testing.B, zoom bool) {
	l := newList(100)
	cam := &Camera{Zoom: 0.6}
	r := NewRoot(func(cx *Ctx) *Node {
		var tiles []*Node
		for i := range 24 {
			k := strconv.Itoa(i)
			tiles = append(tiles, Col(
				Label("Tile", l.title, fg),
				List(len(l.titles), 52, func(j int) *Node { return l.row(cx, j).Key(k + "row" + strconv.Itoa(j)) }).Key(k+"list").Grow(1),
			).Key(k).W(480).H(360).Pad(geom.All(8)).Radius(10).Bg(panel).At(float32(i%6)*500, float32(i/6)*380))
		}
		return Board(cam, tiles...).Key("board")
	})
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Draw(c)
	i := 0
	var st frameStats
	for b.Loop() {
		if zoom {
			cam.Zoom = 0.6 + 0.3*math.Sin(float64(i)/40)
		} else {
			cam.X = 200 + 200*math.Sin(float64(i)/40)
		}
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}
