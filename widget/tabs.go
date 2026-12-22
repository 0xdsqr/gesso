package widget

import (
	"math"
	"strconv"
	"time"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// Tabs is a row of tab labels with an underline under the selected one.
type Tabs struct {
	// Options are the tab labels.
	Options []string
	// Selected is the index of the selected tab.
	Selected int
}

// Node returns the tab row, calling onChange with the index of the tab
// clicked, or moved to with the arrow keys while the row has focus.
func (s Tabs) Node(cx *ui.Ctx, key string, onChange func(int)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	row := ui.Row().Key(key).Gap(t.Space.XS)
	for i, label := range s.Options {
		k := key + ":" + strconv.Itoa(i)
		on := i == s.Selected
		fg, face := c.TextMuted, t.Type.Body
		if on {
			fg, face = c.Text, t.Type.Strong
		} else if cx.Hovered(k) {
			fg = c.Text
		}
		line := gfx.Color{}
		if on {
			line = c.Accent
		}
		tab := ui.Stack(
			ui.Row(ui.Label(label, face, fg)).Align(ui.Center).Pad(geom.Sym(0, t.Space.M)),
			ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
				cv.FillRoundRect(geom.Rect{X: r.X + 4, Y: r.MaxY() - 2, W: r.W - 8, H: 2}, 1, line)
			}).Version(ui.MixColor(0, line)),
		).Key(k).H(t.Size.Control + 6)
		tab.Access(access.Info{Role: access.Tab, State: when(on, access.Checked|access.Active)})
		if !on {
			tab.OnClick(func() { onChange(i) })
		}
		row.Add(tab)
	}
	sel, count := s.Selected, len(s.Options)
	return ui.Col(row, ui.Col().H(1).Bg(c.Divider)).Access(access.Info{Role: access.TabList}).Focusable().Key(key + ":bar").OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		switch {
		case ev.Key == input.KeyArrowLeft && sel > 0:
			onChange(sel - 1)
		case ev.Key == input.KeyArrowRight && sel < count-1:
			onChange(sel + 1)
		default:
			return false
		}
		return true
	})
}

// Progress is a thin bar showing how far a task has got.
type Progress struct {
	// Value is the fraction done, from 0 to 1.
	Value float32
	// Indeterminate shows a sweeping bar for tasks of unknown length, and keeps
	// the window animating while shown.
	Indeterminate bool
}

const sweep = 1400 * time.Millisecond

// Node returns the bar, 6 points tall. Give it a width or let it grow.
func (p Progress) Node(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	c := t.Color
	track := gfx.Lerp(c.Border, c.Sunken, 0.3)
	value, phase := clamp(p.Value, 0, 1), float32(0)
	if p.Indeterminate {
		cx.KeepAnimating()
		phase = float32(cx.Now().UnixNano()%int64(sweep)) / float32(sweep)
	}
	indeterminate, fill := p.Indeterminate, c.Accent
	return ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		cv.FillRoundRect(r, r.H/2, track)
		if !indeterminate {
			cv.FillRoundRect(geom.Rect{X: r.X, Y: r.Y, W: r.W * value, H: r.H}, r.H/2, fill)
			return
		}
		w := r.W * 0.3
		x := r.X - w + (r.W+w)*float32(0.5-0.5*math.Cos(float64(phase)*math.Pi))
		cv.PushClip(r)
		cv.FillRoundRect(geom.Rect{X: x, Y: r.Y, W: w, H: r.H}, r.H/2, fill)
		cv.PopClip()
	}).H(6).Version(ui.MixFloat(ui.MixFloat(colors(boolBits(indeterminate), track, fill), value), phase)).
		Access(access.Info{Role: access.Progress, State: when(indeterminate, access.Indeterminate), Now: float64(value), Max: 1})
}
