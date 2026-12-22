package widget

import (
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

type host struct{}

func (host) Invalidate()            {}
func (host) RequestFrame()          {}
func (host) SetCursor(input.Cursor) {}
func (host) StartDrag() bool        { return false }
func (host) TitleBarDoubleClick()   {}

type app struct {
	r *ui.Root
	c *gfx.Canvas
}

func newApp(view func(cx *ui.Ctx) *ui.Node) *app {
	a := &app{r: ui.NewRoot(view), c: gfx.NewCanvas(600, 400, 1)}
	a.r.SetTheme(theme.Light(theme.Fallback()))
	a.r.Draw(a.c)
	return a
}

func (a *app) send(evs ...input.Event) {
	for _, ev := range evs {
		a.r.Dispatch(ev, host{})
		a.r.Draw(a.c)
	}
}

func (a *app) centre(key string) geom.Point {
	n := a.r.Find(key)
	if n == nil {
		panic("no node " + key)
	}
	f := n.Frame()
	return geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2}
}

func (a *app) click(key string) {
	p := a.centre(key)
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
}

func (a *app) key(k input.Key, m input.Modifiers, text string) {
	a.send(input.Event{Kind: input.KeyDown, Key: k, Mods: m, Text: text})
}

func TestButton(t *testing.T) {
	clicks := 0
	disabled := false
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Button{Label: "Go", Kind: Primary, Icon: CheckIcon, Disabled: disabled}.Node(cx, "go", func() { clicks++ }))
	})
	a.click("go")
	a.r.Focus("go")
	a.key(input.KeyEnter, 0, "")
	if clicks != 2 {
		t.Errorf("clicks = %d, want 2", clicks)
	}
	disabled = true
	a.r.Draw(a.c)
	a.click("go")
	if clicks != 2 {
		t.Error("disabled button clicked")
	}
}

func TestToggles(t *testing.T) {
	checked, on := false, false
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			Checkbox{Label: "Notify", Checked: checked}.Node(cx, "cb", func(v bool) { checked = v }),
			Switch{Label: "Sync", On: on}.Node(cx, "sw", func(v bool) { on = v }),
		)
	})
	a.click("cb")
	a.click("sw")
	if !checked || !on {
		t.Errorf("after clicking: checked %v, on %v", checked, on)
	}
	a.click("cb")
	if checked {
		t.Error("second click did not uncheck")
	}
}

func TestSegmentedAndTabs(t *testing.T) {
	seg, tab := 0, 0
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			Segmented{Options: []string{"A", "B", "C"}, Selected: seg}.Node(cx, "seg", func(i int) { seg = i }),
			Tabs{Options: []string{"One", "Two"}, Selected: tab}.Node(cx, "tabs", func(i int) { tab = i }),
		)
	})
	a.click("seg:2")
	a.click("tabs:1")
	if seg != 2 || tab != 1 {
		t.Fatalf("seg %d, tab %d", seg, tab)
	}
	a.r.Focus("seg")
	a.key(input.KeyArrowLeft, 0, "")
	a.key(input.KeyArrowRight, 0, "")
	a.key(input.KeyArrowRight, 0, "")
	if seg != 2 {
		t.Errorf("arrow keys left segment at %d", seg)
	}
	a.r.Focus("tabs:bar")
	a.key(input.KeyArrowLeft, 0, "")
	if tab != 0 {
		t.Errorf("tab = %d after Left", tab)
	}
}

func TestSlider(t *testing.T) {
	v := float32(50)
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Slider{Value: v, Min: 0, Max: 100, Step: 10}.Node(cx, "s", func(x float32) { v = x }))
	})
	a.r.Focus("s")
	a.key(input.KeyArrowRight, 0, "")
	if v != 60 {
		t.Errorf("Right: %v", v)
	}
	a.key(input.KeyEnd, 0, "")
	if v != 100 {
		t.Errorf("End: %v", v)
	}
	a.key(input.KeyArrowRight, 0, "")
	if v != 100 {
		t.Errorf("past Max: %v", v)
	}
	f := a.r.Find("s").Frame()
	p := geom.Point{X: f.X + 1, Y: f.Y + f.H/2}
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	if v != 0 {
		t.Errorf("dragging to the left end gave %v", v)
	}
}

func TestSelectAndMenu(t *testing.T) {
	sel := -1
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Select{Options: []string{"Red", "Green", "Blue"}, Selected: sel, Placeholder: "Colour"}.Node(cx, "sel", func(i int) { sel = i }))
	})
	a.click("sel")
	if a.r.Find("sel:menu") == nil {
		t.Fatal("menu did not open")
	}
	a.key(input.KeyArrowDown, 0, "")
	a.key(input.KeyArrowDown, 0, "")
	a.key(input.KeyEnter, 0, "")
	if sel != 1 {
		t.Errorf("chose %d with the keyboard, want 1", sel)
	}
	if a.r.Find("sel:menu") != nil {
		t.Error("menu stayed open after choosing")
	}
	if a.r.FocusedKey() != "sel" {
		t.Errorf("focus went to %q, want back to the select", a.r.FocusedKey())
	}
	a.key(input.KeyArrowDown, 0, "")
	if a.r.Find("sel:menu") == nil {
		t.Fatal("Down did not open the menu")
	}
	a.key(input.KeyEscape, 0, "")
	if a.r.Find("sel:menu") != nil {
		t.Error("Escape did not close the menu")
	}
}

func TestMenuSkipsDisabledAndSeparators(t *testing.T) {
	ran := ""
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		cx.Overlay(ui.Overlay{At: geom.Rect{X: 10, Y: 10}}, func() *ui.Node {
			return Menu{Items: []MenuItem{
				{Label: "Off", Disabled: true, Run: func() { ran = "off" }},
				{Separator: true},
				{Label: "Cut", Shortcut: "⌘X", Run: func() { ran = "cut" }},
			}}.Node(cx, "m", func() {})
		})
		return ui.Col()
	})
	a.key(input.KeyArrowDown, 0, "")
	a.key(input.KeyEnter, 0, "")
	if ran != "cut" {
		t.Errorf("ran %q", ran)
	}
}

func TestDialog(t *testing.T) {
	open, dismissed := true, 0
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		if open {
			Dialog{
				Title:   "Delete?",
				Message: "This cannot be undone.",
				Actions: []*ui.Node{Button{Label: "Delete", Kind: Danger}.Node(cx, "del", func() { open = false })},
			}.Show(cx, "dlg", func() { dismissed++ })
		}
		return ui.Col(Button{Label: "Behind"}.Node(cx, "behind", func() { t.Error("clicked through a modal") }))
	})
	if f := a.r.Find("dlg").Frame(); f.W != 420 {
		t.Errorf("dialog width %v", f.W)
	}
	a.click("behind")
	if dismissed != 1 {
		t.Errorf("outside click dismissed %d times", dismissed)
	}
	a.click("del")
	if open {
		t.Error("action did not run")
	}
}

func TestTextInput(t *testing.T) {
	var field ui.TextField
	var changed, submitted string
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextInput{Field: &field, Placeholder: "Name", OnChange: func(s string) { changed = s }, OnSubmit: func(s string) { submitted = s }}.Node(cx, "in"))
	})
	a.click("in")
	if a.r.FocusedKey() != "in" {
		t.Fatalf("click focused %q", a.r.FocusedKey())
	}
	a.key('h', 0, "h")
	a.key('i', 0, "i")
	a.key(input.KeyEnter, 0, "")
	if changed != "hi" || submitted != "hi" {
		t.Errorf("changed %q, submitted %q", changed, submitted)
	}
}

func TestSecretInput(t *testing.T) {
	var field ui.TextField
	field.SetText("hunter2")
	secret := true
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextInput{Field: &field, Secret: secret}.Node(cx, "pw"))
	})
	clip := ""
	cb := ui.Clipboard{Set: func(s string) { clip = s }}
	field.SelectAll()
	field.Key(input.Event{Kind: input.KeyDown, Key: 'c', Mods: input.Command}, cb)
	if clip != "" {
		t.Error("secret input was copied")
	}
	secret = false
	a.r.Draw(a.c)
	field.Key(input.Event{Kind: input.KeyDown, Key: 'c', Mods: input.Command}, cb)
	if clip != "hunter2" {
		t.Errorf("revealed input copied %q", clip)
	}
}

func TestTextArea(t *testing.T) {
	var field ui.TextField
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(TextArea{Field: &field, Width: 300, Lines: 3}.Node(cx, "ta"))
	})
	if !field.Multiline {
		t.Error("TextArea did not make the field multi-line")
	}
	if f := a.r.Find("ta").Frame(); f.W != 300 || f.H < 3*14 {
		t.Errorf("area frame %v", f)
	}
}

func TestProgress(t *testing.T) {
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Progress{Value: 0.5}.Node(cx).Key("p"), Progress{Indeterminate: true}.Node(cx))
	})
	if !a.r.Animating() {
		t.Error("indeterminate progress did not keep animating")
	}
	if h := a.r.Find("p").Frame().H; h != 6 {
		t.Errorf("progress height %v", h)
	}
}

func TestIcons(t *testing.T) {
	c := gfx.NewCanvas(16, 16, 1)
	for _, icon := range []func(*gfx.Canvas, geom.Rect, gfx.Color){CheckIcon, ChevronDownIcon} {
		c.Clear(gfx.Color{})
		icon(c, geom.Rect{W: 16, H: 16}, gfx.Hex(0x000000))
		painted := 0
		for i := 3; i < len(c.Pix); i += 4 {
			if c.Pix[i] > 0 {
				painted++
			}
		}
		if painted < 8 {
			t.Errorf("icon painted %d pixels", painted)
		}
	}
}

func TestDisabledToggles(t *testing.T) {
	changes := 0
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			Checkbox{Label: "A", Disabled: true}.Node(cx, "cb", func(bool) { changes++ }),
			Switch{Label: "B", Disabled: true}.Node(cx, "sw", func(bool) { changes++ }),
			Segmented{Options: []string{"x", "y"}, Disabled: true}.Node(cx, "seg", func(int) { changes++ }),
			Slider{Disabled: true}.Node(cx, "sl", func(float32) { changes++ }),
		)
	})
	for _, k := range []string{"cb", "sw", "seg:1", "sl"} {
		a.click(k)
	}
	if changes != 0 {
		t.Errorf("disabled controls changed %d times", changes)
	}
}

func TestSliderDrag(t *testing.T) {
	v := float32(0)
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Slider{Value: v, Max: 100}.Node(cx, "s", func(x float32) { v = x }))
	})
	f := a.r.Find("s").Frame()
	y := f.Y + f.H/2
	a.send(
		input.Event{Kind: input.MouseDown, Pos: geom.Point{X: f.X + 1, Y: y}, Clicks: 1},
		input.Event{Kind: input.MouseMove, Pos: geom.Point{X: f.X + f.W/2, Y: y}},
	)
	if v < 45 || v > 55 {
		t.Errorf("dragging to the middle gave %v", v)
	}
	a.send(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: f.MaxX() + 50, Y: y}}, input.Event{Kind: input.MouseUp, Pos: geom.Point{X: f.MaxX() + 50, Y: y}})
	if v != 100 {
		t.Errorf("dragging past the end gave %v", v)
	}
}

func TestDialogEscape(t *testing.T) {
	dismissed := 0
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		Dialog{Title: "Hi"}.Show(cx, "dlg", func() { dismissed++ })
		return ui.Col()
	})
	a.key(input.KeyEscape, 0, "")
	if dismissed != 1 {
		t.Errorf("Escape dismissed %d times", dismissed)
	}
}

func TestMenuForgetsHoverWhenPointerLeaves(t *testing.T) {
	ran := ""
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		cx.Overlay(ui.Overlay{At: geom.Rect{X: 10, Y: 10}}, func() *ui.Node {
			return Menu{Items: []MenuItem{
				{Label: "A", Run: func() { ran = "a" }},
				{Label: "B", Run: func() { ran = "b" }},
				{Label: "C", Run: func() { ran = "c" }},
			}, Width: 120}.Node(cx, "m", func() {})
		})
		return ui.Col()
	})
	first := a.centre("m:0")
	a.send(input.Event{Kind: input.MouseMove, Pos: first})
	a.key(input.KeyArrowDown, 0, "")
	a.key(input.KeyArrowDown, 0, "")
	a.send(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: 500, Y: 350}})
	a.send(input.Event{Kind: input.MouseMove, Pos: first})
	a.key(input.KeyEnter, 0, "")
	if ran != "a" {
		t.Errorf("pointer back on A but Return ran %q", ran)
	}
}

func TestDialogTakesKeysFromFocusedInput(t *testing.T) {
	var f ui.TextField
	open, submitted := false, ""
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		if open {
			Dialog{Title: "Discard?", Actions: []*ui.Node{Button{Label: "OK"}.Node(cx, "ok", func() {})}}.Show(cx, "dlg", func() { open = false })
		}
		return ui.Col(TextInput{Field: &f, OnSubmit: func(s string) { submitted = s }}.Node(cx, "in"))
	})
	a.click("in")
	open = true
	a.r.Draw(a.c)
	a.key('x', 0, "x")
	a.key(input.KeyEnter, 0, "")
	if f.Text() != "" || submitted != "" {
		t.Errorf("typing went behind the dialog: field %q, submitted %q", f.Text(), submitted)
	}
	a.key(input.KeyEscape, 0, "")
	a.key('y', 0, "y")
	if open || f.Text() != "y" {
		t.Errorf("after Escape: open %v, field %q", open, f.Text())
	}
}

func TestSliderStepNotDividingRange(t *testing.T) {
	v := float32(6)
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Slider{Value: v, Min: 0, Max: 10, Step: 3}.Node(cx, "s", func(x float32) { v = x }))
	})
	a.r.Focus("s")
	for _, s := range []struct {
		name string
		key  input.Key
		want float32
	}{
		{"Right", input.KeyArrowRight, 9},
		{"Right", input.KeyArrowRight, 10},
		{"Right at Max", input.KeyArrowRight, 10},
		{"Left from Max", input.KeyArrowLeft, 9},
		{"Home", input.KeyHome, 0},
		{"Left at Min", input.KeyArrowLeft, 0},
		{"End", input.KeyEnd, 10},
	} {
		a.key(s.key, 0, "")
		if v != s.want {
			t.Errorf("after %s the value is %v, want %v", s.name, v, s.want)
			v = s.want
			a.r.Draw(a.c)
		}
	}
	f := a.r.Find("s").Frame()
	v = 0
	a.r.Draw(a.c)
	p := geom.Point{X: f.MaxX() - 1, Y: f.Y + f.H/2}
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	if v != 10 {
		t.Errorf("pressing the right end gave %v, want Max", v)
	}
	p.X = f.X + knob/2 + (f.W-knob)*0.85
	a.send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	if v != 9 {
		t.Errorf("pressing at 8.5 gave %v, want the nearest stop 9", v)
	}
}

func TestToggleAnimationsDoNotShareKeys(t *testing.T) {
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		cx.Animate("c", 0.5, time.Second)
		cx.Animate("s", 0.5, time.Second)
		return ui.Col(
			Checkbox{Label: "C"}.Node(cx, "c", func(bool) {}),
			Switch{Label: "S"}.Node(cx, "s", func(bool) {}),
		)
	})
	a.r.Draw(a.c)
	if a.r.Animating() {
		t.Error("a checkbox or switch fights an animation with its key")
	}
}

func TestMenuStartsAtFirst(t *testing.T) {
	for _, first := range []bool{false, true} {
		ran, open := "", false
		a := newApp(func(cx *ui.Ctx) *ui.Node {
			if open {
				cx.Overlay(ui.Overlay{At: geom.Rect{X: 20, Y: 20}}, func() *ui.Node {
					return Menu{StartFirst: first, Width: 200, Items: []MenuItem{
						{Label: "Off", Disabled: true},
						{Separator: true},
						{Label: "A", Run: func() { ran += "a" }},
						{Label: "B", Run: func() { ran += "b" }},
					}}.Node(cx, "menu", func() { open = false })
				})
			}
			return ui.Col()
		})
		open = true
		a.r.Draw(a.c)
		b := a.centre("menu:3")
		open = false
		a.r.Draw(a.c)
		// The pointer rests where B will be, which only counts once it moves.
		a.send(input.Event{Kind: input.MouseMove, Pos: b})
		open = true
		a.r.Draw(a.c)
		a.r.Draw(a.c)
		a.key(input.KeyEnter, 0, "")
		if want := map[bool]string{false: "b", true: "a"}[first]; ran != want {
			t.Errorf("StartFirst %v: Return ran %q, want %q", first, ran, want)
		}
		open = true
		a.r.Draw(a.c)
		a.send(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: b.X + 1, Y: b.Y}})
		a.key(input.KeyEnter, 0, "")
		if ran[1:] != "b" {
			t.Errorf("StartFirst %v: after moving the pointer Return ran %q", first, ran[1:])
		}
	}
}
