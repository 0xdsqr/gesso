//go:build !cgo

package objc

import _ "unsafe" // for go:linkname

// The Go runtime leaves these variables for runtime/cgo to fill in, and with
// iscgo set it allocates the per-thread state that calls in and out of C need.
// See runtime/cgo.go and runtime/proc.go. The functions are in
// runtime_darwin_*.s; each takes the C calling convention.

//go:cgo_import_dynamic gesso_pthread_self pthread_self "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_get_stacksize_np pthread_get_stacksize_np "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_get_stackaddr_np pthread_get_stackaddr_np "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_attr_init pthread_attr_init "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_attr_getstacksize pthread_attr_getstacksize "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_attr_setdetachstate pthread_attr_setdetachstate "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_create pthread_create "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_pthread_sigmask pthread_sigmask "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_setenv setenv "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_unsetenv unsetenv "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic _ _ "/usr/lib/libSystem.B.dylib"

//go:linkname iscgo runtime.iscgo
var iscgo = true

// Stand-ins for the assembly functions, so that Go can take their addresses
// in the initializers below, before any code runs.
//
//go:linkname gesso_rt_init gesso_rt_init
//go:linkname gesso_rt_thread_start gesso_rt_thread_start
//go:linkname gesso_rt_stack_bounds gesso_rt_stack_bounds
//go:linkname gesso_rt_setenv gesso_rt_setenv
//go:linkname gesso_rt_unsetenv gesso_rt_unsetenv
//go:linkname gesso_rt_nop gesso_rt_nop
var (
	gesso_rt_init         byte
	gesso_rt_thread_start byte
	gesso_rt_stack_bounds byte
	gesso_rt_setenv       byte
	gesso_rt_unsetenv     byte
	gesso_rt_nop          byte
)

//go:linkname _cgo_init _cgo_init
var _cgo_init = &gesso_rt_init

//go:linkname _cgo_thread_start _cgo_thread_start
var _cgo_thread_start = &gesso_rt_thread_start

//go:linkname _cgo_getstackbound _cgo_getstackbound
var _cgo_getstackbound = &gesso_rt_stack_bounds

//go:linkname _cgo_setenv runtime._cgo_setenv
var _cgo_setenv = &gesso_rt_setenv

//go:linkname _cgo_unsetenv runtime._cgo_unsetenv
var _cgo_unsetenv = &gesso_rt_unsetenv

//go:linkname _cgo_notify_runtime_init_done _cgo_notify_runtime_init_done
var _cgo_notify_runtime_init_done = &gesso_rt_nop

// Always zero: a thread C started gives its Go state back after each call
// into Go, rather than keeping it until the thread exits.
var pthreadKeyCreated uintptr

//go:linkname _cgo_pthread_key_created _cgo_pthread_key_created
var _cgo_pthread_key_created = &pthreadKeyCreated

//go:linkname set_crosscall2 runtime.set_crosscall2
var set_crosscall2 = nop

//go:nosplit
func nop() {}

// setg and mstart are addresses inside the runtime, which hands them to
// _cgo_init and _cgo_thread_start: the function that makes a goroutine the
// current one on this thread, and the one every new thread runs.
//
//lint:ignore U1000 used by the assembly
var setg, mstart uintptr
