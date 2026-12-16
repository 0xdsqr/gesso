package perf

import (
	"encoding/binary"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// processStart asks the kernel about this process with the kern.proc.pid
// sysctl. The answer is a struct kinfo_proc, which starts with the time the
// process did: seconds in 64 bits, then microseconds in 32.
func processStart() (time.Time, error) {
	const ctlKern, kernProc, kernProcPID = 1, 14, 1 // from sys/sysctl.h
	mib := [4]int32{ctlKern, kernProc, kernProcPID, int32(os.Getpid())}
	var info [1024]byte // the struct takes 648
	size := uintptr(len(info))
	_, _, errno := syscall.Syscall6(syscall.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&mib)), uintptr(len(mib)),
		uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&size)), 0, 0)
	if errno != 0 {
		return time.Time{}, errno
	}
	if size < 16 { // nothing known about the process
		return time.Time{}, syscall.ESRCH
	}
	sec := binary.LittleEndian.Uint64(info[:])
	usec := binary.LittleEndian.Uint32(info[8:])
	return time.Unix(int64(sec), int64(usec)*1000), nil
}
