package objc

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

// Block is a Go function that C code can call through a pointer to the
// block. The first fields are the layout the compiler gives blocks in C; see
// https://clang.llvm.org/docs/Block-ABI-Apple.html.
type Block struct {
	isa    Func
	flags  int32
	_      int32
	invoke Func
	desc   *blockDesc

	fn func(*Msg)
}

type blockDesc struct {
	_, size   uintptr
	signature *byte
	_         uintptr
}

const (
	blockIsGlobal     = 1 << 28 // nothing copies or frees it
	blockHasSignature = 1 << 30
)

// live holds the blocks C may still call, which the collector cannot see.
var live sync.Map

// NewBlock returns a block that calls fn, which reads the block's arguments
// from m in order and sets its result. C may call the block, on any thread,
// until Free.
func NewBlock(fn func(m *Msg)) *Block { return newBlock("", fn) }

// newBlock is [NewBlock] for a function with the given type encoding, which
// matters only if it returns a Rect.
func newBlock(types string, fn func(*Msg)) *Block {
	b := &Block{
		isa:    globalBlockClass,
		flags:  blockIsGlobal | blockHasSignature,
		invoke: blockEntryPC,
		desc:   &blockDesc{size: unsafe.Sizeof(Block{}), signature: cString(types)},
		fn:     fn,
	}
	if len(types) >= len(rectType) && types[:len(rectType)] == rectType {
		b.flags |= rectFlags
		b.invoke = rectEntry()
	}
	live.Store(b, true)
	return b
}

// Free lets the block be collected. C must not call it again.
func (b *Block) Free() { live.Delete(b) }

// Invoke calls the block id, one that C or Objective-C passed to Go.
func (id ID) Invoke(args ...any) {
	invoke := (*(**Block)(unsafe.Pointer(&id))).invoke
	c := newCall(invoke)
	c.int(uintptr(id), 8)
	c.args(args)
	c.do()
	runtime.KeepAlive(args)
	c.free()
}

// Msg is a call from C to Go: its arguments, read in order with the methods
// named after their types and with [Arg], and its result. It is valid until the
// function it was passed to returns.
type Msg struct {
	// The assembly knows this layout.
	r [8]uintptr
	f [8]uint64
	//lint:ignore U1000 used on amd64
	hidden uintptr // where to write a result that does not fit in registers
	slot   uintptr // 1 + the index in slots, or 0 for a block
	stack  uintptr // the arguments that did not fit in registers
	nr, nf int     // registers read so far
	off    uintptr // bytes of stack read so far
}

// enterFn is what the assembly runs when C calls in.
//
//lint:ignore U1000 used by the assembly
var enterFn = enter

func enter(m *Msg) {
	if m.slot != 0 {
		fn := slots[m.slot-1].Load()
		if fn == nil {
			panic("objc: C called a function after Free")
		}
		(*fn)(m)
		return
	}
	b := *(**Block)(unsafe.Pointer(&m.r[0]))
	m.nr = 1
	b.fn(m)
}

// slots holds the functions [NewFunc] has made. A C function pointer carries
// nothing but its address, so the assembly has an entry for each slot.
var slots [256]atomic.Pointer[func(*Msg)]

// NewFunc returns the address of a C function that calls fn, which reads the
// arguments from m in order and sets the result. C may call it, on any
// thread, until [Func.Free]. At most 256 can exist at a time, and NewFunc
// panics beyond that. Prefer [NewBlock], which has no limit, where C takes
// either.
func NewFunc(fn func(m *Msg)) Func {
	for i := range slots {
		if slots[i].CompareAndSwap(nil, &fn) {
			return slotEntriesPC + Func(i*slotSize)
		}
	}
	panic("objc: too many functions from NewFunc")
}

// Free gives up a function that [NewFunc] returned. C must not call it again.
func (f Func) Free() {
	i := (f - slotEntriesPC) / slotSize
	if i >= Func(len(slots)) || slots[i].Swap(nil) == nil {
		panic("objc: Free of a function that is not from NewFunc")
	}
}

// int returns the next argument, an integer or pointer that is size bytes
// wide in C.
func (m *Msg) int(size uintptr) uintptr {
	if m.nr < m.intRegs() {
		v := m.r[m.nr]
		m.nr++
		return v
	}
	return uintptr(m.pop(size))
}

func (m *Msg) float(size uintptr) uint64 {
	if m.nf < floatRegs {
		v := m.f[m.nf]
		m.nf++
		return v
	}
	return m.pop(size)
}

// pop reads the next argument on the stack; see [call.push].
func (m *Msg) pop(size uintptr) uint64 {
	slot := stackSlot(size)
	m.off = (m.off + slot - 1) &^ (slot - 1)
	p := unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&m.stack)), m.off)
	m.off += slot
	switch slot {
	case 1:
		return uint64(*(*uint8)(p))
	case 2:
		return uint64(*(*uint16)(p))
	case 4:
		return uint64(*(*uint32)(p))
	}
	return *(*uint64)(p)
}

// ID returns the next argument, an object.
func (m *Msg) ID() ID { return ID(m.int(8)) }

// Uintptr returns the next argument, a pointer.
func (m *Msg) Uintptr() uintptr { return m.int(8) }

// Int returns the next argument, an NSInteger.
func (m *Msg) Int() int { return int(m.int(8)) }

// Uint returns the next argument, an NSUInteger.
func (m *Msg) Uint() uint { return uint(m.int(8)) }

// Int32 returns the next argument, an int, OSStatus or other int32_t.
func (m *Msg) Int32() int32 { return int32(m.int(4)) }

// Uint32 returns the next argument, a uint32_t.
func (m *Msg) Uint32() uint32 { return uint32(m.int(4)) }

// Bool returns the next argument, a BOOL, of which C sets only the low byte.
func (m *Msg) Bool() bool { return uint8(m.int(1)) != 0 }

// Float returns the next argument, a double or CGFloat.
func (m *Msg) Float() float64 { return math.Float64frombits(m.float(8)) }

// Float32 returns the next argument, a float.
func (m *Msg) Float32() float32 { return math.Float32frombits(uint32(m.float(4))) }

// ReturnID sets the result.
func (m *Msg) ReturnID(v ID) { m.r[0] = uintptr(v) }

// ReturnInt sets the result, which may be any signed integer in C.
func (m *Msg) ReturnInt(v int) { m.r[0] = uintptr(v) }

// ReturnUint sets the result, which may be any unsigned integer or a pointer
// in C.
func (m *Msg) ReturnUint(v uint) { m.r[0] = uintptr(v) }

// ReturnBool sets the result.
func (m *Msg) ReturnBool(v bool) {
	m.r[0] = 0
	if v {
		m.r[0] = 1
	}
}

// ReturnFloat sets the result, a double or CGFloat.
func (m *Msg) ReturnFloat(v float64) { m.f[0] = math.Float64bits(v) }

// ReturnFloat32 sets the result, a float.
func (m *Msg) ReturnFloat32(v float32) { m.f[0] = uint64(math.Float32bits(v)) }

// ReturnPoint sets the result.
func (m *Msg) ReturnPoint(v Point) { m.ReturnSize(Size{v.X, v.Y}) }

// ReturnSize sets the result.
func (m *Msg) ReturnSize(v Size) { m.f[0], m.f[1] = math.Float64bits(v.W), math.Float64bits(v.H) }

// ReturnRange sets the result.
func (m *Msg) ReturnRange(v Range) { m.r[0], m.r[1] = uintptr(v.Location), uintptr(v.Length) }
