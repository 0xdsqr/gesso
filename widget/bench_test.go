package widget

import (
	"strconv"
	"testing"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/theme"
	"github.com/0xdsqr/vellum/ui"
)

type form struct {
	on    [20]bool
	pick  int
	value float32
	field ui.TextField
}

func (f *form) view(cx *ui.Ctx) *ui.Node {
	col := ui.Col().Gap(8).Pad(geom.All(24))
	for i := range 20 {
		k := strconv.Itoa(i)
		col.Add(ui.Row(
			Button{Label: "Save", Kind: Primary}.Node(cx, "b"+k, func() {}),
			Button{Label: "Cancel"}.Node(cx, "c"+k, func() {}),
			Checkbox{Label: "Notify", Checked: f.on[i]}.Node(cx, "x"+k, func(v bool) { f.on[i] = v }),
			Switch{Label: "Sync", On: !f.on[i]}.Node(cx, "s"+k, func(v bool) { f.on[i] = !v }),
			Segmented{Options: []string{"Day", "Week", "Month"}, Selected: f.pick}.Node(cx, "g"+k, func(v int) { f.pick = v }),
			Slider{Value: f.value, Max: 100}.Node(cx, "l"+k, func(v float32) { f.value = v }),
		).Gap(8).Align(ui.Center))
	}
	col.Add(TextInput{Field: &f.field, Placeholder: "Name"}.Node(cx, "name"))
	return col
}

func newRoot() (*ui.Root, *gfx.Canvas) {
	f := &form{value: 40}
	r := ui.NewRoot(f.view)
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Draw(c)
	return r, c
}

func BenchmarkFormFrame(b *testing.B) {
	r, c := newRoot()
	for b.Loop() {
		r.Draw(c)
	}
}

func BenchmarkFormHover(b *testing.B) {
	r, c := newRoot()
	moves := []input.Event{
		{Kind: input.MouseMove, Pos: geom.Point{X: 60, Y: 40}},
		{Kind: input.MouseMove, Pos: geom.Point{X: 60, Y: 80}},
	}
	i := 0
	for b.Loop() {
		r.Handle(moves[i&1])
		r.Draw(c)
		i++
	}
}

func BenchmarkSliderDrag(b *testing.B) {
	r, c := newRoot()
	var frame geom.Rect
	if n := r.Tree().Find("l0"); n != nil {
		frame = n.Frame()
	}
	y := frame.Y + frame.H/2
	r.Handle(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: frame.X + 10, Y: y}})
	i := 0
	for b.Loop() {
		r.Handle(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: frame.X + float32(i%int(frame.W)), Y: y}})
		r.Draw(c)
		i++
	}
}

func BenchmarkTyping(b *testing.B) {
	r, c := newRoot()
	r.Focus("name")
	ev := input.Event{Kind: input.KeyDown, Key: 'a', Text: "a"}
	del := input.Event{Kind: input.KeyDown, Key: input.KeyBackspace}
	for b.Loop() {
		r.Handle(ev)
		r.Draw(c)
		r.Handle(del)
	}
}

func BenchmarkMenuOpenFrame(b *testing.B) {
	r, c := newRoot()
	r.Focus("g0")
	f := &form{value: 40}
	open := true
	r2 := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		n := f.view(cx)
		if open {
			cx.Overlay(ui.Overlay{Anchor: "b0", Place: ui.Below, Gap: 4, OnDismiss: func() {}}, func() *ui.Node {
				return Menu{Width: 220, Items: []MenuItem{
					{Label: "Rename", Shortcut: "⌘R"}, {Label: "Duplicate", Shortcut: "⌘D"}, {Separator: true}, {Label: "Delete", Danger: true},
				}}.Node(cx, "menu", func() {})
			})
		}
		return n
	})
	r2.SetTheme(r.Theme())
	r2.Draw(c)
	for b.Loop() {
		r2.Draw(c)
	}
}

func BenchmarkDialogFrame(b *testing.B) {
	f := &form{value: 40}
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		n := f.view(cx)
		Dialog{Title: "Delete this project?", Message: "Its files and history are removed for everyone.", Actions: []*ui.Node{
			Button{Label: "Cancel"}.Node(cx, "d0", func() {}),
			Button{Label: "Delete", Kind: Danger}.Node(cx, "d1", func() {}),
		}}.Show(cx, "dlg", func() {})
		return n
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Draw(c)
	for b.Loop() {
		r.Draw(c)
	}
}

func BenchmarkProgressFrame(b *testing.B) {
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		col := ui.Col().Gap(12).Pad(geom.All(24))
		col.Add(Tabs{Options: []string{"Overview", "Activity", "Settings"}, Selected: 1}.Node(cx, "tabs", func(int) {}))
		for range 10 {
			col.Add(Progress{Value: 0.4}.Node(cx), Progress{Indeterminate: true}.Node(cx))
		}
		return col
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(1600, 1200, 2)
	r.Draw(c)
	for b.Loop() {
		r.Draw(c)
	}
}
