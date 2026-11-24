package perf

import (
	"sync"
	"time"
)

type Mark struct {
	Name  string
	Since time.Duration
}

var (
	mu    sync.Mutex
	start time.Time
	marks []Mark
)

func Start() (t time.Time, ok bool) {
	mu.Lock()
	defer mu.Unlock()
	return startLocked()
}

func startLocked() (time.Time, bool) {
	if !start.IsZero() {
		return start, true
	}
	if t, err := processStart(); err == nil {
		start = t
		return start, true
	}
	start = time.Now()
	return start, false
}

func Record(name string) Mark {
	mu.Lock()
	defer mu.Unlock()
	s, _ := startLocked()
	m := Mark{Name: name, Since: time.Since(s)}
	marks = append(marks, m)
	return m
}

func Marks() []Mark {
	mu.Lock()
	defer mu.Unlock()
	return append([]Mark(nil), marks...)
}
