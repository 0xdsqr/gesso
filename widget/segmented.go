package widget

import (
	"strconv"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// Segmented is a row of mutually exclusive options joined into one control.
type Segmented struct {
	// Options are the segment labels.
	Options []string
	// Selected is the index of the chosen segment.
	Selected int
	// Disabled greys the control out and ignores clicks.
	Disabled bool
}

// Node returns the control, calling onChange with the index of the segment
// clicked, or moved to with the arrow keys.
func (s Segmented) Node(cx *ui.Ctx, key string, onChange func(int)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	n := ui.Row().Key(key).H(t.Size.Control).Pad(geom.All(2)).Gap(2).Align(ui.Stretch).Radius(t.Radius.M+1).Bg(c.Sunken).Border(1, c.Divider)
	n.Access(access.Info{Role: access.RadioGroup, State: when(s.Disabled, access.Disabled)})
	for i, label := range s.Options {
		k := key + ":" + strconv.Itoa(i)
		fg, bg, face := c.TextMuted, gfx.Color{}, t.Type.Body
		switch {
		case i == s.Selected:
			fg, bg, face = c.Text, c.Raised, t.Type.Strong
		case cx.Hovered(k) && !s.Disabled:
			fg, bg = c.Text, c.Hover
		}
		if s.Disabled {
			fg, bg = fade(fg, disabledAlpha), fade(bg, disabledAlpha)
		}
		seg := ui.Row(ui.Label(label, face, fg)).Key(k).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Radius(t.Radius.M - 1).Bg(bg)
		if i == s.Selected {
			seg.Border(1, c.Border)
		}
		if !s.Disabled && i != s.Selected {
			seg.OnClick(func() { onChange(i) })
		} else {
			inert(seg)
		}
		seg.Access(access.Info{
			Role:  access.Radio,
			State: when(i == s.Selected, access.Checked|access.Active) | when(s.Disabled, access.Disabled),
		})
		n.Add(seg)
	}
	if s.Disabled || len(s.Options) == 0 {
		return n
	}
	sel, count := s.Selected, len(s.Options)
	return n.Focusable().OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		switch ev.Key {
		case input.KeyArrowLeft:
			if sel > 0 {
				onChange(sel - 1)
			}
		case input.KeyArrowRight:
			if sel < count-1 {
				onChange(sel + 1)
			}
		default:
			return false
		}
		return true
	})
}
