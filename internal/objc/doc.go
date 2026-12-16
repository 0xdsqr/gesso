// Package objc calls C functions and Objective-C methods on macOS, and lets
// Objective-C call Go, with nothing but the Go toolchain: no cgo and no other
// modules.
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
