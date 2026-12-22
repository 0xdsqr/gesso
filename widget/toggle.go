package widget

import (
	"time"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/ui"
)

const toggleFor = 140 * time.Millisecond

// Checkbox is a box that is ticked or not, with a label.
type Checkbox struct {
	// Label is shown after the box; clicking it toggles the box too.
	Label string
	// Checked is whether the box is ticked.
	Checked bool
	// Disabled greys the checkbox out and ignores clicks.
	Disabled bool
}

// Node returns the checkbox, calling onChange with the new state when it is
// clicked or activated from the keyboard. The box fills in as it is ticked.
func (b Checkbox) Node(cx *ui.Ctx, key string, onChange func(bool)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	on := cx.Animate(key+":check", boolf(b.Checked), toggleFor)
	edge, fill, mark, label := c.TextSubtle, c.Accent, c.TextOnAccent, c.Text
	if cx.Hovered(key) && !b.Disabled {
		edge = c.TextMuted
		fill = c.AccentHover
	}
	if b.Disabled {
		edge, fill, mark, label = fade(edge, disabledAlpha), fade(fill, disabledAlpha), fade(mark, disabledAlpha), fade(label, disabledAlpha)
	}
	box := ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		if on < 1 {
			cv.StrokeRoundRect(r, t.Radius.S, 1.25, edge)
		}
		if on > 0 {
			cv.FillRoundRect(r, t.Radius.S, fade(fill, on))
			var p gfx.Path
			p.MoveTo(r.X+r.W*0.27, r.Y+r.H*0.52)
			p.LineTo(r.X+r.W*0.43, r.Y+r.H*0.68)
			p.LineTo(r.X+r.W*0.74, r.Y+r.H*0.34)
			cv.StrokePath(&p, 1.8, fade(mark, on))
		}
	}).W(16).H(16).Version(ui.MixFloat(colors(0, edge, fill, mark), on))
	n := ui.Row(box).Key(key).H(t.Size.ControlSmall).Gap(t.Space.S).Align(ui.Center).Radius(t.Radius.S)
	if b.Label != "" {
		n.Add(ui.Label(b.Label, t.Type.Body, label))
	}
	n.Access(access.Info{Role: access.Checkbox, State: when(b.Checked, access.Checked) | when(b.Disabled, access.Disabled)})
	if b.Disabled {
		return inert(n)
	}
	checked := b.Checked
	return n.OnClick(func() { onChange(!checked) }).Focusable()
}

// Switch is an on/off toggle with a label, for settings that apply at once.
type Switch struct {
	// Label is shown after the switch; clicking it toggles the switch too.
	Label string
	// On is whether the switch is on.
	On bool
	// Disabled greys the switch out and ignores clicks.
	Disabled bool
}

// Node returns the switch, calling onChange with the new state when it is
// clicked or activated from the keyboard. The knob slides between states.
func (s Switch) Node(cx *ui.Ctx, key string, onChange func(bool)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	pos := cx.Animate(key+":switch", boolf(s.On), toggleFor)
	off := gfx.Lerp(c.Border, c.TextSubtle, 0.45)
	on := c.Accent
	if cx.Hovered(key) && !s.Disabled {
		off, on = gfx.Lerp(off, c.TextMuted, 0.25), c.AccentHover
	}
	knob, label := gfx.Hex(0xffffff), c.Text
	if s.Disabled {
		off, on, knob, label = fade(off, disabledAlpha), fade(on, disabledAlpha), fade(knob, 0.8), fade(label, disabledAlpha)
	}
	track := ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		cv.FillRoundRect(r, r.H/2, gfx.Lerp(off, on, pos))
		d := r.H - 4
		k := geom.Rect{X: r.X + 2 + (r.W-4-d)*pos, Y: r.Y + 2, W: d, H: d}
		cv.FillRoundRect(k.Inset(geom.All(-0.5)), d/2+0.5, c.Shadow)
		cv.FillRoundRect(k, d/2, knob)
	}).W(30).H(18).Version(ui.MixFloat(colors(0, off, on, knob, c.Shadow), pos))
	n := ui.Row(track).Key(key).H(t.Size.ControlSmall).Gap(t.Space.S).Align(ui.Center).Radius(9)
	if s.Label != "" {
		n.Add(ui.Label(s.Label, t.Type.Body, label))
	}
	n.Access(access.Info{Role: access.Switch, State: when(s.On, access.Checked) | when(s.Disabled, access.Disabled)})
	if s.Disabled {
		return inert(n)
	}
	value := s.On
	return n.OnClick(func() { onChange(!value) }).Focusable()
}

func boolf(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
