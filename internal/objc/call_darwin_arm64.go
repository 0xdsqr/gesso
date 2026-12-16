package objc

import "math"

const (
	intRegs   = 8
	floatRegs = 8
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

// ReturnRect sets the result of a method that returns a Rect.
func (m *Msg) ReturnRect(r Rect) {
	m.f[0], m.f[1] = math.Float64bits(r.X), math.Float64bits(r.Y)
	m.f[2], m.f[3] = math.Float64bits(r.W), math.Float64bits(r.H)
}
