package perf

import (
	"os"
	"time"
)

// Usage is the CPU time and peak memory a process has used.
type Usage struct {
	// User is CPU time spent running the process's own code.
	User time.Duration
	// System is CPU time the kernel spent on the process's behalf.
	System time.Duration
	// MaxRSS is the peak resident set size in bytes, or 0 when unknown.
	MaxRSS int64
}

// CPU returns the total CPU time, user plus system.
func (u Usage) CPU() time.Duration { return u.User + u.System }

// Sub returns the CPU time used between an earlier reading and u. MaxRSS is
// a peak, so it is kept from u rather than subtracted.
func (u Usage) Sub(earlier Usage) Usage {
	return Usage{User: u.User - earlier.User, System: u.System - earlier.System, MaxRSS: u.MaxRSS}
}

// ReadUsage returns this process's usage so far, across all its threads. ok
// is false when the system cannot say.
func ReadUsage() (u Usage, ok bool) { return readUsage() }

// ProcessUsage returns the usage of an exited child process from its state,
// as returned by [os/exec.Cmd.Wait]. MaxRSS is 0 where the system does not
// report it.
func ProcessUsage(ps *os.ProcessState) Usage {
	u := Usage{User: ps.UserTime(), System: ps.SystemTime()}
	u.MaxRSS = maxRSS(ps.SysUsage())
	return u
}
