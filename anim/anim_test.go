package anim

import (
	"testing"
	"time"
)

func TestValue(t *testing.T) {
	t0 := time.Unix(1000, 0)
	v := At(2)
	if v.Get(t0) != 2 || v.Target() != 2 || v.Active(t0) {
		t.Fatalf("At(2): Get=%v Target=%v Active=%v", v.Get(t0), v.Target(), v.Active(t0))
	}
	v.Set(10, t0, 100*time.Millisecond)
	if !v.Active(t0) {
		t.Error("not active right after Set")
	}
	if got := v.Get(t0); got != 2 {
		t.Errorf("Get at start = %v, want 2", got)
	}
	mid := v.Get(t0.Add(50 * time.Millisecond))
	if mid <= 2 || mid >= 10 {
		t.Errorf("Get halfway = %v, want strictly between 2 and 10", mid)
	}
	end := t0.Add(100 * time.Millisecond)
	if v.Get(end) != 10 || v.Active(end) {
		t.Errorf("at end: Get=%v Active=%v", v.Get(end), v.Active(end))
	}
}

func TestRetargetStartsFromCurrent(t *testing.T) {
	t0 := time.Unix(1000, 0)
	v := At(0)
	v.Set(100, t0, time.Second)
	t1 := t0.Add(300 * time.Millisecond)
	here := v.Get(t1)
	v.Set(0, t1, time.Second)
	if got := v.Get(t1); got != here {
		t.Errorf("retarget jumped from %v to %v", here, got)
	}
}

func TestZeroDuration(t *testing.T) {
	t0 := time.Unix(1000, 0)
	var v Value
	v.Set(5, t0, 0)
	if v.Get(t0) != 5 || v.Active(t0) {
		t.Errorf("zero duration: Get=%v Active=%v", v.Get(t0), v.Active(t0))
	}
}

func TestEaseOut(t *testing.T) {
	if EaseOut(0) != 0 || EaseOut(1) != 1 {
		t.Fatalf("EaseOut(0), EaseOut(1) = %v, %v", EaseOut(0), EaseOut(1))
	}
	prev := float32(0)
	for i := 1; i <= 100; i++ {
		e := EaseOut(float32(i) / 100)
		if e < prev {
			t.Fatalf("EaseOut not monotonic at %d", i)
		}
		prev = e
	}
	if EaseOut(0.5) <= 0.5 {
		t.Errorf("EaseOut(0.5) = %v, want > 0.5 for an ease-out", EaseOut(0.5))
	}
}
