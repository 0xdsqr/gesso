package ui

import (
	"bytes"
	"strconv"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

func button(k string, fn func()) *Node {
	return Row(Label(k, body(), fg)).Key(k).H(30).W(80).OnClick(fn).Focusable()
}

func TestClick(t *testing.T) {
	clicks := 0
	a := newApp(200, 100, func(cx *Ctx) *Node { return Col(button("ok", func() { clicks++ })) })
	a.click("ok")
	if clicks != 1 {
		t.Fatalf("clicks = %d", clicks)
	}
	if a.h.invalidated == 0 {
		t.Error("click did not ask for a redraw")
	}
	p := at(a.node("ok"))
	a.send(down(p), up(geom.Point{X: 190, Y: 90}))
	if clicks != 1 {
		t.Error("releasing outside the node clicked it")
	}
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Button: input.ButtonRight}, input.Event{Kind: input.MouseUp, Pos: p, Button: input.ButtonRight})
	if clicks != 1 {
		t.Error("right button clicked")
	}
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Button: input.ButtonMiddle}, input.Event{Kind: input.MouseUp, Pos: p, Button: input.ButtonMiddle})
	if clicks != 1 {
		t.Error("middle button clicked")
	}
}

func TestDoubleClick(t *testing.T) {
	single, double := 0, 0
	a := newApp(200, 100, func(cx *Ctx) *Node {
		return Col(button("b", func() { single++ }).OnDoubleClick(func() { double++ }))
	})
	p := at(a.node("b"))
	a.send(down(p), up(p))
	second := up(p)
	second.Clicks = 2
	a.send(down(p), second)
	if single != 1 || double != 1 {
		t.Errorf("single %d, double %d; want 1, 1", single, double)
	}
}

func TestDoubleClickWithoutClickHandler(t *testing.T) {
	double := 0
	a := newApp(200, 100, func(cx *Ctx) *Node {
		return Col(Col().Key("d").W(50).H(50).OnDoubleClick(func() { double++ }))
	})
	p := at(a.node("d"))
	second := up(p)
	second.Clicks = 2
	a.send(down(p), up(p), down(p), second)
	if double != 1 {
		t.Errorf("double clicks = %d", double)
	}
}

func TestHoverAndPress(t *testing.T) {
	var hovered, pressed bool
	a := newApp(200, 100, func(cx *Ctx) *Node {
		hovered, pressed = cx.Hovered("b"), cx.Pressed("b")
		return Col(button("b", func() {}))
	})
	p := at(a.node("b"))
	a.send(move(p))
	if !hovered || a.h.cursor != input.CursorPointer {
		t.Errorf("hover: %v, cursor %v", hovered, a.h.cursor)
	}
	a.send(down(p))
	if !pressed {
		t.Error("not pressed")
	}
	a.send(up(p), input.Event{Kind: input.MouseLeave})
	if hovered || pressed || a.h.cursor != input.CursorDefault {
		t.Errorf("after leaving: hovered %v pressed %v cursor %v", hovered, pressed, a.h.cursor)
	}
}

func TestFocusAndKeys(t *testing.T) {
	var ran string
	a := newApp(300, 200, func(cx *Ctx) *Node {
		return Col(
			button("a", func() { ran = "a" }),
			Col().H(10),
			button("b", func() { ran = "b" }),
			button("c", func() { ran = "c" }),
		)
	})
	r := a.r
	a.send(key(input.KeyTab, 0))
	if r.FocusedKey() != "a" {
		t.Fatalf("first Tab focused %q", r.FocusedKey())
	}
	a.send(key(input.KeyTab, 0), key(input.KeyTab, 0), key(input.KeyTab, 0))
	if r.FocusedKey() != "a" {
		t.Errorf("Tab did not wrap: %q", r.FocusedKey())
	}
	a.send(key(input.KeyTab, input.Shift))
	if r.FocusedKey() != "c" {
		t.Errorf("Shift-Tab went to %q", r.FocusedKey())
	}
	a.send(key(input.KeyEnter, 0))
	if ran != "c" {
		t.Errorf("Return ran %q", ran)
	}
	ran = ""
	a.send(key(input.KeySpace, 0))
	if ran != "c" {
		t.Errorf("Space ran %q", ran)
	}
	a.send(key(input.KeyEscape, 0))
	if r.FocusedKey() != "" {
		t.Errorf("Escape left focus on %q", r.FocusedKey())
	}
	a.click("b")
	if r.FocusedKey() != "b" {
		t.Errorf("click focused %q", r.FocusedKey())
	}
	r.Blur()
	r.Focus("a")
	var visible bool
	a.r.view = func(cx *Ctx) *Node {
		visible = cx.FocusVisible("a") && cx.Focused("a")
		return Col(button("a", nil))
	}
	a.r.Draw(a.c)
	if !visible {
		t.Error("Root.Focus did not show the focus ring")
	}
}

func TestOnKeyBubblesAndShortcuts(t *testing.T) {
	var log []string
	a := newApp(200, 100, func(cx *Ctx) *Node {
		inner := button("inner", nil).OnKey(func(ev input.Event) bool {
			log = append(log, "inner")
			return ev.Key == 'i'
		})
		return Col(Col(inner).Key("outer").OnKey(func(ev input.Event) bool {
			log = append(log, "outer")
			return ev.Key == 'o'
		})).Shortcut('s', input.Command, func() { log = append(log, "save") })
	})
	if !a.send(key('s', input.Command)) || len(log) != 1 || log[0] != "save" {
		t.Fatalf("root shortcut without focus: %v", log)
	}
	a.r.Focus("inner")
	log = nil
	a.send(key('i', 0))
	a.send(key('o', 0))
	a.send(key('s', input.Command))
	want := []string{"inner", "inner", "outer", "inner", "outer", "save"}
	if len(log) != len(want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("log = %v, want %v", log, want)
		}
	}
	if a.send(key('s', input.Command|input.Shift)) {
		t.Error("shortcut matched with extra modifiers")
	}
}

func TestStatePersistsAndIsForgotten(t *testing.T) {
	ask := true
	var got *int
	a := newApp(100, 100, func(cx *Ctx) *Node {
		if ask {
			got = State[int](cx, "n")
		}
		return Col()
	})
	*got = 7
	a.r.Draw(a.c)
	if *got != 7 {
		t.Fatalf("state lost: %d", *got)
	}
	ask = false
	a.r.Draw(a.c)
	ask = true
	a.r.Draw(a.c)
	if *got != 0 {
		t.Errorf("state not forgotten when unused: %d", *got)
	}
	var s *string
	a.r.view = func(cx *Ctx) *Node { s = State[string](cx, "n"); return Col() }
	a.r.Draw(a.c)
	if *s != "" {
		t.Error("type change kept the old value")
	}
}

func TestAnimate(t *testing.T) {
	target := float32(0)
	var v float32
	a := newApp(100, 100, func(cx *Ctx) *Node {
		v = cx.Animate("x", target, time.Hour)
		return Col()
	})
	if v != 0 || a.r.Animating() {
		t.Fatalf("first frame: v %v animating %v", v, a.r.Animating())
	}
	target = 100
	frames := a.h.frames
	a.r.Draw(a.c)
	if !a.r.Animating() || a.h.frames == frames || v >= 100 {
		t.Errorf("after retarget: v %v animating %v frames %d", v, a.r.Animating(), a.h.frames)
	}
}

func TestFocusedListScrollsFromKeyboard(t *testing.T) {
	a := newApp(200, 100, func(cx *Ctx) *Node {
		return Col(List(1000, 20, func(i int) *Node {
			return Label(strconv.Itoa(i), body(), fg)
		}).Key("list").Focusable().Grow(1))
	})
	steps := []struct {
		k    input.Key
		want float32
	}{
		{input.KeyArrowDown, 20},
		{input.KeyArrowDown, 40},
		{input.KeyArrowUp, 20},
		{input.KeyPageDown, 100},
		{input.KeyPageUp, 20},
		{input.KeyEnd, 1000*20 - 100},
		{input.KeyArrowDown, 1000*20 - 100},
		{input.KeyHome, 0},
		{input.KeyArrowUp, 0},
	}
	a.r.Focus("list")
	for _, s := range steps {
		if !a.send(key(s.k, 0)) {
			t.Fatalf("key %v not handled", s.k)
		}
		if got := a.r.ScrollOffset("list"); got != s.want {
			t.Fatalf("after key %v offset = %v, want %v", s.k, got, s.want)
		}
	}
	if a.send(key(input.KeyArrowDown, input.Command)) {
		t.Error("Command-Down was handled by the list")
	}
	a.r.Blur()
	if a.send(key(input.KeyArrowDown, 0)) {
		t.Error("an unfocused list scrolled")
	}
}

func TestListBuildsOnlyVisibleRows(t *testing.T) {
	built := map[int]bool{}
	a := newApp(200, 100, func(cx *Ctx) *Node {
		clear(built)
		return Col(List(10000, 20, func(i int) *Node {
			built[i] = true
			return Row(Label(strconv.Itoa(i), body(), fg)).Key("row" + strconv.Itoa(i))
		}).Key("list").Grow(1))
	})
	if len(built) > 6 || !built[0] || !built[4] {
		t.Fatalf("built rows %v", built)
	}
	a.r.RevealRow("list", 5000)
	a.r.Draw(a.c)
	if !built[5000] || built[0] || len(built) > 6 {
		t.Errorf("after RevealRow built %v", built)
	}
	if got := a.node("row5000").Frame(); got.Y < 0 || got.MaxY() > 100 {
		t.Errorf("revealed row at %v, outside the view", got)
	}
	a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 10, Y: 10}, Delta: geom.Point{Y: -1e9}, Precise: true})
	if !built[9999] {
		t.Error("scrolling to the end did not build the last row")
	}
}

func TestScrollY(t *testing.T) {
	a := newApp(100, 100, func(cx *Ctx) *Node {
		col := Col().Key("s").ScrollY().Grow(1)
		for i := range 20 {
			col.Add(Col().H(20).Key("r" + strconv.Itoa(i)))
		}
		return Col(col)
	})
	p := geom.Point{X: 50, Y: 50}
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{Y: -30}, Precise: true})
	if got := a.r.ScrollOffset("s"); got != 30 {
		t.Errorf("offset after scrolling = %v", got)
	}
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{Y: -1e6}, Precise: true})
	if got := a.r.ScrollOffset("s"); got != 300 {
		t.Errorf("offset not clamped to content: %v", got)
	}
	a.r.SetScrollOffset("s", 0)
	a.r.Reveal("r10")
	a.r.Draw(a.c)
	if f := a.node("r10").Frame(); f.Y < 0 || f.MaxY() > 100 {
		t.Errorf("Reveal left r10 at %v", f)
	}
}

func TestWheelGlides(t *testing.T) {
	advance := clock(t)
	a := newApp(100, 100, func(cx *Ctx) *Node {
		col := Col().Key("s").ScrollY().Grow(1)
		for range 20 {
			col.Add(Col().H(20))
		}
		return Col(col)
	})
	a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 50, Y: 50}, Delta: geom.Point{Y: -40}})
	if got := a.r.ScrollOffset("s"); got >= 40 || !a.r.Animating() {
		t.Errorf("wheel scroll jumped to %v (animating %v)", got, a.r.Animating())
	}
	advance(time.Second)
	a.r.Draw(a.c)
	if got := a.r.ScrollOffset("s"); got != 40 {
		t.Errorf("glide ended at %v, want 40", got)
	}
}

func TestOverlay(t *testing.T) {
	dismissed := 0
	open, modal, clicked := true, false, 0
	a := newApp(300, 300, func(cx *Ctx) *Node {
		if open {
			cx.Overlay(Overlay{Anchor: "anchor", Place: Below, Gap: 4, Modal: modal, OnDismiss: func() { dismissed++ }}, func() *Node {
				return Col().Key("pop").W(100).H(50)
			})
		}
		return Col(Col().H(100), button("anchor", func() { clicked++ }), Spacer(), button("bottom", func() { clicked++ }))
	})
	anchor, pop := a.node("anchor").Frame(), a.node("pop").Frame()
	// The popover keeps an 8-point margin from the window edge.
	if pop.Y != anchor.MaxY()+4 || pop.X != max(anchor.X, 8) {
		t.Errorf("popover at %v, anchor %v", pop, anchor)
	}
	a.click("bottom")
	if dismissed != 1 || clicked != 0 {
		t.Errorf("outside click: dismissed %d, clicked %d", dismissed, clicked)
	}
	a.send(key(input.KeyEscape, 0))
	if dismissed != 2 {
		t.Errorf("Escape dismissed %d times", dismissed)
	}
	modal = true
	a.r.Draw(a.c)
	a.send(key(input.KeyTab, 0))
	if f := a.r.FocusedKey(); f != "" {
		t.Errorf("Tab escaped a modal to %q", f)
	}
}

func TestModalWithoutDismiss(t *testing.T) {
	clicked := 0
	a := newApp(300, 300, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Place: Centered, Modal: true}, func() *Node {
			return Col(button("inside", nil)).Key("dlg").W(100)
		})
		return Col(button("behind", func() { clicked++ }))
	})
	a.click("behind")
	if clicked != 0 {
		t.Error("click reached the tree behind a modal")
	}
	a.send(key(input.KeyTab, 0), key(input.KeyTab, 0))
	if f := a.r.FocusedKey(); f != "inside" {
		t.Errorf("Tab in a modal focused %q", f)
	}
}

func TestOverlayFlipsAndStaysInWindow(t *testing.T) {
	a := newApp(300, 200, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Anchor: "a", Place: Below}, func() *Node { return Col().Key("pop").W(500).H(80) })
		return Col(Spacer(), button("a", nil))
	})
	anchor, pop := a.node("a").Frame(), a.node("pop").Frame()
	if pop.MaxY() > anchor.Y {
		t.Errorf("popover did not flip above: %v, anchor %v", pop, anchor)
	}
	if pop.X < 0 || pop.MaxX() > 300 {
		t.Errorf("popover outside the window: %v", pop)
	}
}

func TestOpenState(t *testing.T) {
	var cx0 *Ctx
	open := false
	a := newApp(100, 100, func(cx *Ctx) *Node { cx0, open = cx, cx.Open("m"); return Col() })
	cx0.SetOpen("m", true)
	a.r.Draw(a.c)
	if !open || a.h.invalidated == 0 {
		t.Errorf("SetOpen: open %v, invalidated %d", open, a.h.invalidated)
	}
	cx0.SetOpen("m", false)
	a.r.Draw(a.c)
	if open {
		t.Error("still open")
	}
}

func TestTooltip(t *testing.T) {
	advance := clock(t)
	a := newApp(300, 200, func(cx *Ctx) *Node { return Col(button("b", nil).Tooltip("Hint")) })
	a.send(move(at(a.node("b"))))
	if len(a.r.layers) != 0 || len(a.h.after) == 0 {
		t.Fatalf("tooltip shown at once (%d layers), or no wake-up asked (%v)", len(a.r.layers), a.h.after)
	}
	advance(time.Second)
	a.r.Draw(a.c)
	if len(a.r.layers) != 1 {
		t.Errorf("tooltip not shown after the delay: %d layers", len(a.r.layers))
	}
}

func TestContextMenuAndWindowDrag(t *testing.T) {
	var where geom.Point
	a := newApp(200, 200, func(cx *Ctx) *Node {
		return Col(Row().H(40).DragWindow(), Col().Key("ctx").Grow(1).OnContextMenu(func(p geom.Point) { where = p }))
	})
	p := geom.Point{X: 50, Y: 100}
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Button: input.ButtonRight})
	if where != p {
		t.Errorf("context menu at %v", where)
	}
	bar := geom.Point{X: 50, Y: 10}
	if !a.r.WindowDragAt(bar) || a.r.WindowDragAt(p) {
		t.Error("WindowDragAt is wrong")
	}
	a.send(down(bar))
	dbl := down(bar)
	dbl.Clicks = 2
	a.send(dbl)
	if a.h.drags != 1 || a.h.zooms != 1 {
		t.Errorf("drags %d, zooms %d", a.h.drags, a.h.zooms)
	}
}

func TestDragAndDrop(t *testing.T) {
	var got []Drop
	var dragging, hover bool
	a := newApp(300, 200, func(cx *Ctx) *Node {
		dragging, hover = cx.Dragging("card"), cx.DropHover("bin")
		return Row(
			Col().Key("card").W(80).H(80).Draggable("card-1"),
			Spacer(),
			Col().Key("bin").W(80).H(80).OnDrop(func(d Drop) bool { return d.Data != nil || len(d.Paths) > 0 }, func(d Drop) { got = append(got, d) }),
		)
	})
	src, dst := at(a.node("card")), at(a.node("bin"))
	a.send(down(src), move(geom.Point{X: src.X + 10, Y: src.Y}))
	if !dragging {
		t.Fatal("drag did not start")
	}
	a.send(move(dst))
	if !hover {
		t.Error("target not highlighted")
	}
	a.send(up(dst))
	if len(got) != 1 || got[0].Data != "card-1" || dragging {
		t.Fatalf("drops %v, dragging %v", got, dragging)
	}

	if !a.send(input.Event{Kind: input.DragEnter, Pos: dst, Paths: []string{"/tmp/x"}}) {
		t.Error("accepted external drag was refused")
	}
	if !hover {
		t.Error("external drag not highlighted")
	}
	a.send(input.Event{Kind: input.DragDrop, Pos: dst, Paths: []string{"/tmp/x"}})
	if len(got) != 2 || got[1].Paths[0] != "/tmp/x" {
		t.Errorf("external drop: %v", got)
	}
	if a.send(input.Event{Kind: input.DragEnter, Pos: dst, Text: "words"}) {
		t.Error("drag of text the target refuses was accepted")
	}

	a.send(input.Event{Kind: input.DragEnter, Pos: dst, Paths: []string{"/tmp/y"}})
	a.send(input.Event{Kind: input.DragLeave})
	if hover {
		t.Error("DragLeave left the target highlighted")
	}

	a.send(down(src), move(geom.Point{X: src.X + 10, Y: src.Y}), move(dst))
	a.send(key(input.KeyEscape, 0))
	if dragging || hover {
		t.Error("Escape did not cancel the drag")
	}
	a.send(up(dst))
	if len(got) != 2 {
		t.Errorf("a cancelled drag dropped: %v", got)
	}
}

func TestSmallMoveIsAClickNotADrag(t *testing.T) {
	clicked := 0
	a := newApp(200, 200, func(cx *Ctx) *Node {
		return Col(Col().Key("card").W(80).H(80).Draggable(1).OnClick(func() { clicked++ }))
	})
	p := at(a.node("card"))
	a.send(down(p), move(geom.Point{X: p.X + 1, Y: p.Y}), up(p))
	if clicked != 1 {
		t.Errorf("clicked %d", clicked)
	}
}

func TestPartialRepaint(t *testing.T) {
	label := "one"
	draws := 0
	a := newApp(200, 200, func(cx *Ctx) *Node {
		return Col(
			Label(label, body(), fg).Key("l"),
			Draw(func(c *gfx.Canvas, r geom.Rect) { draws++ }).H(20).Version(1),
		)
	})
	if a.c.Damage != (geom.Rect{W: 200, H: 200}) {
		t.Errorf("first frame damage = %v, want the whole window", a.c.Damage)
	}
	draws = 0
	a.r.Draw(a.c)
	if !a.c.Damage.Empty() || draws != 0 {
		t.Errorf("unchanged frame: damage %v, %d draws", a.c.Damage, draws)
	}
	label = "two"
	a.r.Draw(a.c)
	d := a.c.Damage
	if d.Empty() || d.W*d.H > 200*200/4 {
		t.Errorf("changing one label damaged %v", d)
	}
	a.r.RepaintAll()
	a.r.Draw(a.c)
	if a.c.Damage != (geom.Rect{W: 200, H: 200}) {
		t.Errorf("RepaintAll damage = %v", a.c.Damage)
	}
}

func TestDamageCoversMovesRemovalsResizeAndModal(t *testing.T) {
	y, show, modal := float32(0), true, false
	a := newApp(200, 200, func(cx *Ctx) *Node {
		if modal {
			cx.Overlay(Overlay{Place: Centered, Modal: true}, func() *Node { return Col().W(20).H(20) })
		}
		box := Col().W(20).H(20).Bg(fg).Offset(0, y)
		if !show {
			box = Col()
		}
		return Stack(box)
	})
	covers := func(d, r geom.Rect) bool {
		return d.X <= r.X && d.Y <= r.Y && d.MaxX() >= r.MaxX() && d.MaxY() >= r.MaxY()
	}
	y = 100
	a.r.Draw(a.c)
	if d := a.c.Damage; !covers(d, rect(0, 0, 20, 20)) || !covers(d, rect(0, 100, 20, 20)) {
		t.Errorf("moving a node damaged %v; want its old and new places", d)
	}
	show = false
	a.r.Draw(a.c)
	if d := a.c.Damage; !covers(d, rect(0, 100, 20, 20)) {
		t.Errorf("removing a node damaged %v", d)
	}
	a.r.Draw(a.c)
	a.c.Resize(150, 150, 1)
	a.r.Draw(a.c)
	if a.c.Damage != rect(0, 0, 150, 150) {
		t.Errorf("resize damaged %v", a.c.Damage)
	}
	a.c.Resize(150, 150, 2)
	a.r.Draw(a.c)
	if a.c.Damage != rect(0, 0, 75, 75) {
		t.Errorf("scale change damaged %v", a.c.Damage)
	}
	modal = true
	a.r.Draw(a.c)
	if a.c.Damage != rect(0, 0, 75, 75) {
		t.Errorf("opening a modal damaged %v; the scrim covers the window", a.c.Damage)
	}
}

func TestUnversionedDrawRepaints(t *testing.T) {
	draws := 0
	a := newApp(100, 100, func(cx *Ctx) *Node {
		return Col(Draw(func(*gfx.Canvas, geom.Rect) { draws++ }).H(20))
	})
	before := draws
	a.r.Draw(a.c)
	if draws == before || a.c.Damage.Empty() {
		t.Error("a Draw without a version was not repainted")
	}
}

func TestBackgroundAndTheme(t *testing.T) {
	a := newApp(10, 10, func(cx *Ctx) *Node { return Col() })
	if a.r.Theme() == nil || !a.r.Theme().Dark {
		t.Error("default theme should be dark")
	}
	a.r.SetBackground(gfx.Hex(0x102030))
	a.r.Draw(a.c)
	if a.c.Pix[0] != 0x10 || a.c.Pix[1] != 0x20 || a.c.Pix[2] != 0x30 {
		t.Errorf("background = %v", a.c.Pix[:4])
	}
}

func TestTextInputReportsCaret(t *testing.T) {
	var f TextField
	a := newApp(200, 100, func(cx *Ctx) *Node {
		st := TextFieldStyle{Face: body(), Text: fg, Caret: fg}
		return Col(Row(f.Node(st, "", cx.Focused("f")).Grow(1).textInput(&f)).Key("f").H(30).Focusable())
	})
	if active, _ := a.r.TextInput(); active {
		t.Error("text input active without focus")
	}
	a.r.Focus("f")
	a.r.Draw(a.c)
	active, caret := a.r.TextInput()
	if !active || caret.H == 0 {
		t.Errorf("TextInput = %v, %v", active, caret)
	}
}

func TestTooltipAfterLeavingAndReturning(t *testing.T) {
	advance := clock(t)
	a := newApp(300, 200, func(cx *Ctx) *Node { return Col(button("b", nil).Tooltip("Hint"), Spacer()) })
	p := at(a.node("b"))
	a.send(move(p))
	advance(100 * time.Millisecond)
	a.send(move(geom.Point{X: 200, Y: 150}))
	a.send(move(p))
	if len(a.h.after) != 2 {
		t.Errorf("wake-ups asked = %d, want one per hover", len(a.h.after))
	}
}

func TestModalTakesKeysFromFocusBehindIt(t *testing.T) {
	var f TextField
	st := TextFieldStyle{Face: body(), Text: fg}
	dialog, submitted, dismissed := false, 0, 0
	a := newApp(300, 200, func(cx *Ctx) *Node {
		if dialog {
			cx.Overlay(Overlay{Place: Centered, Modal: true, OnDismiss: func() { dialog = false; dismissed++ }}, func() *Node {
				return Col(button("ok", nil)).Key("dlg").W(100)
			})
		}
		in := Row(f.Node(st, "", cx.Focused("in"))).Key("in").H(30).Focusable().OnKey(func(ev input.Event) bool {
			if ev.Key == input.KeyEnter {
				submitted++
				return true
			}
			h, _ := f.Key(ev, Clipboard{})
			return h
		})
		return Col(in, Spacer()).Shortcut('k', input.Command, func() { dialog = true })
	})
	a.click("in")
	a.send(key('k', input.Command))
	if len(a.r.layers) != 1 {
		t.Fatal("modal did not open")
	}
	a.send(typed("x"), key(input.KeyEnter, 0))
	if f.Text() != "" || submitted != 0 {
		t.Errorf("keys reached the field behind a modal: text %q, submitted %d", f.Text(), submitted)
	}
	if active, _ := a.r.TextInput(); active {
		t.Error("TextInput reports the field behind a modal as active")
	}
	a.send(key(input.KeyTab, 0))
	if a.r.FocusedKey() != "ok" {
		t.Errorf("Tab from behind a modal focused %q, want the modal's button", a.r.FocusedKey())
	}
	a.r.Focus("in")
	a.send(key(input.KeyEscape, 0))
	if dismissed != 1 {
		t.Errorf("Escape dismissed the modal %d times", dismissed)
	}
	a.send(typed("y"))
	if f.Text() != "y" {
		t.Errorf("after the modal closed, typing gave %q", f.Text())
	}
}

func TestRevealRowAfterAppend(t *testing.T) {
	count := 10
	a := newApp(100, 100, func(cx *Ctx) *Node {
		return Col(List(count, 20, func(i int) *Node { return Col().H(20) }).Key("l").Grow(1))
	})
	a.r.RevealRow("l", count-1)
	a.r.Draw(a.c)
	count++
	a.r.RevealRow("l", count-1)
	a.r.Draw(a.c)
	if got, want := a.r.ScrollOffset("l"), float32(count*20-100); got != want {
		t.Errorf("revealed the appended row at offset %v, want %v", got, want)
	}
	a.r.RevealRow("l", count)
	a.r.Draw(a.c)
	if got, want := a.r.ScrollOffset("l"), float32(count*20-100); got != want {
		t.Errorf("revealing a row past the end moved the offset to %v", got)
	}
	a.r.RevealRow("l", 0)
	a.r.Draw(a.c)
	if got := a.r.ScrollOffset("l"); got != 0 {
		t.Errorf("revealing row 0 left the offset at %v", got)
	}
}

func TestScrollSettersStopWheelGlide(t *testing.T) {
	advance := clock(t)
	a := newApp(100, 100, func(cx *Ctx) *Node {
		s := Col().Key("s").ScrollY().Grow(1)
		for i := range 20 {
			s.Add(Col().Key("r" + strconv.Itoa(i)).H(20))
		}
		return Col(List(100, 20, func(i int) *Node { return Col().H(20) }).Key("l").Grow(1), s)
	})
	// The list fills the top half of the window, the column the bottom.
	wheel := func(y float32) {
		a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 50, Y: y}, Delta: geom.Point{Y: -40}})
	}
	check := func(name, key string, want float32) {
		t.Helper()
		advance(50 * time.Millisecond)
		a.r.Draw(a.c)
		advance(time.Second)
		a.r.Draw(a.c)
		if got := a.r.ScrollOffset(key); got != want {
			t.Errorf("%s set the offset to %v, but a wheel glide moved it to %v", name, want, got)
		}
	}
	wheel(25)
	a.r.RevealRow("l", 50)
	check("RevealRow", "l", 50*20+20-50)
	wheel(25)
	a.r.SetScrollOffset("l", 300)
	check("SetScrollOffset", "l", 300)
	a.r.SetScrollOffset("s", 300)
	a.r.Draw(a.c)
	wheel(75)
	a.r.Reveal("r1")
	check("Reveal", "s", 20)
}

func TestHorizontalWheelKeepsGlide(t *testing.T) {
	advance := clock(t)
	a := newApp(100, 100, func(cx *Ctx) *Node {
		return Col(List(100, 20, func(i int) *Node { return Col().H(20) }).Key("l").Grow(1))
	})
	p := geom.Point{X: 50, Y: 50}
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{Y: -40}})
	a.send(input.Event{Kind: input.Scroll, Pos: p, Delta: geom.Point{X: -10}})
	advance(time.Second)
	a.r.Draw(a.c)
	if got := a.r.ScrollOffset("l"); got != 40 {
		t.Errorf("a sideways wheel step during a glide left the offset at %v, want 40", got)
	}
}

func TestScrollForgottenWithNode(t *testing.T) {
	show := true
	a := newApp(100, 100, func(cx *Ctx) *Node {
		if !show {
			return Col()
		}
		return Col(List(100, 20, func(i int) *Node { return Col().H(20) }).Key("l").Grow(1))
	})
	a.r.SetScrollOffset("l", 200)
	a.r.Draw(a.c)
	show = false
	a.r.Draw(a.c)
	if len(a.r.scroll) != 0 {
		t.Errorf("scroll offsets kept for removed nodes: %v", a.r.scroll)
	}
	show = true
	a.r.Draw(a.c)
	if got := a.r.ScrollOffset("l"); got != 0 {
		t.Errorf("a list shown again kept offset %v", got)
	}
}

func TestTooltipWakesAfterClick(t *testing.T) {
	advance := clock(t)
	a := newApp(300, 200, func(cx *Ctx) *Node { return Col(button("b", nil).Tooltip("Hint"), Spacer()) })
	p := at(a.node("b"))
	a.send(move(p))
	advance(time.Second)
	a.r.Draw(a.c)
	if len(a.r.layers) != 1 {
		t.Fatal("tooltip not shown")
	}
	wakes := len(a.h.after)
	a.send(down(p), up(p))
	if len(a.r.layers) != 0 {
		t.Fatal("tooltip still shown right after the click")
	}
	if len(a.h.after) == wakes {
		t.Error("no wake-up asked after the click, so the tooltip waits for an unrelated redraw")
	}
	advance(time.Second)
	a.r.Draw(a.c)
	if len(a.r.layers) != 1 {
		t.Error("tooltip not shown again after the click")
	}
}

func TestOverflowingTextRepaintsCleanly(t *testing.T) {
	msg := "one two three four five six seven"
	view := func(cx *Ctx) *Node {
		return Col(Row(Text(msg, body(), fg).W(60)).H(16), Spacer())
	}
	a := newApp(200, 200, view)
	msg = "x"
	a.r.Draw(a.c)
	b := newApp(200, 200, view)
	if !bytes.Equal(a.c.Pix, b.c.Pix) {
		t.Error("partial repaint differs from a full one: text drawn outside its frame was left behind")
	}
}

func TestFocusDroppedWithNode(t *testing.T) {
	var f TextField
	st := TextFieldStyle{Face: body(), Text: fg}
	show, popup := true, true
	a := newApp(300, 200, func(cx *Ctx) *Node {
		if popup {
			cx.Overlay(Overlay{At: geom.Rect{X: 10, Y: 10}}, func() *Node { return button("pop", nil) })
		}
		c := Col()
		if show {
			c.Add(Row(f.Node(st, "", cx.Focused("in"))).Key("in").H(30).Focusable().OnKey(func(ev input.Event) bool {
				h, _ := f.Key(ev, Clipboard{})
				return h
			}))
		}
		return c
	})
	a.r.Focus("pop")
	a.r.Draw(a.c)
	if a.r.FocusedKey() != "pop" {
		t.Errorf("focus on a node in an overlay was dropped: %q", a.r.FocusedKey())
	}
	a.r.Focus("in")
	a.send(input.Event{Kind: input.Compose, Text: "に"})
	if !f.Composing() {
		t.Fatal("field not composing")
	}
	show = false
	a.r.Draw(a.c)
	if k := a.r.FocusedKey(); k != "" {
		t.Errorf("focus stayed on removed node %q", k)
	}
	if f.Composing() {
		t.Error("the removed field is still composing")
	}
	show = true
	a.r.Draw(a.c)
	if k := a.r.FocusedKey(); k != "" {
		t.Errorf("focus came back to %q when the node reappeared", k)
	}
}

func TestCtxNowFollowsClock(t *testing.T) {
	advance := clock(t)
	var got []time.Time
	a := newApp(100, 100, func(cx *Ctx) *Node { got = append(got, cx.Now()); return Col() })
	advance(time.Second)
	a.r.Draw(a.c)
	if len(got) != 2 || got[1].Sub(got[0]) != time.Second {
		t.Errorf("Ctx.Now gave %v, want the root's clock", got)
	}
}
