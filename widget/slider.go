package widget

import (
	"math"

	"github.com/0xdsqr/gesso/access"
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
	// Step, if positive, snaps values to multiples of Step from Min, or to Max,
	// and the arrow keys move to the next of these. Zero gives continuous values
	// and arrow keys that move by a hundredth of the range.
	Step float32
	// Disabled greys the slider out and ignores input.
	Disabled bool
}

const knob = 16

// Node returns a 200-point-wide slider, calling onChange with each new value
// from dragging or the arrow, Home and End keys. It shows no text, so name it
// for VoiceOver with [ui.Node.AccessLabel].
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
	n.Access(access.Info{
		Role: access.Slider, State: when(s.Disabled, access.Disabled),
		Now: float64(s.Value), Min: float64(s.Min), Max: float64(s.Max),
	})
	if s.Disabled {
		return inert(n)
	}
	// With a Step the slider stops at multiples of Step from Min, and at Max
	// even when Step does not divide the range.
	set := func(v float32) {
		if s.Step > 0 {
			top := s.Min + float32(math.Floor(float64((s.Max-s.Min)/s.Step)))*s.Step
			g := min(s.Min+float32(math.Round(float64((v-s.Min)/s.Step)))*s.Step, top)
			if s.Max-v < abs(v-g) {
				g = s.Max
			}
			v = g
		}
		v = clamp(v, s.Min, s.Max)
		if v != s.Value {
			onChange(v)
		}
	}
	return n.OnDrag(func(p geom.Point, f geom.Rect) {
		set(s.Min + clamp((p.X-f.X-knob/2)/max(f.W-knob, 1), 0, 1)*(s.Max-s.Min))
	}).Focusable().OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		switch ev.Key {
		case input.KeyArrowLeft, input.KeyArrowDown:
			set(s.next(-1))
		case input.KeyArrowRight, input.KeyArrowUp:
			set(s.next(1))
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

// next returns the value an arrow key moves to in direction dir: the next
// stop with a Step, or a hundredth of the range without.
func (s Slider) next(dir float32) float32 {
	if s.Step <= 0 {
		return s.Value + dir*(s.Max-s.Min)/100
	}
	at := (s.Value - s.Min) / s.Step
	if r := float32(math.Round(float64(at))); abs(at-r) < 1e-3 {
		at = r
	}
	if dir > 0 {
		at = float32(math.Floor(float64(at))) + 1
	} else {
		at = float32(math.Ceil(float64(at))) - 1
	}
	return s.Min + at*s.Step
}
