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

	slotSize = 5 // bytes of code for each of the slots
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
	c.int(uintptr(c.memory(unsafe.Sizeof(Rect{}))), 8)
	return c
}

// rect returns the result of a call from startRect.
func (c *call) rect() Rect { return *(*Rect)(unsafe.Pointer(&c.mem)) }

// rectFlags and rectEntry say how a block that returns a Rect is called: with
// the address to write it to as a hidden argument before the block itself.
const rectFlags = 1 << 29 // BLOCK_USE_STRET

func rectEntry() Func { return rectEntryPC }

// intRegs returns how many integer registers of m hold arguments: one fewer
// if the hidden argument took one.
func (m *Msg) intRegs() int {
	if m.hidden != 0 {
		return intRegs - 1
	}
	return intRegs
}

// regs returns how many registers of each kind a struct of at most two words
// needs. A word goes in a floating-point register if it holds only floats.
func (l *layout) regs() (nr, nf int) {
	for i := range int(l.size+7) / 8 {
		if l.ints[i] {
			nr++
		} else {
			nf++
		}
	}
	return nr, nf
}

// value passes the struct at p: in registers if it is small and all of it
// fits, and otherwise on the stack.
func (c *call) value(l *layout, p unsafe.Pointer) {
	if l.size <= 16 {
		w := words(p, l.size)
		nr, nf := l.regs()
		fits := c.nr+nr <= intRegs && c.nf+nf <= floatRegs
		for i := range nr + nf {
			switch {
			case !fits:
				c.push(w[i], 8)
			case l.ints[i]:
				c.int(uintptr(w[i]), 8)
			default:
				c.float(w[i], 8)
			}
		}
		return
	}
	for off := uintptr(0); off < l.size; off += 8 {
		c.push(words(unsafe.Add(p, off), min(8, l.size-off))[0], 8)
	}
}

func sendFunc(l *layout) Func {
	if l.size > 16 {
		return msgSendStret
	}
	return msgSend
}

// wantResult prepares c for a result, and returns where C will write it, or
// nil if it will be in registers.
func (c *call) wantResult(l *layout) unsafe.Pointer {
	if l.size <= 16 {
		return nil
	}
	mem := c.memory(l.size)
	c.int(uintptr(mem), 8)
	return mem
}

// result copies the result from registers to p.
func (c *call) result(l *layout, p unsafe.Pointer) {
	var w [2]uint64
	nr, nf := 0, 0
	for i := range int(l.size+7) / 8 {
		if l.ints[i] {
			w[i] = uint64(c.r[nr])
			nr++
		} else {
			w[i] = c.f[nf]
			nf++
		}
	}
	setWords(p, l.size, w)
}

// value copies the next argument to p.
func (m *Msg) value(l *layout, p unsafe.Pointer) {
	if l.size <= 16 {
		var w [2]uint64
		nr, nf := l.regs()
		fits := m.nr+nr <= m.intRegs() && m.nf+nf <= floatRegs
		for i := range nr + nf {
			switch {
			case !fits:
				w[i] = m.pop(8)
			case l.ints[i]:
				w[i] = uint64(m.int(8))
			default:
				w[i] = m.float(8)
			}
		}
		setWords(p, l.size, w)
		return
	}
	for off := uintptr(0); off < l.size; off += 8 {
		setWords(unsafe.Add(p, off), min(8, l.size-off), [2]uint64{m.pop(8)})
	}
}

// ReturnRect sets the result of a method that returns a Rect.
func (m *Msg) ReturnRect(r Rect) {
	**(**Rect)(unsafe.Pointer(&m.hidden)) = r
	m.r[0] = m.hidden
}
