package objc

import (
	"math"
	"unsafe"
)

//go:cgo_import_dynamic gesso_objc_msgSend_stret objc_msgSend_stret "/usr/lib/libobjc.A.dylib"

var msgSendStret, rectEntryPC Func

const (
	intRegs   = 6
	floatRegs = 8
)

// stackSlot returns the space an argument takes on the stack.
func stackSlot(uintptr) uintptr { return 8 }

// floats passes a struct of float64s. Two go in registers if both fit; a
// larger struct always goes on the stack.
func (c *call) floats(v ...float64) {
	if len(v) > 2 || c.nf+len(v) > floatRegs {
		for _, x := range v {
			c.push(math.Float64bits(x), 8)
		}
		return
	}
	for _, x := range v {
		c.float(math.Float64bits(x), 8)
	}
}

// spillPair notes that a pair did not fit in the integer registers; later
// arguments may still use the one left over.
func (c *call) spillPair() {}

// startRect returns a message send whose result is a Rect. A struct that
// large is written to memory the caller names in a hidden first argument.
func startRect() *call {
	c := newCall(msgSendStret)
	c.int(uintptr(unsafe.Pointer(&c.ret)), 8)
	return c
}

// rect returns the result of a call from startRect.
func (c *call) rect() Rect { return Rect{c.ret[0], c.ret[1], c.ret[2], c.ret[3]} }

// rectFlags and rectEntry say how a block that returns a Rect is called: with
// the address to write it to as a hidden argument before the block itself.
const rectFlags = 1 << 29 // BLOCK_USE_STRET

func rectEntry() Func { return rectEntryPC }

// ReturnRect sets the result of a method that returns a Rect.
func (m *Msg) ReturnRect(r Rect) {
	**(**Rect)(unsafe.Pointer(&m.hidden)) = r
	m.r[0] = m.hidden
}
