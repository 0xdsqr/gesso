package widget

import (
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/ui"
)

const toggleFor = 140 * time.Millisecond

type Checkbox struct {
	Label    string
	Checked  bool
	Disabled bool
}

func (b Checkbox) Node(cx *ui.Ctx, key string, onChange func(bool)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	on := cx.Animate(key, boolf(b.Checked), toggleFor)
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
	if b.Disabled {
		return n
	}
	checked := b.Checked
	return n.OnClick(func() { onChange(!checked) }).Focusable()
}

type Switch struct {
	Label    string
	On       bool
	Disabled bool
}

func (s Switch) Node(cx *ui.Ctx, key string, onChange func(bool)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	pos := cx.Animate(key, boolf(s.On), toggleFor)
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
	if s.Disabled {
		return n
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
