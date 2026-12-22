package objc

import (
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"unsafe"
)

// layout says what C's rules for passing a type depend on.
type layout struct {
	size  uintptr
	float uintptr // the size of the fields, if all are floats of one size
	n     int     // how many fields, counting those of nested structs
	slot  uintptr // the size on the stack if it fits in a word

	// Whether each of the first two words holds an integer.
	//
	//lint:ignore U1000 used on amd64
	ints [2]bool
}

var layouts sync.Map // reflect.Type to *layout

// layoutOf returns the layout of t, which is a struct or a type a struct may
// contain. It panics if there is something in t that C code cannot be given.
func layoutOf(t reflect.Type) *layout {
	if l, ok := layouts.Load(t); ok {
		return l.(*layout)
	}
	l := &layout{size: t.Size(), slot: t.Size()}
	if k := t.Kind(); k == reflect.Struct || k == reflect.Array {
		l.slot = 8
	}
	floats := true
	l.add(t, 0, &floats)
	if l.n == 0 {
		panic(fmt.Sprintf("objc: %v is empty", t))
	}
	if !floats {
		l.float = 0
	}
	layouts.Store(t, l)
	return l
}

// add adds the fields of a t that is at offset off.
func (l *layout) add(t reflect.Type, off uintptr, floats *bool) {
	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			l.add(f.Type, off+f.Offset, floats)
		}
		return
	case reflect.Array:
		for i := range t.Len() {
			l.add(t.Elem(), off+uintptr(i)*t.Elem().Size(), floats)
		}
		return
	case reflect.Float32, reflect.Float64:
		if l.n > 0 && l.float != t.Size() {
			*floats = false
		}
		l.float = t.Size()
	case reflect.Bool, reflect.Uintptr,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		*floats = false
		if off < 16 {
			l.ints[off/8] = true
		}
	default:
		// A Go pointer in memory that the collector does not see as one would
		// be left dangling.
		panic(fmt.Sprintf("objc: C cannot be passed a %v", t))
	}
	l.n++
}

// words copies the size bytes at p, at most 16, which need not fill the last
// word.
func words(p unsafe.Pointer, size uintptr) (w [2]uint64) {
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&w)), 16), unsafe.Slice((*byte)(p), size))
	return w
}

// setWords is the reverse of words.
func setWords(p unsafe.Pointer, size uintptr, w [2]uint64) {
	copy(unsafe.Slice((*byte)(p), size), unsafe.Slice((*byte)(unsafe.Pointer(&w)), 16))
}

// Call calls f with args, as [Func.Call] does, and returns its result, which
// may be a number, a bool, or a struct of these.
func Call[T any](f Func, args ...any) T {
	l := layoutOf(reflect.TypeFor[T]())
	c := newCall(f)
	mem := c.wantResult(l)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	return result[T](c, l, mem)
}

// Send sends the message s to id with args, as [ID.Send] does, and returns the
// result, which may be a number, a bool, or a struct of these.
func Send[T any](id ID, s SEL, args ...any) T {
	if id == 0 {
		var zero T
		return zero
	}
	l := layoutOf(reflect.TypeFor[T]())
	c := newCall(sendFunc(l))
	mem := c.wantResult(l)
	c.int(uintptr(id), 8)
	c.int(uintptr(s), 8)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	return result[T](c, l, mem)
}

// result returns the result of c, which C has written to mem if that is not
// nil, and frees c.
func result[T any](c *call, l *layout, mem unsafe.Pointer) T {
	var v T
	if mem != nil {
		v = *(*T)(mem)
	} else {
		c.result(l, unsafe.Pointer(&v))
	}
	c.free()
	if b, ok := any(&v).(*bool); ok {
		*b = *(*uint8)(unsafe.Pointer(b)) != 0
	}
	return v
}

// Arg returns the next argument of m, which may be a number, a bool, or a
// struct of these.
func Arg[T any](m *Msg) T {
	var v T
	m.value(layoutOf(reflect.TypeFor[T]()), unsafe.Pointer(&v))
	if b, ok := any(&v).(*bool); ok {
		*b = *(*uint8)(unsafe.Pointer(b)) != 0
	}
	return v
}
