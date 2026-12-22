package objc

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"
)

// ID is an object or class. Messages to the zero ID do nothing and return
// zero.
type ID uintptr

// SEL is a selector, the name of a method.
type SEL uintptr

// Point is CGPoint.
type Point struct{ X, Y float64 }

// Size is CGSize.
type Size struct{ W, H float64 }

// Rect is CGRect.
type Rect struct{ X, Y, W, H float64 }

// Range is NSRange.
type Range struct{ Location, Length uint }

// How method type encodings spell the structs above.
const (
	pointType = "{CGPoint=dd}"
	rectType  = "{CGRect={CGPoint=dd}{CGSize=dd}}"
	rangeType = "{_NSRange=QQ}"
)

// cString returns s with a NUL after it.
func cString(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// callString calls fn with one string.
func callString(fn Func, s string) uintptr {
	p := cString(s)
	r := fn.Call(ToC(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return r
}

// Sel returns the selector called name.
func Sel(name string) SEL { return SEL(callString(selReg, name)) }

// Class returns the class called name, or 0 if no loaded library has it.
func Class(name string) ID { return ID(callString(getClass, name)) }

// Lib is a loaded library or framework.
type Lib uintptr

// Load loads the library at path.
func Load(path string) (Lib, error) {
	const rtldNow, rtldGlobal = 2, 8
	p := cString(path)
	defer runtime.KeepAlive(p)
	// dlerror's message belongs to the thread that failed.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := dlopen.Call(ToC(unsafe.Pointer(p)), rtldNow|rtldGlobal)
	if h == 0 {
		return 0, fmt.Errorf("objc: load %s: %w", path, loadError())
	}
	return Lib(h), nil
}

// Symbol returns the address of the function or variable called name.
func (l Lib) Symbol(name string) (Func, error) {
	p := cString(name)
	defer runtime.KeepAlive(p)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := dlsym.Call(uintptr(l), ToC(unsafe.Pointer(p)))
	if a == 0 {
		return 0, fmt.Errorf("objc: find %s: %w", name, loadError())
	}
	return Func(a), nil
}

// Var returns the value of the variable called name, such as a struct a
// framework exports. [Lib.Constant] is shorter for objects.
func Var[T any](l Lib, name string) (T, error) {
	a, err := l.Symbol(name)
	if err != nil {
		var zero T
		return zero, err
	}
	return **(**T)(unsafe.Pointer(&a)), nil
}

// Constant returns the object in the variable called name, such as an
// NSString constant.
func (l Lib) Constant(name string) (ID, error) {
	a, err := l.Symbol(name)
	if err != nil {
		return 0, err
	}
	return **(**ID)(unsafe.Pointer(&a)), nil
}

func loadError() error {
	p := dlerror.Call()
	if p == 0 {
		return errors.New("unknown error")
	}
	return errors.New(GoString(p))
}

// GoString returns a copy of the C string at p, or "" if p is 0.
func GoString(p uintptr) string {
	if p == 0 {
		return ""
	}
	b := *(**byte)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(b), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(b, n))
}

// send sends a message and returns the finished call, for the caller to read
// the result from and free.
func (id ID) send(s SEL, args []any) *call {
	c := newCall(msgSend)
	c.int(uintptr(id), 8)
	c.int(uintptr(s), 8)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	return c
}

// Send sends the message s with args, for methods that return an object or
// nothing. The methods below, and the function [Send], are the same for other
// results. Arguments may be of any type [Func.Call] takes, and must match what
// the method declares.
func (id ID) Send(s SEL, args ...any) ID {
	c := id.send(s, args)
	r := c.r[0]
	c.free()
	return ID(r)
}

// Int is [ID.Send] for methods that return an NSInteger.
func (id ID) Int(s SEL, args ...any) int {
	c := id.send(s, args)
	r := c.r[0]
	c.free()
	return int(r)
}

// Uint is [ID.Send] for methods that return an NSUInteger, or a smaller
// unsigned integer once converted to its type.
func (id ID) Uint(s SEL, args ...any) uint {
	c := id.send(s, args)
	r := c.r[0]
	c.free()
	return uint(r)
}

// Bool is [ID.Send] for methods that return a BOOL.
func (id ID) Bool(s SEL, args ...any) bool {
	c := id.send(s, args)
	r := uint8(c.r[0])
	c.free()
	return r != 0
}

// Float is [ID.Send] for methods that return a double or CGFloat.
func (id ID) Float(s SEL, args ...any) float64 {
	c := id.send(s, args)
	r := math.Float64frombits(c.f[0])
	c.free()
	return r
}

// Float32 is [ID.Send] for methods that return a float.
func (id ID) Float32(s SEL, args ...any) float32 {
	c := id.send(s, args)
	r := math.Float32frombits(uint32(c.f[0]))
	c.free()
	return r
}

// Point is [ID.Send] for methods that return a CGPoint.
func (id ID) Point(s SEL, args ...any) Point {
	c := id.send(s, args)
	r := Point{math.Float64frombits(c.f[0]), math.Float64frombits(c.f[1])}
	c.free()
	return r
}

// Rect is [ID.Send] for methods that return a CGRect. The result of sending
// to the zero ID is zero.
func (id ID) Rect(s SEL, args ...any) Rect {
	if id == 0 {
		return Rect{}
	}
	c := startRect()
	c.int(uintptr(id), 8)
	c.int(uintptr(s), 8)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	r := c.rect()
	c.free()
	return r
}

// SendSuper sends the message s to id as a method of super would receive it,
// super being the class above the one whose method is running.
func (id ID) SendSuper(super ID, s SEL, args ...any) ID {
	c := newCall(msgSendSuper)
	to := (*[2]ID)(c.memory(16))
	*to = [2]ID{id, super}
	c.int(uintptr(unsafe.Pointer(to)), 8)
	c.int(uintptr(s), 8)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	r := c.r[0]
	c.free()
	return ID(r)
}

// Signature says how C calls a method: the encoding of its result and
// arguments, https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/ObjCRuntimeGuide/Articles/ocrtTypeEncodings.html.
type Signature string

// The signatures of the methods gesso implements, named after the results
// and then the arguments following self and _cmd. Any other encoding will do
// as well: a method that takes two objects and an NSInteger and returns nothing
// is "v@:@@q".
const (
	Void             Signature = "v@:"
	VoidID           Signature = "v@:@"
	VoidSEL          Signature = "v@::"
	VoidIDRange      Signature = "v@:@" + rangeType
	VoidIDRangeRange Signature = "v@:@" + rangeType + rangeType
	VoidIDIDBlock    Signature = "v@:@@@?"
	VoidIDPointUint  Signature = "v@:@" + pointType + "Q"
	Bool             Signature = "B@:"
	BoolID           Signature = "B@:@"
	UintID           Signature = "Q@:@"
	UintIDInt        Signature = "Q@:@q"
	UintPoint        Signature = "Q@:" + pointType
	RangeNone        Signature = rangeType + "@:"
	IDNone           Signature = "@@:"
	IDRangePointer   Signature = "@@:" + rangeType + "^" + rangeType
	RectRangePointer Signature = rectType + "@:" + rangeType + "^" + rangeType
)

// Method is a method implemented in Go. Fn gets the object the message was
// sent to; it reads the arguments after self and _cmd from m, in order, and
// sets any result on m.
type Method struct {
	Name string                // the selector, such as "tableView:didClickRow:"
	Sig  Signature             // how C calls it
	Fn   func(self ID, m *Msg) // what it does
}

// NewClass defines a class called name, a subclass of super that declares
// the protocols and has the methods. Classes cannot be undone, so each name
// can be used once.
func NewClass(name string, super ID, protocols []string, methods []Method) (ID, error) {
	if super == 0 {
		return 0, fmt.Errorf("objc: class %s: no superclass", name)
	}
	p := cString(name)
	cls := ID(allocateClassPair.Call(super, ToC(unsafe.Pointer(p)), 0))
	runtime.KeepAlive(p)
	if cls == 0 {
		return 0, fmt.Errorf("objc: class %s: the name is taken", name)
	}
	for _, pr := range protocols {
		// A protocol nothing in the process uses is not there to declare.
		if id := callString(getProtocol, pr); id != 0 {
			addProtocol.Call(cls, id)
		}
	}
	for _, m := range methods {
		b := newBlock(string(m.Sig), func(msg *Msg) { m.Fn(msg.ID(), msg) })
		imp := impOfBlock.Call(b)
		types := cString(string(m.Sig))
		ok := uint8(addMethod.Call(cls, Sel(m.Name), imp, ToC(unsafe.Pointer(types)))) != 0
		runtime.KeepAlive(types)
		if !ok {
			return 0, fmt.Errorf("objc: class %s: method %s defined twice", name, m.Name)
		}
	}
	registerPair.Call(cls)
	return cls, nil
}
