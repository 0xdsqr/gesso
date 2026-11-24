package widget

import (
	"strconv"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/ui"
)

type Segmented struct {
	Options  []string
	Selected int
	Disabled bool
}

func (s Segmented) Node(cx *ui.Ctx, key string, onChange func(int)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	n := ui.Row().Key(key).H(t.Size.Control).Pad(geom.All(2)).Gap(2).Align(ui.Stretch).Radius(t.Radius.M+1).Bg(c.Sunken).Border(1, c.Divider)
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
		}
		n.Add(seg)
	}
	if s.Disabled || len(s.Options) == 0 {
		return n
	}
	sel, count := s.Selected, len(s.Options)
	return n.Focusable().OnKey(func(ev input.Event) bool {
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
