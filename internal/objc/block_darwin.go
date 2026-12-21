package objc

import (
	"sync"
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
	c.free()
}

// Msg is a call from C to a [Block]: its arguments, read in order with the
// methods named after their types, and its result.
type Msg struct {
	// The assembly knows this layout.
	r [8]uintptr
	f [8]uint64
	//lint:ignore U1000 used on amd64
	hidden uintptr // where to write a result that does not fit in registers
	nr     int     // registers read so far
}

// callBlockFn is what blockEntry runs.
//
//lint:ignore U1000 used by blockEntry
var callBlockFn = callBlock

func callBlock(m *Msg) {
	b := *(**Block)(unsafe.Pointer(&m.r[0]))
	m.nr = 1
	b.fn(m)
}

func (m *Msg) int() uintptr {
	if m.nr >= intRegs {
		panic("objc: block has more arguments than registers")
	}
	v := m.r[m.nr]
	m.nr++
	return v
}

// ID returns the next argument, an object.
func (m *Msg) ID() ID { return ID(m.int()) }

// Int returns the next argument, an NSInteger.
func (m *Msg) Int() int { return int(m.int()) }

// Uint returns the next argument, an NSUInteger.
func (m *Msg) Uint() uint { return uint(m.int()) }

// Bool returns the next argument, a BOOL, of which C sets only the low byte.
func (m *Msg) Bool() bool { return uint8(m.int()) != 0 }

// ReturnID sets the result.
func (m *Msg) ReturnID(v ID) { m.r[0] = uintptr(v) }

// ReturnUint sets the result.
func (m *Msg) ReturnUint(v uint) { m.r[0] = uintptr(v) }

// ReturnBool sets the result.
func (m *Msg) ReturnBool(v bool) {
	m.r[0] = 0
	if v {
		m.r[0] = 1
	}
}

// ReturnRange sets the result.
func (m *Msg) ReturnRange(v Range) { m.r[0], m.r[1] = uintptr(v.Location), uintptr(v.Length) }
