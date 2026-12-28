package objc

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var sink any // keeps test data off the stack, which moves during callbacks

func libc(t testing.TB, name string) Func {
	t.Helper()
	l, err := Load("/usr/lib/libSystem.B.dylib")
	if err != nil {
		t.Fatal(err)
	}
	f, err := l.Symbol(name)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func foundation(t testing.TB) {
	t.Helper()
	if _, err := Load("/System/Library/Frameworks/Foundation.framework/Foundation"); err != nil {
		t.Fatal(err)
	}
}

// pool starts an autorelease pool and returns the function that ends it. A
// pool belongs to a thread, so the goroutine stays on this one until then.
func pool() func() {
	runtime.LockOSThread()
	p := Class("NSAutoreleasePool").Send(Sel("new"))
	return func() {
		p.Send(Sel("drain"))
		runtime.UnlockOSThread()
	}
}

// useStack makes the goroutine's stack grow, and so move.
//
//go:noinline
func useStack(n int) byte {
	var pad [256]byte
	pad[n%len(pad)] = byte(n)
	if n == 0 {
		return pad[0]
	}
	return useStack(n-1) + pad[(n+1)%len(pad)]
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load("/no/such.dylib"); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("Load of a missing library: %v", err)
	}
	l, err := Load("/usr/lib/libSystem.B.dylib")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Symbol("gesso_no_such_function"); err == nil || !strings.Contains(err.Error(), "gesso_no_such_function") {
		t.Errorf("Symbol of a missing function: %v", err)
	}
}

func TestSendResults(t *testing.T) {
	foundation(t)
	defer pool()()
	num := Class("NSNumber")
	for _, v := range []float64{0, -1.5, math.Pi, math.Inf(1), math.MaxFloat64} {
		n := num.Send(Sel("numberWithDouble:"), v)
		if got := n.Float(Sel("doubleValue")); got != v {
			t.Errorf("double %v came back as %v", v, got)
		}
	}
	if got := num.Send(Sel("numberWithFloat:"), float32(-2.25)).Float32(Sel("floatValue")); got != -2.25 {
		t.Errorf("float came back as %v", got)
	}
	if got := num.Send(Sel("numberWithInteger:"), -42).Int(Sel("integerValue")); got != -42 {
		t.Errorf("NSInteger came back as %v", got)
	}
	if got := num.Send(Sel("numberWithShort:"), int16(-7)).Int(Sel("integerValue")); got != -7 {
		t.Errorf("short came back as %v", got)
	}
	if got := num.Send(Sel("numberWithUnsignedInt:"), uint32(math.MaxUint32)).Uint(Sel("unsignedIntegerValue")); got != math.MaxUint32 {
		t.Errorf("unsigned int came back as %v", got)
	}
	for _, v := range []bool{true, false} {
		if got := num.Send(Sel("numberWithBool:"), v).Bool(Sel("boolValue")); got != v {
			t.Errorf("BOOL %v came back as %v", v, got)
		}
	}
	r := Rect{1, -2, 3.5, 4}
	val := Class("NSValue").Send(Sel("valueWithRect:"), r)
	if got := val.Rect(Sel("rectValue")); got != r {
		t.Errorf("rect came back as %v", got)
	}
	if got := Class("NSValue").Send(Sel("valueWithPoint:"), Point{5, 6}).Point(Sel("pointValue")); got != (Point{5, 6}) {
		t.Errorf("point came back as %v", got)
	}
	if ID(0).Send(Sel("self")) != 0 || ID(0).Float(Sel("doubleValue")) != 0 || ID(0).Rect(Sel("rectValue")) != (Rect{}) {
		t.Error("a message to nil did not return zero")
	}
}

// Every argument type the platform package sends, including enough of them to
// spill to the stack, arrives as sent.
func TestArguments(t *testing.T) {
	foundation(t)
	var log []string
	say := func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }
	name := fmt.Sprintf("GessoArgs%d", rand.Uint64()) // a name works once per process
	cls, err := NewClass(name, Class("NSObject"), []string{"NSObject", "GessoNoSuchProtocol"}, []Method{
		{"void", Void, func(ID, *Msg) { say("void") }},
		{"id:", VoidID, func(_ ID, m *Msg) { say("id %d", m.ID()) }},
		{"range:r:", VoidIDRange, func(_ ID, m *Msg) { say("id %d range %d %d", m.ID(), m.Uint(), m.Uint()) }},
		{"point:p:u:", VoidIDPointUint, func(_ ID, m *Msg) {
			id, p := m.ID(), Arg[Point](m)
			say("id %d point %v %v uint %d", id, p.X, p.Y, m.Uint())
		}},
		{"b", Bool, func(_ ID, m *Msg) { m.ReturnBool(true) }},
		{"bid:", BoolID, func(_ ID, m *Msg) { m.ReturnBool(m.ID() == 1) }},
		{"uid:", UintID, func(_ ID, m *Msg) { m.ReturnUint(uint(m.ID()) * 2) }},
		{"mask:c:", UintIDInt, func(_ ID, m *Msg) { m.ReturnUint(uint(m.ID()) + uint(-m.Int())) }},
		{"range", RangeNone, func(_ ID, m *Msg) { m.ReturnRange(Range{7, 8}) }},
		{"same", IDNone, func(self ID, m *Msg) { m.ReturnID(self) }},
		{"rect:a:", RectRangePointer, func(_ ID, m *Msg) {
			a, b := m.Uint(), m.Uint()
			useStack(2000)
			m.ReturnRect(Rect{float64(a), float64(b), 3, 4})
		}},
		{"hash", "Q@:", func(_ ID, m *Msg) { m.ReturnUint(99) }},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := cls.Send(Sel("new"))
	defer o.Send(Sel("release"))
	o.Send(Sel("void"))
	o.Send(Sel("id:"), ID(5))
	o.Send(Sel("range:r:"), ID(6), Range{1, 2})
	o.Send(Sel("point:p:u:"), ID(7), Point{1.5, -2.5}, uint(9))
	want := []string{"void", "id 5", "id 6 range 1 2", "id 7 point 1.5 -2.5 uint 9"}
	if !slices.Equal(log, want) {
		t.Errorf("got %q, want %q", log, want)
	}
	if !o.Bool(Sel("b")) || !o.Bool(Sel("bid:"), ID(1)) || o.Bool(Sel("bid:"), ID(2)) {
		t.Error("BOOL results are wrong")
	}
	if got := o.Uint(Sel("uid:"), ID(21)); got != 42 {
		t.Errorf("NSUInteger result is %d", got)
	}
	if got := o.Uint(Sel("mask:c:"), ID(1), -4); got != 5 {
		t.Errorf("mask result is %d", got)
	}
	if o.Send(Sel("same")) != o {
		t.Error("self did not come back")
	}
	if got := o.Rect(Sel("rect:a:"), Range{11, 12}, ToC(nil)); got != (Rect{11, 12, 3, 4}) {
		t.Errorf("rect result is %v", got)
	}
	if o.Uint(Sel("hash")) != 99 || uint(o.SendSuper(Class("NSObject"), Sel("hash"))) == 99 {
		t.Error("SendSuper did not reach the superclass")
	}
	if !o.Bool(Sel("respondsToSelector:"), Sel("rect:a:")) {
		t.Error("the class does not know its own method")
	}
	if _, err := NewClass(name, Class("NSObject"), nil, nil); err == nil {
		t.Error("the same class name worked twice")
	}
	if _, err := NewClass("GessoOrphan", 0, nil, nil); err == nil {
		t.Error("a class with no superclass was made")
	}
}

// An event's fields are integers of
// several widths, a point and a double, and its last argument does not fit in
// registers on either architecture.
func TestStackArguments(t *testing.T) {
	if _, err := Load("/System/Library/Frameworks/AppKit.framework/AppKit"); err != nil {
		t.Fatal(err)
	}
	defer pool()()
	ev := Class("NSEvent").Send(
		Sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(15), Point{3, 4}, uint(1<<17), 12.5, 0, ID(0), int16(-3), -101, 202)
	if ev == 0 {
		t.Fatal("no event")
	}
	if p := ev.Point(Sel("locationInWindow")); p != (Point{3, 4}) {
		t.Errorf("location is %v", p)
	}
	if v := ev.Float(Sel("timestamp")); v != 12.5 {
		t.Errorf("timestamp is %v", v)
	}
	if a, b, c := int16(ev.Int(Sel("subtype"))), ev.Int(Sel("data1")), ev.Int(Sel("data2")); a != -3 || b != -101 || c != 202 {
		t.Errorf("subtype, data1, data2 are %d, %d, %d", a, b, c)
	}
}

// The layout of stack arguments, which Apple packs on arm64.
func TestPush(t *testing.T) {
	c := new(call)
	c.nr, c.nf = intRegs, floatRegs
	c.args([]any{uintptr(1), true, int32(-1), float32(1), int16(2), Rect{1, 2, 3, 4}})
	want := uintptr(8 + 1 + 3 + 4 + 4 + 2 + 2 + 32)
	if runtime.GOARCH == "amd64" {
		want = 9 * 8
	}
	if c.off != want {
		t.Errorf("used %d bytes, want %d", c.off, want)
	}
	defer func() {
		if recover() == nil {
			t.Error("too many arguments were accepted")
		}
	}()
	for range maxStack {
		c.arg(1)
	}
}

func comparer() *Block {
	return NewBlock(func(m *Msg) {
		a, b := **(**int64)(unsafe.Pointer(&m.r[1])), **(**int64)(unsafe.Pointer(&m.r[2]))
		switch {
		case a < b:
			m.r[0] = ^uintptr(0)
		case a > b:
			m.r[0] = 1
		default:
			m.r[0] = 0
		}
	})
}

// A sort in C compares through Go while the stack moves, the collector runs
// and other goroutines are scheduled.
func TestCallbacksUnderLoad(t *testing.T) {
	sort := libc(t, "qsort_b")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					runtime.KeepAlive(new([1 << 16]byte))
					runtime.Gosched()
				}
			}
		})
	}
	defer wg.Wait()
	defer close(stop)
	n := 0
	cmp := comparer()
	inner := cmp.fn
	cmp.fn = func(m *Msg) {
		if n++; n%500 == 0 {
			runtime.GC()
			useStack(2000)
			time.Sleep(time.Microsecond)
		}
		inner(m)
	}
	defer cmp.Free()
	for range 10 {
		v := make([]int64, 1000)
		sink = v
		for i := range v {
			v[i] = rand.Int64()
		}
		sort.Call(ToC(unsafe.Pointer(&v[0])), len(v), 8, cmp)
		if !slices.IsSorted(v) {
			t.Fatal("not sorted")
		}
	}
}

// A callback may call C, which calls back again.
func TestNestedCallbacks(t *testing.T) {
	sort := libc(t, "qsort_b")
	depth, deepest := 0, 0
	var cmp *Block
	cmp = NewBlock(func(m *Msg) {
		depth++
		deepest = max(deepest, depth)
		if depth < 50 {
			v := []int64{2, 1}
			sink = v
			sort.Call(ToC(unsafe.Pointer(&v[0])), 2, 8, cmp)
		}
		depth--
		m.r[0] = 0
	})
	defer cmp.Free()
	v := []int64{2, 1}
	sink = v
	sort.Call(ToC(unsafe.Pointer(&v[0])), 2, 8, cmp)
	if deepest != 50 {
		t.Errorf("reached depth %d", deepest)
	}
}

// A panic in a callback passes through C to a recover in Go.
func TestPanicThroughC(t *testing.T) {
	sort := libc(t, "qsort_b")
	boom := NewBlock(func(*Msg) { panic("boom") })
	defer boom.Free()
	for range 10 {
		func() {
			defer func() {
				if r := recover(); r != "boom" {
					t.Errorf("recovered %v", r)
				}
			}()
			v := []int64{2, 1}
			sink = v
			sort.Call(ToC(unsafe.Pointer(&v[0])), 2, 8, boom)
		}()
	}
}

// Threads the system made, rather than Go, run Go code.
func TestForeignThreads(t *testing.T) {
	queue := libc(t, "dispatch_get_global_queue").Call(0, 0)
	async, sync2 := libc(t, "dispatch_group_async"), libc(t, "dispatch_group_wait")
	group := libc(t, "dispatch_group_create").Call()
	var mu sync.Mutex
	n := 0
	b := NewBlock(func(*Msg) {
		useStack(500)
		runtime.Gosched()
		mu.Lock()
		n++
		mu.Unlock()
	})
	defer b.Free()
	for range 200 {
		async.Call(group, queue, b)
	}
	sync2.Call(group, ^uintptr(0))
	if n != 200 {
		t.Errorf("%d of 200 blocks ran", n)
	}
}

// A signal that lands on a thread Go did not start reaches the program, where
// without the runtime hooks it would end it.
func TestSignalOnForeignThread(t *testing.T) {
	create, join, raise := libc(t, "pthread_create"), libc(t, "pthread_join"), libc(t, "raise")
	got := make(chan os.Signal, 1)
	signal.Notify(got, syscall.SIGUSR1)
	defer signal.Stop(got)
	th := new(uintptr)
	sink = th
	if r := create.Call(ToC(unsafe.Pointer(th)), 0, uintptr(raise), int(syscall.SIGUSR1)); r != 0 {
		t.Fatalf("pthread_create: %d", r)
	}
	join.Call(*th, 0)
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Error("the signal was lost")
	}
}

func TestThreads(t *testing.T) {
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			runtime.LockOSThread() // never unlocked, so the thread exits
			useStack(200)
			time.Sleep(time.Millisecond)
		})
	}
	wg.Wait()
}

func TestSetenvReachesC(t *testing.T) {
	get := libc(t, "getenv")
	t.Setenv("GESSO_OBJC_TEST", "yes")
	if p := callString(get, "GESSO_OBJC_TEST"); p == 0 || GoString(p) != "yes" {
		t.Error("C does not see os.Setenv")
	}
	os.Unsetenv("GESSO_OBJC_TEST")
	if callString(get, "GESSO_OBJC_TEST") != 0 {
		t.Error("C does not see os.Unsetenv")
	}
}

func TestNoAllocations(t *testing.T) {
	foundation(t)
	if raceEnabled {
		t.Skip("the race detector makes sync.Pool drop items")
	}
	defer pool()()
	n := Class("NSNumber").Send(Sel("numberWithDouble:"), 1.0)
	v := Class("NSValue").Send(Sel("valueWithRect:"), Rect{1, 2, 3, 4})
	double, rect, equal := Sel("doubleValue"), Sel("rectValue"), Sel("isEqual:")
	if a := testing.AllocsPerRun(1000, func() {
		n.Float(double)
		v.Rect(rect)
		n.Bool(equal, v)
	}); a != 0 {
		t.Errorf("%v allocations", a)
	}
}

func BenchmarkCall(b *testing.B) {
	abs := libc(b, "labs")
	b.ReportAllocs()
	for b.Loop() {
		abs.Call(-7)
	}
}

func BenchmarkSendFloat(b *testing.B) {
	foundation(b)
	defer pool()()
	n, s := Class("NSNumber").Send(Sel("numberWithDouble:"), 1.0), Sel("doubleValue")
	b.ReportAllocs()
	for b.Loop() {
		n.Float(s)
	}
}

func BenchmarkSendRect(b *testing.B) {
	foundation(b)
	defer pool()()
	n, s := Class("NSValue").Send(Sel("valueWithRect:"), Rect{1, 2, 3, 4}), Sel("rectValue")
	b.ReportAllocs()
	for b.Loop() {
		n.Rect(s)
	}
}

func BenchmarkCallback(b *testing.B) {
	sort, cmp := libc(b, "qsort_b"), comparer()
	defer cmp.Free()
	v := []int64{1, 2}
	sink = v
	b.ReportAllocs()
	for b.Loop() {
		sort.Call(ToC(unsafe.Pointer(&v[0])), 2, 8, cmp)
	}
}

func TestInvoke(t *testing.T) {
	var got []any
	b := NewBlock(func(m *Msg) { got = append(got, m.Uint(), m.Bool(), m.Bool()) })
	defer b.Free()
	ID(unsafe.Pointer(b)).Invoke(uint(7), true, false)
	// C leaves whatever it likes above the byte of a BOOL.
	ID(unsafe.Pointer(b)).Invoke(uint(8), uint(0xFFFFFF00), uint(0xFF01))
	if want := []any{uint(7), true, false, uint(8), false, true}; !slices.Equal(got, want) {
		t.Errorf("block got %v, want %v", got, want)
	}
}

// TestInvokeKeepsArguments checks that Go memory passed to a block is not
// collected while the block runs.
func TestInvokeKeepsArguments(t *testing.T) {
	var gone atomic.Bool
	early := false
	b := NewBlock(func(*Msg) {
		for range 5 {
			runtime.GC()
			time.Sleep(time.Millisecond)
		}
		early = gone.Load()
	})
	defer b.Free()
	func() {
		v := new([64]int)
		runtime.SetFinalizer(v, func(*[64]int) { gone.Store(true) })
		ID(uintptr(unsafe.Pointer(b))).Invoke(ToC(unsafe.Pointer(v)))
	}()
	if early {
		t.Error("the argument was collected during the call")
	}
}
