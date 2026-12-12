// Package perf records named moments during launch, measured from when the
// process started, so launch time can be broken down and checked in CI.
package perf

import (
	"sync"
	"time"
)

// Mark is a named moment.
type Mark struct {
	// Name says what happened, such as "platform:window".
	Name string
	// Since is the time from process start to the mark.
	Since time.Duration
}

var (
	mu      sync.Mutex
	start   time.Time
	startOK bool
	marks   []Mark
)

// Start returns when the process started. ok is false when the system could
// not say, and t is then the time of the first call into this package.
func Start() (t time.Time, ok bool) {
	mu.Lock()
	defer mu.Unlock()
	return startLocked()
}

func startLocked() (time.Time, bool) {
	if start.IsZero() {
		if t, err := processStart(); err == nil {
			start, startOK = t, true
		} else {
			start = time.Now()
		}
	}
	return start, startOK
}

// Record notes that name happened now and returns the mark. It is safe for
// concurrent use.
func Record(name string) Mark {
	mu.Lock()
	defer mu.Unlock()
	s, _ := startLocked()
	m := Mark{Name: name, Since: time.Since(s)}
	marks = append(marks, m)
	return m
}

// Marks returns a copy of the marks recorded so far, in order.
func Marks() []Mark {
	mu.Lock()
	defer mu.Unlock()
	return append([]Mark(nil), marks...)
}
