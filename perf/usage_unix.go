//go:build unix

package perf

import (
	"runtime"
	"syscall"
	"time"
)

func readUsage() (Usage, bool) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return Usage{}, false
	}
	return Usage{
		User:   time.Duration(ru.Utime.Nano()),
		System: time.Duration(ru.Stime.Nano()),
		MaxRSS: rssBytes(int64(ru.Maxrss)),
	}, true
}

func maxRSS(sys any) int64 {
	if ru, ok := sys.(*syscall.Rusage); ok && ru != nil {
		return rssBytes(int64(ru.Maxrss))
	}
	return 0
}

// rssBytes converts ru_maxrss, which macOS reports in bytes and other Unix
// systems in kilobytes.
func rssBytes(v int64) int64 {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return v
	}
	return v * 1024
}
