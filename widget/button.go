package widget

import (
	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// Kind is a button's emphasis.
type Kind uint8

const (
	// Secondary is a bordered button for ordinary actions.
	Secondary Kind = iota
	// Primary is an accent-coloured button for the main action.
	Primary
	// Ghost is a borderless button that shows a background only when hovered.
	Ghost
	// Danger is a red button for destructive actions.
	Danger
)

// Button is a push button with a label and optional icons.
type Button struct {
	// Label is the button's text.
	Label string
	// Kind is the button's emphasis.
	Kind Kind
	// Icon, if set, draws a 14-point icon before the label in col. Use a
	// top-level function such as [CheckIcon], not a closure: the function's
	// identity tells partial repaint when the icon changes.
	Icon func(c *gfx.Canvas, r geom.Rect, col gfx.Color)
	// Trailing, if set, draws a 14-point icon after the label, like Icon.
	Trailing func(c *gfx.Canvas, r geom.Rect, col gfx.Color)
	// Small makes the button compact.
	Small bool
	// Disabled greys the button out and ignores clicks.
	Disabled bool
}

// inert makes a control take clicks without doing anything, so that they do
// not reach something clickable it is in, and keeps the arrow over it.
func inert(n *ui.Node) *ui.Node {
	return n.OnClick(func() {}).Cursor(input.CursorDefault)
}

// when returns s if on is true, and otherwise no state.
func when(on bool, s access.State) access.State {
	if on {
		return s
	}
	return 0
}

// Node returns the button, calling onClick when it is clicked or activated
// from the keyboard.
func (b Button) Node(cx *ui.Ctx, key string, onClick func()) *ui.Node {
	t := cx.Theme()
	c := t.Color
	fg, bg, border := c.Text, c.Raised, c.Border
	switch b.Kind {
	case Primary:
		fg, bg, border = c.TextOnAccent, c.Accent, gfx.Color{}
	case Danger:
		fg, bg, border = c.TextOnAccent, c.Danger, gfx.Color{}
	case Ghost:
		bg, border = gfx.Color{}, gfx.Color{}
	}
	if !b.Disabled {
		switch {
		case cx.Pressed(key):
			bg = over(bg, c.Pressed)
		case cx.Hovered(key):
			bg = over(bg, c.Hover)
		}
	} else {
		fg, bg, border = fade(fg, disabledAlpha), fade(bg, disabledAlpha), fade(border, disabledAlpha)
	}
	h, pad, face := t.Size.Control, t.Space.M, t.Type.Strong
	if b.Small {
		h, pad, face = t.Size.ControlSmall, t.Space.S, t.Type.SmallStrong
	}
	n := ui.Row().Key(key).H(h).Pad(geom.Sym(0, pad)).Gap(6).Align(ui.Center).Radius(t.Radius.M).Bg(bg)
	if b.Icon != nil {
		icon := b.Icon
		n.Add(ui.Draw(func(cv *gfx.Canvas, r geom.Rect) { icon(cv, r, fg) }).W(14).H(14).Version(ui.MixColor(funcID(icon), fg)))
	}
	if b.Label != "" {
		n.Add(ui.Label(b.Label, face, fg))
	}
	if b.Trailing != nil {
		trailing := b.Trailing
		n.Add(ui.Draw(func(cv *gfx.Canvas, r geom.Rect) { trailing(cv, r, fg) }).W(14).H(14).Version(ui.MixColor(funcID(trailing), fg)))
	}
	if border.A > 0 {
		n.Border(1, border)
	}
	if b.Disabled {
		n.Access(access.Info{Role: access.Button, State: access.Disabled})
		return inert(n)
	}
	return n.OnClick(onClick).Focusable()
}
