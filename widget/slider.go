package widget

import (
	"math"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// Slider picks a number in a range by dragging a knob along a rail.
type Slider struct {
	// Value is the current value.
	Value float32
	// Min is the value at the left end.
	Min float32
	// Max is the value at the right end. A Max not above Min is treated as
	// Min+1.
	Max float32
	// Step, if positive, snaps values to multiples of Step from Min and sets the
	// arrow-key increment. Zero gives continuous values and arrow keys that move
	// by a hundredth of the range.
	Step float32
	// Disabled greys the slider out and ignores input.
	Disabled bool
}

const knob = 16

// Node returns a 200-point-wide slider, calling onChange with each new value
// from dragging or the arrow, Home and End keys.
func (s Slider) Node(cx *ui.Ctx, key string, onChange func(float32)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	if s.Max <= s.Min {
		s.Max = s.Min + 1
	}
	frac := clamp((s.Value-s.Min)/(s.Max-s.Min), 0, 1)
	rail, fill, ring := gfx.Lerp(c.Border, c.TextSubtle, 0.3), c.Accent, c.Border
	if (cx.Hovered(key) || cx.Pressed(key)) && !s.Disabled {
		fill, ring = c.AccentHover, c.TextSubtle
	}
	if s.Disabled {
		rail, fill, ring = fade(rail, disabledAlpha), fade(fill, disabledAlpha), fade(ring, disabledAlpha)
	}
	n := ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		x0, w := r.X+knob/2, r.W-knob
		cy := r.Y + r.H/2
		cv.FillRoundRect(geom.Rect{X: x0, Y: cy - 2, W: w, H: 4}, 2, rail)
		cv.FillRoundRect(geom.Rect{X: x0, Y: cy - 2, W: w * frac, H: 4}, 2, fill)
		k := geom.Rect{X: x0 + w*frac - knob/2, Y: cy - knob/2, W: knob, H: knob}
		cv.FillRoundRect(k.Inset(geom.All(-1)), knob/2+1, c.Shadow)
		cv.FillRoundRect(k, knob/2, gfx.Hex(0xffffff))
		cv.StrokeRoundRect(k, knob/2, 1, ring)
	}).Key(key).W(200).H(t.Size.ControlSmall).Radius(knob / 2).Version(ui.MixFloat(colors(0, rail, fill, ring, c.Shadow), frac))
	if s.Disabled {
		return n
	}
	set := func(v float32) {
		if s.Step > 0 {
			v = s.Min + float32(math.Round(float64((v-s.Min)/s.Step)))*s.Step
		}
		v = clamp(v, s.Min, s.Max)
		if v != s.Value {
			onChange(v)
		}
	}
	step := s.Step
	if step <= 0 {
		step = (s.Max - s.Min) / 100
	}
	return n.OnDrag(func(p geom.Point, f geom.Rect) {
		set(s.Min + clamp((p.X-f.X-knob/2)/max(f.W-knob, 1), 0, 1)*(s.Max-s.Min))
	}).Focusable().OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		switch ev.Key {
		case input.KeyArrowLeft, input.KeyArrowDown:
			set(s.Value - step)
		case input.KeyArrowRight, input.KeyArrowUp:
			set(s.Value + step)
		case input.KeyHome:
			set(s.Min)
		case input.KeyEnd:
			set(s.Max)
		default:
			return false
		}
		return true
	})
}
