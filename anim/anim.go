// Package anim provides eased values that move toward a target over time.
//
// A [Value] is driven by the frame clock rather than a timer: it reports
// whether it is still moving with [Value.Active], so a window can ask for
// another frame only while something animates and draw nothing when idle.
package anim

import "time"

// Value is a float32 that eases from its current position to a target.
// The zero value rests at 0. Values are not safe for concurrent use.
type Value struct {
	from, to float32
	start    time.Time
	dur      time.Duration
}

// At returns a Value resting at v.
func At(v float32) Value { return Value{from: v, to: v} }

// Set starts easing toward target from wherever the value is at now, taking
// dur to arrive. A dur of zero or less jumps straight to target.
func (a *Value) Set(target float32, now time.Time, dur time.Duration) {
	a.from, a.to, a.start, a.dur = a.Get(now), target, now, dur
}

// Get returns the value at now, eased with [EaseOut].
func (a *Value) Get(now time.Time) float32 {
	if a.dur <= 0 || !now.Before(a.start.Add(a.dur)) {
		return a.to
	}
	t := float32(now.Sub(a.start)) / float32(a.dur)
	if t < 0 {
		t = 0
	}
	return a.from + (a.to-a.from)*EaseOut(t)
}

// Target returns the value the animation is heading to, or resting at.
func (a *Value) Target() float32 { return a.to }

// Active reports whether the value is still moving at now. A window should
// keep requesting frames while any value it draws is active.
func (a *Value) Active(now time.Time) bool {
	return a.dur > 0 && now.Before(a.start.Add(a.dur)) && a.from != a.to
}

// EaseOut maps t in [0, 1] onto a cubic curve that starts fast and settles
// gently, returning 0 at t=0 and 1 at t=1.
func EaseOut(t float32) float32 {
	u := 1 - t
	return 1 - u*u*u
}
