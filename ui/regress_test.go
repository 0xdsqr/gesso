package ui

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// stale returns how many bytes of the next frame a partial repaint gets wrong.
func stale(a *app) int {
	a.r.Draw(a.c)
	p := bytes.Clone(a.c.Pix)
	a.r.RepaintAll()
	a.r.Draw(a.c)
	n := 0
	for i := range p {
		if p[i] != a.c.Pix[i] {
			n++
		}
	}
	return n
}

var red, white = gfx.Hex(0xff0000), gfx.Hex(0xffffff)

func st() TextFieldStyle {
	return TextFieldStyle{Face: body(), Text: white, Placeholder: white, Caret: white, Selection: red}
}

func TestOffsetLabelSurvivesPartialRepaint(t *testing.T) {
	col := gfx.Hex(0x202020)
	b := newApp(200, 100, func(cx *Ctx) *Node {
		return Stack(
			Col(Col().W(40).H(20).Bg(col)).Pad(geom.Insets{Top: 50}),
			Col(Col(Label("badge", body(), white).Offset(0, 50)).H(20)),
		)
	})
	col = gfx.Hex(0x404040)
	if n := stale(b); n > 0 {
		t.Errorf("offset label erased: %d bytes", n)
	}
}

func TestSwappedFieldRepaints(t *testing.T) {
	var x, y TextField
	x.SetText("draft for alice")
	y.SetText("DRAFT FOR BOBBY")
	cur := &x
	a := newApp(200, 40, func(cx *Ctx) *Node { return Col(cur.Node(st(), "", false).Key("draft")) })
	cur = &y
	if n := stale(a); n > 0 {
		t.Errorf("swapped field not repainted: %d bytes", n)
	}
}

func TestZeroHeightHides(t *testing.T) {
	h := float32(1)
	a := newApp(200, 200, func(cx *Ctx) *Node {
		return Col(Col(Label("body", body(), white), Label("more", body(), white)).Key("p").H(h).Clip())
	})
	t.Log("H=1:", a.node("p").Frame().H)
	h = 0
	a.r.Draw(a.c)
	if g := a.node("p").Frame().H; g != 0 {
		t.Errorf("H(0) gave %v", g)
	}
}

func TestComposingOverSelectionReportsChange(t *testing.T) {
	var f TextField
	f.SetText("hello")
	f.SelectAll()
	_, ch := f.Key(input.Event{Kind: input.Compose, Text: "k"}, Clipboard{})
	t.Logf("compose changed=%v Text=%q", ch, f.Text())
	_, ch2 := f.Key(input.Event{Kind: input.Compose, Text: ""}, Clipboard{})
	if f.Text() != "hello" && !ch && !ch2 {
		t.Errorf("text silently became %q", f.Text())
	}
}

func TestMandatoryModalKeepsLayersBelow(t *testing.T) {
	d := 0
	a := newApp(300, 200, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Place: Centered, OnDismiss: func() { d++ }}, func() *Node { return Col().Key("A").W(100).H(100) })
		cx.Overlay(Overlay{Place: Centered, Modal: true}, func() *Node { return Col().Key("B").W(50).H(50) })
		return Col()
	})
	a.send(down(geom.Point{X: 5, Y: 5}))
	t.Log("after click", d)
	a.send(key(input.KeyEscape, 0))
	if d > 0 {
		t.Errorf("layer under modal dismissed %d times", d)
	}
}

func TestTabScrollsInOverlay(t *testing.T) {
	a := newApp(300, 200, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Place: Centered, Modal: true, OnDismiss: func() {}}, func() *Node {
			s := Col().Key("s").ScrollY().H(60).W(100)
			for _, k := range []string{"a", "b", "c", "d", "e"} {
				s.Add(Col().Key(k).H(30).Focusable())
			}
			return s
		})
		return Col()
	})
	for i := 0; i < 4; i++ {
		a.send(key(input.KeyTab, 0))
	}
	f, s := a.node(a.r.FocusedKey()).Frame(), a.node("s").Frame()
	if f.MaxY() > s.MaxY() {
		t.Errorf("focused %s at %v outside %v, offset %v", a.r.FocusedKey(), f, s, a.r.ScrollOffset("s"))
	}
}

func TestFocusingScrollViewKeepsOffset(t *testing.T) {
	a := newApp(300, 100, func(cx *Ctx) *Node {
		return Col(Col(Col().H(500)).Key("s").ScrollY().Focusable().Pad(geom.All(16)).Grow(1), Col().Key("btn").H(20).Focusable())
	})
	a.r.SetScrollOffset("s", 200)
	a.r.Draw(a.c)
	a.send(key(input.KeyTab, 0))
	if o := a.r.ScrollOffset("s"); o != 200 {
		t.Errorf("focusing %s scrolled it to %v", a.r.FocusedKey(), o)
	}
}

func TestHugeListScrollsByPoints(t *testing.T) {
	a := newApp(300, 200, func(cx *Ctx) *Node {
		return List(1_000_000, 20, func(i int) *Node { return Col() }).Key("l")
	})
	for _, off := range []float32{4e6, 1.8e7} {
		a.r.SetScrollOffset("l", off)
		a.r.Draw(a.c)
		for i := 0; i < 50; i++ {
			a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 5, Y: 5}, Precise: true, Delta: geom.Point{Y: -1}})
		}
		if g := a.r.ScrollOffset("l") - off; g != 50 {
			t.Errorf("at %v scrolling 50x1pt moved %v", off, g)
		}
	}
}

func TestTitleBarDragsWhileFocused(t *testing.T) {
	a := newApp(300, 100, func(cx *Ctx) *Node {
		return Col(Col().H(30).DragWindow(), Col().Key("f").H(20).Focusable().OnClick(func() {}))
	})
	a.click("f")
	bar := geom.Point{X: 50, Y: 10}
	a.send(down(bar), up(bar))
	if a.h.drags != 1 {
		t.Errorf("drags after press on bar with focus = %d", a.h.drags)
	}
	a.send(down(bar))
	t.Log("second press:", a.h.drags)
}

func TestAnimateUndefinedSettles(t *testing.T) {
	adv := clock(t)
	a := newApp(100, 100, func(cx *Ctx) *Node {
		cx.Animate("x", float32(math.NaN()), 100*time.Millisecond)
		return Col()
	})
	for i := 0; i < 10; i++ {
		adv(time.Second)
		a.r.Draw(a.c)
	}
	if a.r.Animating() {
		t.Error("NaN target animates forever")
	}
}

func TestOverlayTakingFocusRebuilds(t *testing.T) {
	menu := false
	a := newApp(200, 100, func(cx *Ctx) *Node {
		if menu {
			cx.Overlay(Overlay{Place: Centered, OnDismiss: func() {}}, func() *Node {
				cx.Focus("m")
				return Col().Key("m").W(20).H(20)
			})
		}
		bg := gfx.Hex(0x101010)
		if cx.Focused("f") {
			bg = red
		}
		return Col(Col().Key("f").H(20).Focusable().Bg(bg))
	})
	a.click("f")
	menu = true
	a.h.invalidated, a.h.frames = 0, 0
	a.r.Draw(a.c)
	if a.r.FocusedKey() == "m" && a.node("f").bg == red && a.h.invalidated+a.h.frames == 0 {
		t.Error("f still drawn focused and no redraw asked")
	}
	menu = false
	a.r.Draw(a.c)
	t.Log("focus after:", a.r.FocusedKey(), a.h.invalidated+a.h.frames)
}

func TestAreaMasks(t *testing.T) {
	var f TextField
	f.Multiline = true
	f.SetText("secret")
	s := st()
	s.Mask = '•'
	newApp(200, 60, func(cx *Ctx) *Node { return Col(f.AreaNode(s, "", true, 0, 19, 1).Key("a")) })
	f.SelectAll()
	got := ""
	f.Key(key('c', input.Command), Clipboard{Set: func(s string) { got = s }})
	if got != "" || f.shown == "secret" {
		t.Errorf("mask ignored: shown %q copied %q", f.shown, got)
	}
}

func TestLineEndInLongWord(t *testing.T) {
	var f TextField
	f.Multiline = true
	f.SetText("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	newApp(100, 200, func(cx *Ctx) *Node { return Col(f.AreaNode(st(), "", true, 0, 19, 1).Key("a")) })
	f.Select(0, 0)
	first := f.lines[0]
	f.Key(key(input.KeyArrowRight, input.Command), Clipboard{})
	_, c := f.Selection()
	t.Logf("line 0 %v, cmd+right caret %d", first, c)
	if c != first.end {
		t.Error("End stops short")
	}
}

func TestUndefinedSizes(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for _, v := range []float32{nan, inf, -5, 1e30} {
		for i, f := range []func(*Node) *Node{
			func(n *Node) *Node { return n.W(v) }, func(n *Node) *Node { return n.H(v) },
			func(n *Node) *Node { return n.Grow(v) }, func(n *Node) *Node { return n.Radius(v) },
			func(n *Node) *Node { return n.Gap(v) }, func(n *Node) *Node { return n.Pad(geom.All(v)) },
			func(n *Node) *Node { return n.Border(v, white) }, func(n *Node) *Node { return n.Offset(v, v) },
			func(n *Node) *Node { return n.Shadow(white, v, v) },
		} {
			done := make(chan any, 1)
			go func() {
				defer func() { done <- recover() }()
				r := NewRoot(func(cx *Ctx) *Node {
					return Row(f(Col(Label("x", body(), white), Text("yy zz", body(), white)).Bg(red).Key("n")), Col().Bg(white).Grow(1))
				})
				c := gfx.NewCanvas(100, 100, 1)
				r.Draw(c)
				r.Draw(c)
			}()
			select {
			case e := <-done:
				if e != nil {
					t.Errorf("v=%v prop %d panic %v", v, i, e)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("v=%v prop %d hangs", v, i)
			}
		}
	}
	for _, s := range []int{0, 1} {
		r := NewRoot(func(cx *Ctx) *Node { return Col(List(5, 10, func(int) *Node { return Col() }).Key("l").Grow(1)) })
		r.Draw(gfx.NewCanvas(s, s, 1))
	}
}

func TestShortcutsWorkUnderToast(t *testing.T) {
	ran := 0
	a := newApp(300, 200, func(cx *Ctx) *Node {
		cx.Overlay(Overlay{Place: Below, At: geom.Rect{W: 10, H: 10}}, func() *Node { return Col().Key("toast").W(100).H(20) })
		return Col().Shortcut('k', input.Command, func() { ran++ })
	})
	a.send(key('k', input.Command))
	if ran != 1 {
		t.Error("root shortcut dead while a non-blocking overlay shows")
	}
}

func TestSwappedFieldStopsComposing(t *testing.T) {
	var x, y TextField
	cur := &x
	a := newApp(200, 40, func(cx *Ctx) *Node {
		f := cur
		return Col(Col(f.Node(st(), "", cx.Focused("d"))).Key("d").Focusable().OnKey(func(e input.Event) bool { h, _ := f.Key(e, Clipboard{}); return h }))
	})
	a.r.Focus("d")
	a.r.Draw(a.c)
	a.send(input.Event{Kind: input.Compose, Text: "ni"})
	cur = &y
	a.r.Draw(a.c)
	a.r.TextInput()
	a.send(typed("z"))
	if x.Composing() {
		t.Errorf("old field still composing %q", string(x.text))
	}
}

func TestScrollPassesToOuterView(t *testing.T) {
	a := newApp(100, 100, func(cx *Ctx) *Node {
		return Col(Col(Col().H(100)).Key("in").ScrollY().H(60), Col().H(300)).Key("out").ScrollY()
	})
	for i := 0; i < 10; i++ {
		a.send(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 5, Y: 5}, Precise: true, Delta: geom.Point{Y: -20}})
	}
	if a.r.ScrollOffset("out") == 0 {
		t.Errorf("outer never scrolls; in=%v", a.r.ScrollOffset("in"))
	}
}
