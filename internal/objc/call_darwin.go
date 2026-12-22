package objc

import (
	"math"
	"runtime"
	"sync"
	"unsafe"
)

// The linker records these as imports from the system libraries, which every
// program loads anyway. Frameworks are loaded at run time with [Load]
// instead, so that programs that open no window do without them.

//go:cgo_import_dynamic gesso_dlopen dlopen "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_dlsym dlsym "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_dlerror dlerror "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic gesso_objc_msgSend objc_msgSend "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_objc_msgSendSuper objc_msgSendSuper "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_objc_getClass objc_getClass "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_objc_getProtocol objc_getProtocol "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_sel_registerName sel_registerName "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_objc_allocateClassPair objc_allocateClassPair "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_objc_registerClassPair objc_registerClassPair "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_class_addProtocol class_addProtocol "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_class_addMethod class_addMethod "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_imp_implementationWithBlock imp_implementationWithBlock "/usr/lib/libobjc.A.dylib"
//go:cgo_import_dynamic gesso_NSConcreteGlobalBlock _NSConcreteGlobalBlock "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic _ _ "/usr/lib/libobjc.A.dylib"

// Addresses of the functions above, of loadCall and of blockEntry, set by
// data directives in call_darwin_*.s.
var (
	loadCallPC, blockEntryPC Func

	dlopen, dlsym, dlerror             Func
	msgSend, msgSendSuper              Func
	getClass, getProtocol, selReg      Func
	allocateClassPair, registerPair    Func
	addProtocol, addMethod, impOfBlock Func
	globalBlockClass                   Func // of blocks that nothing copies or frees
)

// Func is the address of a C function.
type Func uintptr

//go:linkname cgocall runtime.cgocall
func cgocall(fn, arg unsafe.Pointer) int32

// maxStack is how many words of arguments can be passed on the stack.
const maxStack = 16

// call is one call to C. The assembly knows the layout as far as stack.
type call struct {
	fn     uintptr
	r      [9]uintptr // integer registers; on arm64 r[8] points to a large result
	f      [8]uint64  // floating-point registers
	nstack uintptr    // words used in stack
	stack  [maxStack]uintptr

	nr, nf int     // registers used so far
	off    uintptr // bytes of stack used so far
	ret    [4]float64
	super  [2]uintptr
}

var calls = sync.Pool{New: func() any { return new(call) }}

func newCall(fn Func) *call {
	c := calls.Get().(*call)
	c.fn, c.nr, c.nf, c.off = uintptr(fn), 0, 0, 0
	return c
}

// do makes the call. The results are then in c.r and c.f until c is freed.
func (c *call) do() {
	c.nstack = (c.off + 7) / 8
	cgocall(*(*unsafe.Pointer)(unsafe.Pointer(&loadCallPC)), unsafe.Pointer(c))
}

func (c *call) free() { calls.Put(c) }

// Ref is a pointer to Go memory, to pass to C.
type Ref struct{ p unsafe.Pointer }

// ToC returns p to pass to C, and makes sure that what it points to is on the
// heap. On a stack, which can move while C is running, C would be left with
// where it used to be. C must not keep the pointer after the call.
func ToC(p unsafe.Pointer) Ref {
	if escape.now { // which the compiler does not know never happens
		escape.p = p
	}
	return Ref{p}
}

var escape struct {
	now bool
	p   unsafe.Pointer
}

// int passes an integer or pointer that is size bytes wide in C.
func (c *call) int(v uintptr, size uintptr) {
	if c.nr < intRegs {
		c.r[c.nr] = v
		c.nr++
		return
	}
	c.push(uint64(v), size)
}

func (c *call) float(bits uint64, size uintptr) {
	if c.nf < floatRegs {
		c.f[c.nf] = bits
		c.nf++
		return
	}
	c.push(bits, size)
}

// push puts an argument in the next stack slot, which is as wide as the
// argument on Apple's arm64 and eight bytes on Intel.
func (c *call) push(v uint64, size uintptr) {
	size = stackSlot(size)
	c.off = (c.off + size - 1) &^ (size - 1)
	if c.off+size > maxStack*8 {
		panic("objc: too many arguments")
	}
	p := unsafe.Add(unsafe.Pointer(&c.stack), c.off)
	switch size {
	case 1:
		*(*uint8)(p) = uint8(v)
	case 2:
		*(*uint16)(p) = uint16(v)
	case 4:
		*(*uint32)(p) = uint32(v)
	default:
		*(*uint64)(p) = v
	}
	c.off += size
}

func (c *call) args(args []any) {
	for _, a := range args {
		c.arg(a)
	}
}

// arg passes a. The types are listed, rather than found by reflection, so
// that passing an argument costs a few nanoseconds and allocates nothing.
func (c *call) arg(a any) {
	switch v := a.(type) {
	case ID:
		c.int(uintptr(v), 8)
	case SEL:
		c.int(uintptr(v), 8)
	case uintptr:
		c.int(v, 8)
	case Ref:
		c.int(uintptr(v.p), 8)
	case *Block:
		c.int(uintptr(unsafe.Pointer(v)), 8)
	case bool:
		n := uintptr(0)
		if v {
			n = 1
		}
		c.int(n, 1)
	case int:
		c.int(uintptr(v), 8)
	case uint:
		c.int(uintptr(v), 8)
	case int16:
		c.int(uintptr(v), 2)
	case uint16:
		c.int(uintptr(v), 2)
	case int32:
		c.int(uintptr(v), 4)
	case uint32:
		c.int(uintptr(v), 4)
	case float64:
		c.float(math.Float64bits(v), 8)
	case float32:
		c.float(uint64(math.Float32bits(v)), 4)
	case Point:
		c.floats(v.X, v.Y)
	case Size:
		c.floats(v.W, v.H)
	case Rect:
		c.floats(v.X, v.Y, v.W, v.H)
	case Range:
		c.pair(uintptr(v.Location), uintptr(v.Length))
	default:
		panic("objc: argument of a type that call.arg does not list")
	}
}

// pair passes a struct of two words, which goes in registers only whole.
func (c *call) pair(a, b uintptr) {
	if c.nr+2 > intRegs {
		c.spillPair()
		c.push(uint64(a), 8)
		c.push(uint64(b), 8)
		return
	}
	c.int(a, 8)
	c.int(b, 8)
}

// Call calls f with args and returns its result if that is an integer or a
// pointer. Arguments may be integers, floats, bools, and the types of this package;
// pass a pointer with [ToC].
func (f Func) Call(args ...any) uintptr {
	c := newCall(f)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	r := c.r[0]
	c.free()
	return r
}
