//go:build darwin

package objc

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// TestPointersStayPut passes C short strings, which the compiler would keep on
// the stack if it could, while stacks shrink and move. C must get an address
// that the string still has afterwards.
func TestPointersStayPut(t *testing.T) {
	lib, err := Load("/usr/lib/libSystem.B.dylib")
	if err != nil {
		t.Fatal(err)
	}
	memchr, err := lib.Symbol("memchr")
	if err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(time.Second)
	var moved atomic.Int64
	var wait sync.WaitGroup
	for range 4 {
		wait.Go(func() {
			for time.Now().Before(stop) {
				deepen(200) // so that the next collection shrinks the stack
				for range 200 {
					p := cString("NSString")
					if memchr.Call(ToC(unsafe.Pointer(p)), int('N'), 8) != uintptr(unsafe.Pointer(p)) {
						moved.Add(1)
					}
				}
			}
		})
	}
	for time.Now().Before(stop) {
		runtime.GC()
	}
	wait.Wait()
	if n := moved.Load(); n > 0 {
		t.Errorf("%d strings moved during the call", n)
	}
}

//go:noinline
func deepen(n int) byte {
	var pad [128]byte
	if n > 0 {
		pad[n%128] = deepen(n - 1)
	}
	return pad[n%64]
}
