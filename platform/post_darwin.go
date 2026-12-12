package platform

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
)

var posted struct {
	mu      sync.Mutex
	fns     []func()
	pending bool
	target  atomic.Uintptr
}

// Post schedules fn to run on the main goroutine. It may be called from any
// goroutine, including before [Run], and functions run in the order posted.
func Post(fn func()) {
	posted.mu.Lock()
	posted.fns = append(posted.fns, fn)
	wake := !posted.pending
	posted.pending = true
	posted.mu.Unlock()
	if wake {
		wakeMain()
	}
}

func wakeMain() {
	if t := objc.ID(posted.target.Load()); t != 0 {
		t.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("stDrain"), objc.ID(0), false)
	}
}

func startPosting(delegate objc.ID) {
	posted.target.Store(uintptr(delegate))
	posted.mu.Lock()
	pending := posted.pending
	posted.mu.Unlock()
	if pending {
		wakeMain()
	}
}

func drainPosted() {
	posted.mu.Lock()
	fns := posted.fns
	posted.fns, posted.pending = nil, false
	posted.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// OpenURL opens url in the user's default app for it, such as the browser for
// a web address, and reports whether it could.
func OpenURL(url string) bool {
	u := class("NSURL").Send(sel("URLWithString:"), nsString(url))
	if u == 0 {
		return false
	}
	ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
	return objc.Send[bool](ws, sel("openURL:"), u)
}
