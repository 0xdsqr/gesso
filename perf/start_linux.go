package perf

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

func processStart() (time.Time, error) {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return time.Time{}, err
	}

	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return time.Time{}, errors.New("perf: malformed /proc/self/stat")
	}
	f := bytes.Fields(b[i+1:])
	if len(f) < 20 {
		return time.Time{}, errors.New("perf: short /proc/self/stat")
	}
	ticks, err := strconv.ParseInt(string(f[19]), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return time.Time{}, err
	}
	const hz = 100
	sinceStart := time.Duration(ts.Nano()) - time.Duration(ticks)*time.Second/hz
	return time.Now().Add(-sinceStart), nil
}
