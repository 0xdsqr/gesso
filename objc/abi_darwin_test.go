package objc

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unsafe"
)

// cTime is CMTime.
type cTime struct {
	Value int64
	Scale int32
	Flags uint32
	Epoch int64
}

type named int16

// cType is a Go type and the C type it stands for.
type cType struct {
	c    string // how C spells it
	rand func() any
	call func(f Func, args ...any) any
	arg  func(m *Msg) any
	load func(p unsafe.Pointer) any
	put  func(p unsafe.Pointer, v any)
	ret  func(m *Msg, v any) // nil if Msg cannot return it
}

func typ[T any](c string, ret func(*Msg, T)) cType {
	t := cType{
		c: c,
		rand: func() any {
			var v T
			randomize(reflect.ValueOf(&v).Elem())
			return v
		},
		call: func(f Func, args ...any) any { return Call[T](f, args...) },
		arg:  func(m *Msg) any { return Arg[T](m) },
		load: func(p unsafe.Pointer) any { return *(*T)(p) },
		put:  func(p unsafe.Pointer, v any) { *(*T)(p) = v.(T) },
	}
	if ret != nil {
		t.ret = func(m *Msg, v any) { ret(m, v.(T)) }
	}
	return t
}

func randomize(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			randomize(v.Field(i))
		}
	case reflect.Array:
		for i := range v.Len() {
			randomize(v.Index(i))
		}
	case reflect.Bool:
		v.SetBool(rand.IntN(2) == 0)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(rand.Float64() - 0.5)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(rand.Uint64()))
	default:
		v.SetUint(rand.Uint64())
	}
}

var cTypes = []cType{
	typ("signed char", func(m *Msg, v int8) { m.ReturnInt(int(v)) }),
	typ("unsigned short", func(m *Msg, v uint16) { m.ReturnUint(uint(v)) }),
	typ("int", func(m *Msg, v int32) { m.ReturnInt(int(v)) }),
	typ("unsigned", func(m *Msg, v uint32) { m.ReturnUint(uint(v)) }),
	typ("long", (*Msg).ReturnInt),
	typ("unsigned long", (*Msg).ReturnUint),
	typ("_Bool", (*Msg).ReturnBool),
	typ[named]("short", nil),
	typ("float", (*Msg).ReturnFloat32),
	typ("double", (*Msg).ReturnFloat),
	typ("struct { double a, b; }", (*Msg).ReturnPoint),
	typ("struct { unsigned long a, b; }", (*Msg).ReturnRange),
	typ[Rect]("struct { double a, b, c, d; }", nil),
	typ[cTime]("struct { long a; int b; unsigned c; long d; }", nil),
	typ[struct{ A [6]float64 }]("struct { double a[6]; }", nil),
	typ[struct{ A, B float32 }]("struct { float a, b; }", nil),
	typ[struct{ A, B, C float32 }]("struct { float a, b, c; }", nil),
	typ[struct{ A [5]float32 }]("struct { float a[5]; }", nil),
	typ[struct{ A uint8 }]("struct { unsigned char a; }", nil),
	typ[struct{ A, B int32 }]("struct { int a, b; }", nil),
	typ[struct{ A, B, C uint32 }]("struct { unsigned a, b, c; }", nil),
	typ[struct {
		A int64
		B float64
	}]("struct { long a; double b; }", nil),
	typ[struct {
		A float32
		B int16
		C float64
	}]("struct { float a; short b; double c; }", nil),
	typ[struct {
		A float64
		B float32
	}]("struct { double a; float b; }", nil),
	typ[struct {
		A cTime
		B [3]uint8
	}]("struct { struct { long a; int b; unsigned c; long d; } a; unsigned char b[3]; }", nil),
}

const abiSlot = 64 // bytes for each value in the C buffers

// TestAgainstC compiles functions with random arguments and results, and
// checks that values pass between them and Go in both directions.
func TestAgainstC(t *testing.T) {
	const clang = "/usr/bin/clang"
	if _, err := exec.LookPath(clang); err != nil {
		t.Skip(err)
	}
	type function struct {
		result cType
		args   []cType
	}
	var fns []function
	src := new(bytes.Buffer)
	fmt.Fprintf(src, "#include <string.h>\n_Alignas(16) char in[%d], out[%[1]d];\n", 32*abiSlot)
	for i, ty := range cTypes {
		fmt.Fprintf(src, "typedef %s T%d;\n", ty.c, i)
	}
	for i := range 400 {
		var f function
		r := rand.IntN(len(cTypes))
		f.result = cTypes[r]
		var params, save, load []string
		for a, size := 0, uintptr(0); a < rand.IntN(14); a++ {
			k := rand.IntN(len(cTypes))
			// Stay within what a call has room for.
			if size += reflect.TypeOf(cTypes[k].rand()).Size() + 8; size > 200 {
				break
			}
			f.args = append(f.args, cTypes[k])
			params = append(params, fmt.Sprintf("T%d a%d", k, a))
			save = append(save, fmt.Sprintf("memcpy(out+%d, &a%d, sizeof a%[2]d);", a*abiSlot, a))
			load = append(load, fmt.Sprintf("*(T%d*)(in+%d)", k, a*abiSlot))
		}
		fns = append(fns, f)
		ps := strings.Join(params, ", ")
		if ps == "" {
			ps = "void"
		}
		fmt.Fprintf(src, "T%d f%d(%s) { %s return *(T%[1]d*)in; }\n", r, i, ps, strings.Join(save, " "))
		if f.result.ret == nil {
			fmt.Fprintf(src, "void c%d(void (*fn)(%s)) { fn(%s); }\n", i, ps, strings.Join(load, ", "))
		} else {
			fmt.Fprintf(src, "void c%d(T%d (*fn)(%s)) { *(T%[2]d*)out = fn(%[4]s); }\n", i, r, ps, strings.Join(load, ", "))
		}
	}
	dylib := filepath.Join(t.TempDir(), "abi.dylib")
	cmd := exec.Command(clang, "-arch", map[bool]string{true: "arm64", false: "x86_64"}[intRegs == 8],
		"-O1", "-w", "-dynamiclib", "-o", dylib, "-x", "c", "-")
	cmd.Stdin = src
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("no working C compiler: %v\n%s", err, msg)
	}
	lib, err := Load(dylib)
	if err != nil {
		t.Fatal(err)
	}
	symbol := func(name string) Func {
		f, err := lib.Symbol(name)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	at := func(f Func, i int) unsafe.Pointer {
		return unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&f)), i*abiSlot)
	}
	in, out := symbol("in"), symbol("out")
	for i, f := range fns {
		var types []string
		args := make([]any, len(f.args))
		for a, ty := range f.args {
			types = append(types, ty.c)
			args[a] = ty.rand()
		}
		sig := fmt.Sprintf("%s (%s)", f.result.c, strings.Join(types, ", "))
		result := f.result.rand()

		f.result.put(at(in, 0), result)
		if got := f.result.call(symbol(fmt.Sprintf("f%d", i)), args...); got != result {
			t.Errorf("%s returned %v, want %v", sig, got, result)
		}
		for a, ty := range f.args {
			if got := ty.load(at(out, a)); got != args[a] {
				t.Errorf("%s: C got argument %d as %v, want %v", sig, a, got, args[a])
			}
			ty.put(at(in, a), args[a])
		}

		got := make([]any, len(args))
		fn := NewFunc(func(m *Msg) {
			useStack(20)
			for a, ty := range f.args {
				got[a] = ty.arg(m)
			}
			if f.result.ret != nil {
				f.result.ret(m, result)
			}
		})
		symbol(fmt.Sprintf("c%d", i)).Call(fn)
		fn.Free()
		for a := range args {
			if got[a] != args[a] {
				t.Errorf("%s: Go got argument %d as %v, want %v", sig, a, got[a], args[a])
			}
		}
		if f.result.ret != nil {
			if got := f.result.load(at(out, 0)); got != result {
				t.Errorf("%s: C got the result %v, want %v", sig, got, result)
			}
		}
	}
}

func coreMedia(t testing.TB) Lib {
	t.Helper()
	l, err := Load("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// The system's own functions and methods take and return a CMTime, which is
// too large for registers.
func TestStructs(t *testing.T) {
	l := coreMedia(t)
	if _, err := Load("/System/Library/Frameworks/AVFoundation.framework/AVFoundation"); err != nil {
		t.Fatal(err)
	}
	defer pool()()
	zero, err := Var[cTime](l, "kCMTimeZero")
	if err != nil || zero != (cTime{Scale: 1, Flags: 1}) {
		t.Fatalf("kCMTimeZero is %+v, %v", zero, err)
	}
	add, err := l.Symbol("CMTimeAdd")
	if err != nil {
		t.Fatal(err)
	}
	a := cTime{Value: 3, Scale: 600, Flags: 1}
	sum := Call[cTime](add, a, a)
	if sum != (cTime{Value: 6, Scale: 600, Flags: 1}) {
		t.Errorf("3/600 + 3/600 is %+v", sum)
	}
	v := Class("NSValue").Send(Sel("valueWithCMTime:"), sum)
	if got := Send[cTime](v, Sel("CMTimeValue")); got != sum {
		t.Errorf("CMTime came back as %+v", got)
	}
	if got := Send[cTime](0, Sel("CMTimeValue")); got != (cTime{}) {
		t.Errorf("a message to nil returned %+v", got)
	}
	v = Class("NSValue").Send(Sel("valueWithSize:"), Size{7, 8})
	if got := Send[Size](v, Sel("sizeValue")); got != (Size{7, 8}) {
		t.Errorf("size came back as %v", got)
	}
}

// A Go function called through a plain C function pointer, on threads that
// are not Go's.
func TestNewFunc(t *testing.T) {
	create, join := libc(t, "pthread_create"), libc(t, "pthread_join")
	fn := NewFunc(func(m *Msg) {
		useStack(500)
		m.ReturnUint(uint(m.Uintptr()) * 2)
	})
	threads := make([]uintptr, 50)
	sink = threads
	for i := range threads {
		if r := create.Call(ToC(unsafe.Pointer(&threads[i])), 0, fn, i); int32(r) != 0 {
			t.Fatalf("pthread_create: %d", int32(r))
		}
	}
	for i, th := range threads {
		r := new(uintptr)
		join.Call(th, ToC(unsafe.Pointer(r)))
		if *r != uintptr(i)*2 {
			t.Errorf("thread %d returned %d", i, *r)
		}
	}
	fn.Free()

	// Every slot leads to its own function, and can be used again.
	for range 2 {
		var all []Func
		for i := range slots {
			all = append(all, NewFunc(func(m *Msg) { m.ReturnInt(i) }))
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Error("NewFunc had room for one more")
				}
			}()
			NewFunc(func(*Msg) {})
		}()
		for i, f := range all {
			if got := f.Call(); got != uintptr(i) {
				t.Errorf("function %d returned %d", i, got)
			}
			f.Free()
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a function was freed twice")
		}
	}()
	fn.Free()
}

func TestRefusedTypes(t *testing.T) {
	for _, v := range []any{"x", struct{}{}, struct{ P *int }{}, struct{ S string }{}, new(int), nil} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a %T was passed to C", v)
				}
			}()
			libc(t, "labs").Call(v)
		}()
	}
}

func BenchmarkCallStruct(b *testing.B) {
	add, err := coreMedia(b).Symbol("CMTimeAdd")
	if err != nil {
		b.Fatal(err)
	}
	v := cTime{Value: 3, Scale: 600, Flags: 1}
	b.ReportAllocs()
	for b.Loop() {
		Call[cTime](add, v, v)
	}
}
