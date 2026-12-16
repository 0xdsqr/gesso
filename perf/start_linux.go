package perf

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"
	"unsafe"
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
	const clockBoottime = 7 // from linux/time.h
	var ts syscall.Timespec
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockBoottime, uintptr(unsafe.Pointer(&ts)), 0); errno != 0 {
		return time.Time{}, errno
	}
	const hz = 100
	sinceStart := time.Duration(ts.Nano()) - time.Duration(ticks)*time.Second/hz
	return time.Now().Add(-sinceStart), nil
}
