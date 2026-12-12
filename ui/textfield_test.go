package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

func typeInto(f *TextField, s string) {
	for _, r := range s {
		f.Key(typed(string(r)), Clipboard{})
	}
}

func press(f *TextField, k input.Key, m input.Modifiers) (bool, bool) {
	return f.Key(key(k, m), Clipboard{})
}

func TestTypingAndDeleting(t *testing.T) {
	var f TextField
	typeInto(&f, "hello world")
	if f.Text() != "hello world" {
		t.Fatalf("Text = %q", f.Text())
	}
	press(&f, input.KeyBackspace, 0)
	if f.Text() != "hello worl" {
		t.Errorf("Backspace: %q", f.Text())
	}
	press(&f, input.KeyBackspace, input.Option)
	if f.Text() != "hello " {
		t.Errorf("Option-Backspace: %q", f.Text())
	}
	press(&f, input.KeyBackspace, input.Command)
	if f.Text() != "" {
		t.Errorf("Command-Backspace: %q", f.Text())
	}
	typeInto(&f, "abc")
	press(&f, input.KeyHome, 0)
	press(&f, input.KeyDelete, 0)
	if f.Text() != "bc" {
		t.Errorf("Delete at start: %q", f.Text())
	}
}

func TestMovingAndSelecting(t *testing.T) {
	var f TextField
	typeInto(&f, "one two three")
	press(&f, input.KeyArrowLeft, input.Option)
	if lo, hi := f.Selection(); lo != 8 || hi != 8 {
		t.Errorf("Option-Left to %d", lo)
	}
	press(&f, input.KeyArrowLeft, input.Option|input.Shift)
	if f.SelectedText() != "two " {
		t.Errorf("Option-Shift-Left selected %q", f.SelectedText())
	}
	press(&f, input.KeyArrowRight, 0)
	if lo, hi := f.Selection(); lo != 8 || hi != 8 {
		t.Errorf("Right collapsed to %d..%d, want 8", lo, hi)
	}
	press(&f, input.KeyArrowLeft, input.Command)
	if lo, _ := f.Selection(); lo != 0 {
		t.Errorf("Command-Left to %d", lo)
	}
	press(&f, 'e', input.Control)
	if lo, _ := f.Selection(); lo != 13 {
		t.Errorf("Control-E to %d", lo)
	}
	f.Select(-5, 100)
	if lo, hi := f.Selection(); lo != 0 || hi != 13 {
		t.Errorf("Select not clamped: %d..%d", lo, hi)
	}
	typeInto(&f, "x")
	if f.Text() != "x" {
		t.Errorf("typing over a selection: %q", f.Text())
	}
	press(&f, 'a', input.Command)
	if f.SelectedText() != "x" {
		t.Error("Command-A did not select all")
	}
}

func TestUndoRedo(t *testing.T) {
	advance := clock(t)
	var f TextField
	typeInto(&f, "hello")
	advance(time.Hour)
	typeInto(&f, " world")
	if f.Text() != "hello world" || !f.CanUndo() || f.CanRedo() {
		t.Fatalf("Text %q CanUndo %v CanRedo %v", f.Text(), f.CanUndo(), f.CanRedo())
	}
	press(&f, 'z', input.Command)
	if f.Text() != "hello" {
		t.Errorf("undo gave %q, want the second burst of typing undone", f.Text())
	}
	press(&f, 'z', input.Command|input.Shift)
	if f.Text() != "hello world" {
		t.Errorf("redo gave %q", f.Text())
	}
	f.Undo()
	f.Undo()
	if f.Text() != "" || f.Undo() {
		t.Errorf("undo to start: %q", f.Text())
	}
	f.SetText("fresh")
	if f.CanUndo() || f.CanRedo() {
		t.Error("SetText kept history")
	}
	if lo, hi := f.Selection(); lo != 5 || hi != 5 {
		t.Errorf("SetText caret at %d..%d", lo, hi)
	}
}

func TestClipboard(t *testing.T) {
	var clip string
	cb := Clipboard{Get: func() string { return clip }, Set: func(s string) { clip = s }}
	var f TextField
	f.SetText("copy me")
	f.SelectAll()
	f.Key(key('c', input.Command), cb)
	if clip != "copy me" {
		t.Errorf("copied %q", clip)
	}
	f.Key(key('x', input.Command), cb)
	if f.Text() != "" {
		t.Errorf("cut left %q", f.Text())
	}
	clip = "line one\nline two\t!"
	f.Key(key('v', input.Command), cb)
	if f.Text() != "line one line two !" {
		t.Errorf("single-line paste = %q", f.Text())
	}
	f.NoCopy = true
	f.SelectAll()
	clip = ""
	f.Key(key('c', input.Command), cb)
	if clip != "" {
		t.Error("NoCopy field was copied")
	}
	f.Key(key('v', input.Command), Clipboard{})
}

func TestMultiline(t *testing.T) {
	f := TextField{Multiline: true}
	typeInto(&f, "ab")
	if handled, _ := press(&f, input.KeyEnter, 0); !handled {
		t.Error("Return not handled in a multi-line field")
	}
	typeInto(&f, "cd")
	if f.Text() != "ab\ncd" {
		t.Fatalf("Text = %q", f.Text())
	}
	f.Insert("e\r\nf")
	if f.Text() != "ab\ncde\nf" {
		t.Errorf("Insert = %q", f.Text())
	}
	var single TextField
	if handled, _ := press(&single, input.KeyEnter, 0); handled {
		t.Error("single-line field took Return")
	}
}

func TestCompose(t *testing.T) {
	var f TextField
	typeInto(&f, "a")
	f.Key(input.Event{Kind: input.Compose, Text: "に"}, Clipboard{})
	if !f.Composing() || f.Text() != "a" {
		t.Errorf("composing: %v, Text %q", f.Composing(), f.Text())
	}
	f.Key(input.Event{Kind: input.Compose, Text: "にほ"}, Clipboard{})
	f.Key(input.Event{Kind: input.Compose}, Clipboard{})
	typeInto(&f, "日本")
	if f.Composing() || f.Text() != "a日本" {
		t.Errorf("after commit: composing %v, Text %q", f.Composing(), f.Text())
	}
}

func TestPointerSelection(t *testing.T) {
	var f TextField
	f.SetText("alpha beta gamma")
	st := TextFieldStyle{Face: body(), Text: fg, Caret: fg, Selection: accent}
	n := Col(f.Node(st, "", true).H(30).W(400))
	n.Layout(geom.Size{W: 400, H: 30})
	n.Paint(gfx.NewCanvas(400, 30, 1))
	beta := geom.Point{X: f.rect.X + body().Measure("alpha be"), Y: 15}
	dbl := input.Event{Kind: input.MouseDown, Pos: beta, Clicks: 2}
	f.Pointer(dbl)
	f.Pointer(input.Event{Kind: input.MouseUp, Pos: beta})
	if f.SelectedText() != "beta" {
		t.Errorf("double click selected %q", f.SelectedText())
	}
	f.Pointer(input.Event{Kind: input.MouseDown, Pos: beta, Clicks: 3})
	if f.SelectedText() != "alpha beta gamma" {
		t.Errorf("triple click selected %q", f.SelectedText())
	}
	f.Pointer(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: f.rect.X + 1, Y: 15}, Clicks: 1})
	f.Pointer(input.Event{Kind: input.MouseMove, Pos: beta})
	if got := f.SelectedText(); got != "alpha be" && got != "alpha b" {
		t.Errorf("drag selected %q", got)
	}
}

func TestAreaGrows(t *testing.T) {
	f := TextField{Multiline: true}
	st := TextFieldStyle{Face: body(), Text: fg}
	area := f.AreaNode(st, "", false, 200, 20, 2)
	Col(area).Layout(geom.Size{W: 200, H: 500})
	if area.Frame().H != 40 {
		t.Errorf("empty area height = %v, want 2 lines", area.Frame().H)
	}
	f.SetText("1\n2\n3\n4")
	area = f.AreaNode(st, "", false, 200, 20, 2)
	Col(area).Layout(geom.Size{W: 200, H: 500})
	if area.Frame().H != 80 {
		t.Errorf("four-line area height = %v", area.Frame().H)
	}
}

func TestMaskedDraw(t *testing.T) {
	var f TextField
	f.SetText("secret")
	st := TextFieldStyle{Face: body(), Text: gfx.Hex(0x000000), Mask: '•'}
	n := Col(f.Node(st, "", false).H(30))
	n.Layout(geom.Size{W: 300, H: 30})
	c := gfx.NewCanvas(300, 30, 1)
	c.Clear(gfx.Hex(0xffffff))
	n.Paint(c)
	if f.shown != "••••••" {
		t.Errorf("masked text shown as %q", f.shown)
	}
}

func TestUndoGroupsDeletesAndIsCapped(t *testing.T) {
	advance := clock(t)
	var f TextField
	typeInto(&f, "abcdef")
	advance(time.Hour)
	for range 3 {
		press(&f, input.KeyBackspace, 0)
	}
	if f.Text() != "abc" {
		t.Fatalf("Text = %q", f.Text())
	}
	f.Undo()
	if f.Text() != "abcdef" {
		t.Errorf("undoing a run of deletes gave %q", f.Text())
	}

	var g TextField
	for range maxUndo + 50 {
		typeInto(&g, "x")
		advance(time.Hour)
	}
	steps := 0
	for g.Undo() {
		steps++
	}
	if steps != maxUndo {
		t.Errorf("undo history kept %d steps, want %d", steps, maxUndo)
	}
}

func TestEditingWholeCharacters(t *testing.T) {
	var f TextField
	f.SetText("ok 👍🏽🇯🇵 nai\u0308ve")
	press(&f, input.KeyArrowLeft, input.Option)
	if lo, _ := f.Selection(); lo != len([]rune("ok 👍🏽🇯🇵 ")) {
		t.Errorf("Option-Left stopped inside the word at %d", lo)
	}
	press(&f, input.KeyArrowLeft, 0)
	press(&f, input.KeyBackspace, 0)
	if f.Text() != "ok 👍🏽 nai\u0308ve" {
		t.Errorf("Backspace over a flag left %q", f.Text())
	}
	press(&f, input.KeyBackspace, 0)
	if f.Text() != "ok  nai\u0308ve" {
		t.Errorf("Backspace over a toned emoji left %q", f.Text())
	}
	press(&f, input.KeyArrowLeft, 0)
	press(&f, input.KeyArrowLeft, 0)
	if lo, _ := f.Selection(); lo != 1 {
		t.Errorf("Left moved to %d", lo)
	}
	f.Select(len([]rune("ok  na")), len([]rune("ok  na")))
	press(&f, input.KeyDelete, 0)
	if f.Text() != "ok  nave" {
		t.Errorf("Delete left %q", f.Text())
	}
}

func TestEventsBeforeRedraw(t *testing.T) {
	st := TextFieldStyle{Face: body(), Text: fg}
	var f TextField
	f.SetText("abc")
	n := Col(f.Node(st, "", true).H(30).W(300))
	n.Layout(geom.Size{W: 300, H: 30})
	n.Paint(gfx.NewCanvas(300, 30, 1))
	typeInto(&f, "d")
	f.Pointer(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: 290, Y: 15}, Clicks: 1})
	if lo, _ := f.Selection(); lo != 4 {
		t.Errorf("click after the end landed at %d", lo)
	}

	area := TextField{Multiline: true}
	area.SetText("one\ntwo\nthree")
	a := Col(area.AreaNode(st, "", true, 300, 20, 1))
	a.Layout(geom.Size{W: 300, H: 100})
	a.Paint(gfx.NewCanvas(300, 100, 1))
	press(&area, 'a', input.Command)
	press(&area, input.KeyBackspace, 0)
	press(&area, input.KeyArrowRight, input.Command)
	typeInto(&area, "x")
	if area.Text() != "x" {
		t.Errorf("area after clearing = %q", area.Text())
	}
}

func TestFocusChangeEndsComposition(t *testing.T) {
	var a1, b1 TextField
	app := newApp(300, 100, func(cx *Ctx) *Node {
		st := TextFieldStyle{Face: body(), Text: fg}
		return Col(
			Row(a1.Node(st, "", cx.Focused("a")).Grow(1).textInput(&a1)).Key("a").H(30).Focusable(),
			Row(b1.Node(st, "", cx.Focused("b")).Grow(1).textInput(&b1)).Key("b").H(30).Focusable(),
		)
	})
	app.r.Focus("a")
	app.r.Draw(app.c)
	a1.Key(input.Event{Kind: input.Compose, Text: "に"}, Clipboard{})
	app.r.Focus("b")
	if a1.Composing() || a1.Text() != "" {
		t.Errorf("old field still composing: %v %q", a1.Composing(), a1.Text())
	}
}

func TestWordMovesKeepEmojiWhole(t *testing.T) {
	var f TextField
	f.SetText("ab ❤️")
	press(&f, input.KeyArrowLeft, input.Option)
	if lo, _ := f.Selection(); lo != 3 {
		t.Errorf("Option-Left stopped at %d", lo)
	}
	f.SetText("ab ❤️")
	press(&f, input.KeyBackspace, input.Option)
	if f.Text() != "ab " {
		t.Errorf("Option-Backspace left %q", f.Text())
	}
	f.SetText("ab ❤️")
	if lo, hi := f.wordAt(3); lo != 3 || hi != 5 {
		t.Errorf("wordAt on an emoji = %d..%d", lo, hi)
	}
	f.SetText("👍🏽")
	if lo, hi := f.wordAt(0); lo != 0 || hi != 2 {
		t.Errorf("wordAt on a toned emoji = %d..%d", lo, hi)
	}
}

func TestKeyWhileComposingInArea(t *testing.T) {
	st := TextFieldStyle{Face: body(), Text: fg}
	f := TextField{Multiline: true}
	f.SetText("ab")
	a := Col(f.AreaNode(st, "", true, 300, 20, 1))
	a.Layout(geom.Size{W: 300, H: 100})
	a.Paint(gfx.NewCanvas(300, 100, 1))
	f.Key(input.Event{Kind: input.Compose, Text: "xyzw"}, Clipboard{})
	a.Paint(gfx.NewCanvas(300, 100, 1))
	press(&f, input.KeyArrowRight, input.Command)
	f.Insert("q")
	if f.Text() != "abq" {
		t.Errorf("Text = %q", f.Text())
	}
}

func TestAreaWrapKeepsEmojiWhole(t *testing.T) {
	txt := []rune("👍🏽👍🏽👍🏽👍🏽")
	carets := make([]float32, len(txt)+1)
	x := float32(0)
	for i := range txt {
		carets[i] = x
		if i%2 == 1 {
			x += 20
		}
	}
	carets[len(txt)] = x
	for _, sp := range wrapArea(txt, carets, 30, nil) {
		if !text.Boundary(txt, sp.start) || !text.Boundary(txt, sp.end) {
			t.Errorf("line %v splits an emoji", sp)
		}
	}
	for _, sp := range wrapArea(txt, carets, 5, nil) {
		if sp.start == sp.end {
			t.Errorf("empty line %v at a width narrower than one emoji", sp)
		}
	}
}

func TestLineEndAtSoftWrapKeepsClusterWhole(t *testing.T) {
	st := TextFieldStyle{Face: body(), Text: fg}
	f := TextField{Multiline: true}
	// Each é is an e and a combining accent: two runes, one character.
	f.SetText(strings.Repeat("e\u0301", 40))
	a := Col(f.AreaNode(st, "", true, 60, 20, 1))
	a.Layout(geom.Size{W: 60, H: 400})
	a.Paint(gfx.NewCanvas(60, 400, 1))
	if len(f.lines) < 2 {
		t.Fatalf("expected wrapping, got %v", f.lines)
	}
	type stroke struct {
		name string
		key  input.Key
		mods input.Modifiers
	}
	for _, k := range []stroke{{"Command-Right", input.KeyArrowRight, input.Command}, {"Command-End", input.KeyEnd, input.Command}, {"Control-E", 'e', input.Control}} {
		f.Select(0, 0)
		press(&f, k.key, k.mods)
		if lo, _ := f.Selection(); !text.Boundary(f.text, lo) {
			t.Errorf("%s put the caret at %d, inside a character (line %v)", k.name, lo, f.lines[0])
		}
	}
	for _, k := range []stroke{{"Command-Delete", input.KeyDelete, input.Command}, {"Control-K", 'k', input.Control}} {
		f.SetText(strings.Repeat("e\u0301", 40))
		f.Select(0, 0)
		press(&f, k.key, k.mods)
		if s := f.Text(); strings.HasPrefix(s, "\u0301") {
			t.Errorf("%s left an orphan accent at the start: %+q", k.name, s[:4])
		}
	}
}

func TestEditsWhileComposingEndComposition(t *testing.T) {
	for name, edit := range map[string]func(f *TextField){
		"Undo":      func(f *TextField) { f.Undo() },
		"Redo":      func(f *TextField) { f.Undo(); f.Redo() },
		"Insert":    func(f *TextField) { f.Insert("!") },
		"Select":    func(f *TextField) { f.Select(1, 6) },
		"SelectAll": func(f *TextField) { f.SelectAll() },
	} {
		var f TextField
		typeInto(&f, "hello")
		f.Key(input.Event{Kind: input.Compose, Text: "xyz"}, Clipboard{})
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s while composing panicked: %v", name, p)
				}
			}()
			edit(&f)
			if f.Composing() {
				t.Errorf("%s left the composition open", name)
			}
			_ = f.Text()
			lo, hi := f.Selection()
			if hi > len([]rune(f.Text())) || lo > hi {
				t.Errorf("%s left the selection %d..%d outside %q", name, lo, hi, f.Text())
			}
		}()
	}
}

func TestEmptyComposeKeepsSelection(t *testing.T) {
	var f TextField
	f.SetText("hello")
	f.SelectAll()
	f.Key(input.Event{Kind: input.Compose, Text: ""}, Clipboard{})
	if f.Text() != "hello" || f.Composing() {
		t.Errorf("empty Compose turned %q into %q (composing %v)", "hello", f.Text(), f.Composing())
	}
	if lo, hi := f.Selection(); lo != 0 || hi != 5 {
		t.Errorf("empty Compose changed the selection to %d..%d", lo, hi)
	}
}
