package widget

import (
	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/ui"
)

type TextInput struct {
	Field       *ui.TextField
	Placeholder string
	Secret      bool
	Disabled    bool
	OnChange    func(string)
	OnSubmit    func(string)
}

func (in TextInput) Node(cx *ui.Ctx, key string) *ui.Node {
	t := cx.Theme()
	c := t.Color
	focused := cx.Focused(key) && !in.Disabled
	bg, border := c.Sunken, c.Border
	switch {
	case focused:
		bg, border = c.Surface, c.Accent
	case cx.Hovered(key) && !in.Disabled:
		border = c.TextSubtle
	}
	style := ui.TextFieldStyle{Face: t.Type.Body, Text: c.Text, Placeholder: c.TextSubtle, Caret: c.Accent, Selection: c.AccentSoft}
	if in.Secret {
		style.Mask = '•'
		in.Field.NoCopy = true
	}
	if in.Disabled {
		style.Text, style.Placeholder = fade(style.Text, disabledAlpha), fade(style.Placeholder, disabledAlpha)
		bg, border = fade(bg, disabledAlpha), fade(border, disabledAlpha)
	}
	n := in.Field.Node(style, in.Placeholder, focused).
		Key(key).H(t.Size.Control).Clip().Pad(geom.Sym(0, 9)).Radius(t.Radius.M).Bg(bg).Border(1, border)
	if in.Disabled {
		return n.Cursor(input.CursorDefault)
	}
	f, change, submit := in.Field, in.OnChange, in.OnSubmit
	return n.OnClick(func() {}).Cursor(input.CursorText).Focusable().OnKey(func(ev input.Event) bool {
		if ev.Key == input.KeyEnter && submit != nil {
			submit(f.Text())
			return true
		}
		if ev.Mods&input.Command != 0 && ev.Key != 'a' && ev.Key != 'c' && ev.Key != 'v' && ev.Text != "" {
			return false
		}
		handled, changed := f.Key(ev, cx.Clipboard())
		if changed && change != nil {
			change(f.Text())
		}
		return handled
	})
}
