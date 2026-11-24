package anim

import "time"

type Value struct {
	from, to float32
	start    time.Time
	dur      time.Duration
}

func At(v float32) Value { return Value{from: v, to: v} }

func (a *Value) Set(target float32, now time.Time, dur time.Duration) {
	a.from, a.to, a.start, a.dur = a.Get(now), target, now, dur
}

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

func (a *Value) Target() float32 { return a.to }

func (a *Value) Active(now time.Time) bool {
	return a.dur > 0 && now.Before(a.start.Add(a.dur)) && a.from != a.to
}

func EaseOut(t float32) float32 {
	u := 1 - t
	return 1 - u*u*u
}
