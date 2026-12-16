package widget

import (
	"strconv"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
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

// frameStats averages how much of the canvas each frame repainted, from
// the canvas's Damage: the bounding box of the regions the frame painted.
type frameStats struct {
	px     float64
	frames int
}

func (s *frameStats) add(c *gfx.Canvas) {
	d := c.Damage
	s.px += float64(d.W * d.H * c.Scale * c.Scale)
	s.frames++
}

// report adds damage-px/op (device pixels repainted per frame) and damage-%
// (their share of the canvas) to the benchmark's output.
func (s *frameStats) report(b *testing.B, c *gfx.Canvas) {
	px := 0.0
	if s.frames > 0 {
		px = s.px / float64(s.frames)
	}
	b.ReportMetric(px, "damage-px/op")
	b.ReportMetric(px/float64(c.Width*c.Height)*100, "damage-%")
}

func BenchmarkFormFrame(b *testing.B) {
	r, c := newRoot()
	var st frameStats
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
}

// BenchmarkFormResize is one frame of a live window resize: a new canvas
// size forces a full relayout and repaint of the 120-widget form.
func BenchmarkFormResize(b *testing.B) {
	r, c := newRoot()
	i := 0
	var st frameStats
	for b.Loop() {
		c.Resize(2400-(i&1)*8, 1600-(i&1)*6, 2)
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}

func BenchmarkFormHover(b *testing.B) {
	r, c := newRoot()
	moves := []input.Event{
		{Kind: input.MouseMove, Pos: geom.Point{X: 60, Y: 40}},
		{Kind: input.MouseMove, Pos: geom.Point{X: 60, Y: 80}},
	}
	i := 0
	var st frameStats
	for b.Loop() {
		r.Handle(moves[i&1])
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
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
	var st frameStats
	for b.Loop() {
		r.Handle(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: frame.X + float32(i%int(frame.W)), Y: y}})
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}

func BenchmarkTyping(b *testing.B) {
	r, c := newRoot()
	r.Focus("name")
	ev := input.Event{Kind: input.KeyDown, Key: 'a', Text: "a"}
	del := input.Event{Kind: input.KeyDown, Key: input.KeyBackspace}
	r.Draw(c)
	var st frameStats
	for b.Loop() {
		r.Handle(ev)
		r.Draw(c)
		st.add(c)
		r.Handle(del)
	}
	st.report(b, c)
}

func BenchmarkTextAreaFrame(b *testing.B) {
	var f ui.TextField
	f.SetText(strings.Repeat("The quick brown fox jumps over the lazy dog near the riverbank. ", 300))
	f.Select(100, 4000)
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextArea{Field: &f, Width: 600}.Node(cx, "notes")).ScrollY().Key("scroll").Pad(geom.All(24))
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Focus("notes")
	r.Draw(c)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkTextAreaType(b *testing.B) {
	var f ui.TextField
	f.SetText(strings.Repeat("The quick brown fox jumps over the lazy dog near the riverbank. ", 300))
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextArea{Field: &f, Width: 600}.Node(cx, "notes")).ScrollY().Key("scroll").Pad(geom.All(24))
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Focus("notes")
	f.Select(200, 200)
	r.Draw(c)
	ev := input.Event{Kind: input.KeyDown, Key: 'a', Text: "a"}
	del := input.Event{Kind: input.KeyDown, Key: input.KeyBackspace}
	var st frameStats
	for b.Loop() {
		r.Handle(ev)
		r.Draw(c)
		st.add(c)
		r.Handle(del)
	}
	st.report(b, c)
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
		r2.RepaintAll()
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
		r.RepaintAll()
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
	var st frameStats
	for b.Loop() {
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
}

func BenchmarkFormIdle(b *testing.B) {
	r, c := newRoot()
	var st frameStats
	for b.Loop() {
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
}

// diffRoot draws a diff of a file of n lines, every line shown, in a
// Retina window the size of the form benchmarks.
func diffRoot(n int, split bool) (*ui.Root, *gfx.Canvas) {
	f := fixture(n, 50, 1<<30)
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f, Split: split}.Node(cx, "diff").Grow(1))
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Draw(c)
	return r, c
}

func benchDiffFrame(b *testing.B, n int, split bool) {
	r, c := diffRoot(n, split)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkDiffFrame200(b *testing.B) { benchDiffFrame(b, 200, false) }

func BenchmarkDiffFrame50000(b *testing.B) { benchDiffFrame(b, 50_000, false) }

func BenchmarkDiffFrameSplit50000(b *testing.B) { benchDiffFrame(b, 50_000, true) }

func BenchmarkDiffScroll50000(b *testing.B) {
	r, c := diffRoot(50_000, false)
	ev := input.Event{Kind: input.Scroll, Pos: geom.Point{X: 400, Y: 400}, Precise: true}
	i := 0
	for b.Loop() {
		ev.Delta.Y = -37
		if i%200 >= 100 {
			ev.Delta.Y = 37
		}
		r.Handle(ev)
		r.Draw(c)
		i++
	}
}

func BenchmarkDiffIdle50000(b *testing.B) {
	r, c := diffRoot(50_000, false)
	for b.Loop() {
		r.Draw(c)
	}
}

// BenchmarkDiffIdleHighlight50000 draws unchanged frames with a highlighter
// that allocates, which must not run again.
func BenchmarkDiffIdleHighlight50000(b *testing.B) {
	f := fixture(50_000, 50, 1<<30)
	hl := func(s string) []Span {
		var out []Span
		for i := 0; i+4 <= len(s); i += 6 {
			out = append(out, Span{Start: i, End: i + 4})
		}
		return out
	}
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f, Highlight: hl}.Node(cx, "diff").Grow(1))
	})
	c := gfx.NewCanvas(2400, 1600, 2)
	r.Draw(c)
	for b.Loop() {
		r.Draw(c)
	}
}
