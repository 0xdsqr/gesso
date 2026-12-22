package objc

import (
	"math"
	"unsafe"
)

const (
	intRegs   = 8
	floatRegs = 8

	slotSize = 8 // bytes of code for each of the slots
)

// stackSlot returns the space an argument of size bytes takes on the stack.
func stackSlot(size uintptr) uintptr { return size }

// floats passes a struct of float64s: in registers if all of it fits, and
// otherwise on the stack, after which no argument uses these registers.
func (c *call) floats(v ...float64) {
	if c.nf+len(v) > floatRegs {
		c.nf = floatRegs
	}
	for _, x := range v {
		c.float(math.Float64bits(x), 8)
	}
}

// spillPair notes that a pair did not fit in the integer registers, after
// which no argument uses them.
func (c *call) spillPair() { c.nr = intRegs }

// startRect returns a message send whose result is a Rect.
func startRect() *call { return newCall(msgSend) }

// rect returns the result of a call from startRect, which is in registers.
func (c *call) rect() Rect {
	return Rect{
		math.Float64frombits(c.f[0]), math.Float64frombits(c.f[1]),
		math.Float64frombits(c.f[2]), math.Float64frombits(c.f[3]),
	}
}

// rectFlags and rectEntry say how a block that returns a Rect is called: like
// any other.
const rectFlags = 0

func rectEntry() Func { return blockEntryPC }

// intRegs returns how many integer registers of m hold arguments.
func (m *Msg) intRegs() int { return intRegs }

// inFloats reports whether a struct goes in floating-point registers, one for
// each field.
func (l *layout) inFloats() bool { return l.float != 0 && l.n <= 4 }

// value passes the struct at p.
func (c *call) value(l *layout, p unsafe.Pointer) {
	switch {
	case l.inFloats():
		if c.nf+l.n > floatRegs {
			c.nf = floatRegs
		}
		for i := range l.n {
			c.float(loadFloat(p, l.float, i), l.float)
		}
	case l.size > 16:
		mem := c.memory(l.size)
		copy(unsafe.Slice((*byte)(mem), l.size), unsafe.Slice((*byte)(p), l.size))
		c.int(uintptr(mem), 8)
	case l.size > 8:
		w := words(p, l.size)
		c.pair(uintptr(w[0]), uintptr(w[1]))
	default:
		c.int(uintptr(words(p, l.size)[0]), l.slot)
	}
}

// loadFloat returns the bits of float i of those at p, each size bytes.
func loadFloat(p unsafe.Pointer, size uintptr, i int) uint64 {
	if size == 4 {
		return uint64(*(*uint32)(unsafe.Add(p, i*4)))
	}
	return *(*uint64)(unsafe.Add(p, i*8))
}

func storeFloat(p unsafe.Pointer, size uintptr, i int, bits uint64) {
	if size == 4 {
		*(*uint32)(unsafe.Add(p, i*4)) = uint32(bits)
	} else {
		*(*uint64)(unsafe.Add(p, i*8)) = bits
	}
}

func sendFunc(*layout) Func { return msgSend }

// wantResult prepares c for a result, and returns where C will write it, or
// nil if it will be in registers.
func (c *call) wantResult(l *layout) unsafe.Pointer {
	if l.inFloats() || l.size <= 16 {
		return nil
	}
	mem := c.memory(l.size)
	c.r[8] = uintptr(mem)
	return mem
}

// result copies the result from registers to p.
func (c *call) result(l *layout, p unsafe.Pointer) {
	if l.inFloats() {
		for i := range l.n {
			storeFloat(p, l.float, i, c.f[i])
		}
		return
	}
	setWords(p, l.size, [2]uint64{uint64(c.r[0]), uint64(c.r[1])})
}

// value copies the next argument to p.
func (m *Msg) value(l *layout, p unsafe.Pointer) {
	switch {
	case l.inFloats():
		if m.nf+l.n > floatRegs {
			m.nf = floatRegs
		}
		for i := range l.n {
			storeFloat(p, l.float, i, m.float(l.float))
		}
	case l.size > 16:
		from := m.int(8)
		copy(unsafe.Slice((*byte)(p), l.size), unsafe.Slice(*(**byte)(unsafe.Pointer(&from)), l.size))
	case l.size > 8:
		if m.nr+2 > intRegs {
			m.nr = intRegs
		}
		a := m.int(8)
		setWords(p, l.size, [2]uint64{uint64(a), uint64(m.int(8))})
	default:
		setWords(p, l.size, [2]uint64{uint64(m.int(l.slot))})
	}
}

// ReturnRect sets the result of a method that returns a Rect.
func (m *Msg) ReturnRect(r Rect) {
	m.f[0], m.f[1] = math.Float64bits(r.X), math.Float64bits(r.Y)
	m.f[2], m.f[3] = math.Float64bits(r.W), math.Float64bits(r.H)
}
