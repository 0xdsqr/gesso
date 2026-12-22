package widget

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

func TestTallMenuScrolls(t *testing.T) {
	opts := make([]string, 40)
	for i := range opts {
		opts[i] = "opt" + strconv.Itoa(i)
	}
	got := -1
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		cx.SetOpen("s", true)
		return ui.Col(Select{Options: opts}.Node(cx, "s", func(i int) { got = i }))
	})
	c := gfx.NewCanvas(300, 300, 1)
	r.Draw(c)
	last := r.Find("s:menu:39").Frame()
	t.Logf("menu %v last %v", r.Find("s:menu").Frame(), last)
	for i := 0; i < 20; i++ {
		r.Handle(input.Event{Kind: input.Scroll, Pos: geom.Point{X: 50, Y: 150}, Delta: geom.Point{Y: -200}, Precise: true})
		r.Draw(c)
	}
	if f := r.Find("s:menu:39").Frame(); f.MaxY() > 300 {
		t.Errorf("last option unreachable at %v", f)
	}
	_ = got
}

func TestTallDialogKeepsActions(t *testing.T) {
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		Dialog{Title: "t", Body: ui.Col().H(400), Actions: []*ui.Node{Button{Label: "OK"}.Node(cx, "ok", func() {})}}.Show(cx, "d", func() {})
		return ui.Col()
	})
	r.Draw(gfx.NewCanvas(500, 300, 1))
	if f := r.Find("ok").Frame(); f.MaxY() > 300 {
		t.Errorf("OK at %v dialog %v", f, r.Find("d").Frame())
	}
}

func TestComposingReportsChange(t *testing.T) {
	var f ui.TextField
	f.SetText("hello")
	last := "hello"
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextInput{Field: &f, OnChange: func(s string) { last = s }}.Node(cx, "f"))
	})
	c := gfx.NewCanvas(300, 100, 1)
	r.Draw(c)
	r.Focus("f")
	f.SelectAll()
	r.Draw(c)
	r.Handle(input.Event{Kind: input.Compose, Text: "k"})
	r.Handle(input.Event{Kind: input.Compose, Text: ""})
	if f.Text() != last {
		t.Errorf("field %q, app was told %q", f.Text(), last)
	}
}

func TestUndefinedValues(t *testing.T) {
	nan := float32(math.NaN())
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
			return ui.Col(Progress{Value: nan}.Node(cx), Slider{Value: nan, Max: 1}.Node(cx, "s", func(float32) {}))
		})
		r.Draw(gfx.NewCanvas(300, 100, 1))
	}()
	select {
	case e := <-done:
		if e != nil {
			t.Error("panic", e)
		}
	case <-time.After(5 * time.Second):
		t.Error("hang")
	}
}

func TestScrollFollowsCaret(t *testing.T) {
	var f ui.TextField
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(ui.Col(TextArea{Field: &f}.Node(cx, "a")).Key("sc").ScrollY().H(80))
	})
	c := gfx.NewCanvas(300, 200, 1)
	r.Draw(c)
	r.Focus("a")
	r.Draw(c)
	for i := 0; i < 20; i++ {
		r.Handle(input.Event{Kind: input.KeyDown, Key: input.KeyEnter})
		r.Draw(c)
	}
	_, caret := r.TextInput()
	t.Logf("offset %v caret %v area %v", r.ScrollOffset("sc"), caret, r.Find("a").Frame())
	if r.ScrollOffset("sc") == 0 {
		t.Error("caret left the scroll view")
	}
}

func TestSwappedDraftRepaints(t *testing.T) {
	var x, y ui.TextField
	x.SetText("draft for alice")
	y.SetText("DRAFT FOR BOBBY")
	cur := &x
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node { return ui.Col(TextInput{Field: cur}.Node(cx, "draft")) })
	c := gfx.NewCanvas(300, 60, 1)
	r.Draw(c)
	cur = &y
	r.Draw(c)
	if c.Damage.Empty() {
		t.Error("second draft never painted")
	}
}

func TestDisabledButtonTakesClicks(t *testing.T) {
	n := 0
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(ui.Row(Button{Label: "Delete", Disabled: true}.Node(cx, "del", nil)).Key("row").OnClick(func() { n++ }))
	})
	r.Draw(gfx.NewCanvas(300, 60, 1))
	f := r.Find("del").Frame()
	p := geom.Point{X: f.X + 5, Y: f.Y + 5}
	r.Handle(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1})
	r.Handle(input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	if n > 0 {
		t.Error("click on disabled button ran the row's action")
	}
}

func TestTallMenuFollowsArrowKeys(t *testing.T) {
	items := make([]MenuItem, 40)
	got := -1
	for i := range items {
		items[i] = MenuItem{Label: strconv.Itoa(i), Run: func() { got = i }}
	}
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		cx.Overlay(ui.Overlay{Place: ui.Centered}, func() *ui.Node { return Menu{Items: items}.Node(cx, "m", func() {}) })
		return ui.Col()
	})
	c := gfx.NewCanvas(300, 300, 1)
	r.Handle(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: 150, Y: 150}})
	r.Draw(c)
	r.Handle(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: 150, Y: 150}})
	r.Draw(c)
	r.Handle(input.Event{Kind: input.KeyDown, Key: input.KeyArrowUp})
	for range 40 { // round to the top and on to the last item
		r.Draw(c)
		r.Handle(input.Event{Kind: input.KeyDown, Key: input.KeyArrowDown})
	}
	r.Draw(c)
	at := r.ScrollOffset("m:items")
	r.Handle(input.Event{Kind: input.KeyDown, Key: input.KeyEnter})
	row := r.Find("m:" + strconv.Itoa(got))
	if row == nil || row.Frame().Y < 0 || row.Frame().MaxY() > 300 {
		t.Fatalf("ran item %d, not in view at offset %v", got, at)
	}
}
