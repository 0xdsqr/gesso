package widget

import (
	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// TextInput is a single-line text field.
type TextInput struct {
	// Field holds the text and editing state. Keep it across frames.
	Field *ui.TextField
	// Placeholder is shown while the field is empty.
	Placeholder string
	// Secret hides the text behind dots, and stops it being copied.
	Secret bool
	// Disabled greys the field out and ignores input.
	Disabled bool
	// OnChange, if set, is called with the new text after each edit.
	OnChange func(string)
	// OnSubmit, if set, is called with the text when Return is pressed.
	OnSubmit func(string)
}

// TextArea is a multi-line text field that grows to fit its text.
type TextArea struct {
	// Field holds the text and editing state. Keep it across frames.
	Field *ui.TextField
	// Placeholder is shown while the area is empty.
	Placeholder string
	// Width fixes the area's width; zero takes it from layout.
	Width float32
	// Lines is the fewest lines the area shows, at least 1.
	Lines int
	// Disabled greys the area out and ignores input.
	Disabled bool
	// OnChange, if set, is called with the new text after each edit.
	OnChange func(string)
}

// Node returns the input. It takes focus when clicked or tabbed to.
func (in TextInput) Node(cx *ui.Ctx, key string) *ui.Node {
	t := cx.Theme()
	style, bg, border, focused := fieldLook(cx, key, in.Disabled)
	if in.Secret {
		style.Mask = '•'
	}
	n := ui.Row(in.Field.Node(style, in.Placeholder, focused).Grow(1)).Align(ui.Center).
		Key(key).H(t.Size.Control).Pad(geom.Sym(0, 9)).Radius(t.Radius.M).Bg(bg).Border(1, border)
	return fieldInput(cx, n, in.Field, in.Disabled, in.OnChange, in.OnSubmit)
}

// Node returns the area, setting Field.Multiline. It takes focus when
// clicked or tabbed to.
func (in TextArea) Node(cx *ui.Ctx, key string) *ui.Node {
	t := cx.Theme()
	style, bg, border, focused := fieldLook(cx, key, in.Disabled)
	in.Field.Multiline = true
	pad := geom.Sym(6, 9)
	inner := float32(0)
	if in.Width > 0 {
		inner = in.Width - pad.Horizontal()
	}
	n := ui.Col(in.Field.AreaNode(style, in.Placeholder, focused, inner, t.Type.Leading, max(in.Lines, 1))).
		Key(key).Clip().Pad(pad).Radius(t.Radius.M).Bg(bg).Border(1, border)
	if in.Width > 0 {
		n.W(in.Width)
	}
	return fieldInput(cx, n, in.Field, in.Disabled, in.OnChange, nil)
}

func fieldLook(cx *ui.Ctx, key string, disabled bool) (ui.TextFieldStyle, gfx.Color, gfx.Color, bool) {
	t := cx.Theme()
	c := t.Color
	focused := cx.Focused(key) && !disabled
	bg, border := c.Sunken, c.Border
	switch {
	case focused:
		bg, border = c.Surface, c.Accent
	case cx.Hovered(key) && !disabled:
		border = c.TextSubtle
	}
	style := ui.TextFieldStyle{Face: t.Type.Body, Text: c.Text, Placeholder: c.TextSubtle, Caret: c.Accent, Selection: c.AccentSoft}
	if disabled {
		style.Text, style.Placeholder = fade(style.Text, disabledAlpha), fade(style.Placeholder, disabledAlpha)
		bg, border = fade(bg, disabledAlpha), fade(border, disabledAlpha)
	}
	return style, bg, border, focused
}

func fieldInput(cx *ui.Ctx, n *ui.Node, f *ui.TextField, disabled bool, change, submit func(string)) *ui.Node {
	if disabled {
		return n.Cursor(input.CursorDefault).Access(access.Info{Role: access.TextField, State: access.Disabled})
	}
	return n.Cursor(input.CursorText).Focusable().OnPointer(func(ev input.Event, _ geom.Rect) { f.Pointer(ev) }).OnKey(func(ev input.Event) bool {
		if ev.Key == input.KeyEnter && submit != nil && ev.Mods&input.Shift == 0 {
			submit(f.Text())
			return true
		}
		if ev.Mods&input.Command != 0 && (!editShortcut(ev.Key) || ev.Mods&input.Option != 0) {
			return false
		}
		handled, changed := f.Key(ev, cx.Clipboard())
		if changed && change != nil {
			change(f.Text())
		}
		return handled
	})
}

func editShortcut(k input.Key) bool {
	switch k {
	case 'a', 'c', 'x', 'v', 'z', input.KeyArrowLeft, input.KeyArrowRight, input.KeyArrowUp, input.KeyArrowDown, input.KeyBackspace, input.KeyDelete:
		return true
	}
	return false
}
