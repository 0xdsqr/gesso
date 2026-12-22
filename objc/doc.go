// Package objc calls C functions and Objective-C methods on macOS, and lets
// Objective-C call Go, with nothing but the Go toolchain: no cgo and no other
// modules.
//
// Gesso talks to macOS through this package, and a program can use it to reach
// what gesso does not cover. It is unstable: its API may change in any
// release, even once the rest of gesso's no longer does. It is also as unforgiving as C, and a
// call with the wrong arguments can crash the program or corrupt its memory.
//
// # Using it
//
// [Load] a framework, find its functions with [Lib.Symbol], and call them with
// [Func.Call], or with [Call] when the result is not an integer:
//
//	type Time struct { // CMTime
//		Value     int64
//		Timescale int32
//		Flags     uint32
//		Epoch     int64
//	}
//
//	lib, err := objc.Load("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
//	add, err := lib.Symbol("CMTimeAdd")
//	sum := objc.Call[Time](add, a, b)
//
// Messages go to objects and classes with [ID.Send] and its variants, or with
// [Send] for a result of any other type:
//
//	now := objc.Class("NSDate").Send(objc.Sel("date"))
//	secs := now.Float(objc.Sel("timeIntervalSince1970"))
//
// Go functions become blocks with [NewBlock], plain C function pointers with
// [NewFunc] and methods with [NewClass]. Each reads its arguments from a [Msg].
// C may call them on any thread.
//
// Objects follow the usual rules of ownership: whoever got one from alloc, new
// or copy, or retained it, releases it. Methods that return autoreleased
// objects need an NSAutoreleasePool on the same thread, held there with
// [runtime.LockOSThread]; the main thread of a gesso app has one while events
// are handled.
//
// # Calling out
//
// C expects its arguments in particular registers, which Go's own calling
// convention does not use. Every call is described by a small call record
// holding the registers and stack words to set. The record is handed to
// [runtime.cgocall], which switches to the thread's system stack and runs a
// short assembly routine (call_darwin_*.s) that loads the registers, calls
// the function and stores what it returned.
//
// Records come from a pool rather than the Go stack. If the C function calls
// back into Go, the Go stack may grow and so move, and the assembly routine
// would be left holding an address in the old one. For the same reason a
// pointer passed to a function that calls back must not point into the stack.
//
// # Calling in
//
// Every function Objective-C can call is a block: a C object holding a
// function pointer, which receives the block itself as its first argument. A
// [Block] is therefore enough to find the Go function to run, so one assembly
// entry point serves them all. Methods are blocks too, turned into ordinary
// implementations by imp_implementationWithBlock.
//
// A plain C function pointer carries nothing but its address, so [NewFunc] hands
// out addresses from a fixed table of entry points, each of which notes its
// own number and joins the path that blocks take.
//
// # Threads
//
// Go without cgo cannot run C libraries that start threads of their own: the
// runtime has no state for such a thread, and a signal landing on one ends
// the program. runtime_darwin.go supplies the few hooks the runtime asks of
// cgo, which makes those threads work. A program built with CGO_ENABLED=1
// uses the standard runtime/cgo instead.
//
// [runtime.cgocall]: https://go.dev/src/runtime/cgocall.go
package objc
