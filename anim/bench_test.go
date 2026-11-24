package anim

import (
	"testing"
	"time"
)

var (
	sinkFloat float32
	sinkBool  bool
)

func BenchmarkValueGetMoving(b *testing.B) {
	start := time.Unix(0, 0)
	var v Value
	v.Set(1, start, 200*time.Millisecond)
	now := start.Add(80 * time.Millisecond)
	for b.Loop() {
		sinkFloat = v.Get(now)
	}
}

func BenchmarkValueGetResting(b *testing.B) {
	v := At(1)
	now := time.Unix(0, 0)
	for b.Loop() {
		sinkFloat = v.Get(now)
	}
}

func BenchmarkValueActive(b *testing.B) {
	start := time.Unix(0, 0)
	var v Value
	v.Set(1, start, 200*time.Millisecond)
	now := start.Add(80 * time.Millisecond)
	for b.Loop() {
		sinkBool = v.Active(now)
	}
}

func BenchmarkValueSet(b *testing.B) {
	start := time.Unix(0, 0)
	var v Value
	i := 0
	for b.Loop() {
		v.Set(float32(i&1), start.Add(time.Duration(i)*time.Millisecond), 200*time.Millisecond)
		i++
	}
	sinkFloat = v.Target()
}

func BenchmarkEaseOut(b *testing.B) {
	t := float32(0.37)
	for b.Loop() {
		sinkFloat = EaseOut(t)
	}
}
