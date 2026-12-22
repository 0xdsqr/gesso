package opentype

import "errors"

// cff is a Compact Font Format table, whose glyphs are little programs, Adobe
// Technical Notes #5176 and #5177.
type cff struct {
	glyphs, global index
	charset        table   // the names of the glyphs from the second on
	adobe          bool    // the names are Adobe's standard ones in order
	local          []index // the private subroutines of each font dict
	selector       table   // which font dict each glyph uses
}

// index is an array of byte strings.
type index struct {
	n, width int
	offsets  table
	data     table // where offset 0 is
}

// readIndex reads the index at the start of t and returns what follows it.
func readIndex(t table) (index, table) {
	n := t.u16(0)
	if n == 0 {
		return index{}, t.from(2)
	}
	x := index{width: t.u8(2)}
	if x.width < 1 || x.width > 4 {
		return index{}, nil
	}
	x.n = t.count(n, 3+x.width, x.width)
	x.offsets = t.from(3)
	x.data = t.from(3 + (n+1)*x.width - 1)
	return x, x.data.from(x.offset(n))
}

func (x index) offset(i int) int {
	v := 0
	for k := range x.width {
		v = v<<8 | x.offsets.u8(i*x.width+k)
	}
	return v
}

func (x index) at(i int) table {
	if i < 0 || i >= x.n {
		return nil
	}
	a, b := x.offset(i), x.offset(i+1)
	return x.data.slice(a, b-a)
}

// Operators of the dictionaries, those of two bytes with 12 in the high one.
const (
	dictCharset     = 15
	dictCharStrings = 17
	dictPrivate     = 18
	dictSubrs       = 19
	dictFDArray     = 12<<8 | 36
	dictFDSelect    = 12<<8 | 37
)

// maxDict is the most of a dictionary that is read. They take a few hundred
// bytes; only a damaged font has one as long as this.
const maxDict = 1 << 12

// dict returns the operands of each of the operators in t that are used here,
// the last there are. Real numbers are given as zero, since none are needed.
func dict(t table) map[int][]int {
	t = t.slice(0, maxDict)
	found := map[int][]int{}
	var args []int
	for i := 0; i < len(t); {
		b := t.u8(i)
		i++
		switch {
		case b <= 21:
			if b == 12 {
				b = 12<<8 | t.u8(i)
				i++
			}
			switch b {
			case dictCharset, dictCharStrings, dictPrivate, dictSubrs, dictFDArray, dictFDSelect:
				found[b] = args
				args = nil
			}
			args = args[:0]
		case b == 28:
			args = append(args, t.i16(i))
			i += 2
		case b == 29:
			args = append(args, int(int32(t.u32(i))))
			i += 4
		case b == 30: // digits of four bits, to one that is 15
			for i < len(t) && t[i]&0xF != 0xF && t[i]>>4 != 0xF {
				i++
			}
			i++
			args = append(args, 0)
		case b >= 32 && b <= 246:
			args = append(args, b-139)
		case b >= 247 && b <= 250:
			args = append(args, (b-247)*256+t.u8(i)+108)
			i++
		case b >= 251 && b <= 254:
			args = append(args, -(b-251)*256-t.u8(i)-108)
			i++
		}
	}
	return found
}

func parseCFF(t table) (*cff, error) {
	c := &cff{}
	_, rest := readIndex(t.from(t.u8(2))) // names
	tops, rest := readIndex(rest)
	_, rest = readIndex(rest) // strings
	c.global, _ = readIndex(rest)

	// private returns the private subroutines a font dict leads to.
	private := func(d map[int][]int) (local index) {
		if p := d[dictPrivate]; len(p) == 2 {
			size, at := p[0], p[1]
			if subrs := dict(t.slice(at, size))[dictSubrs]; len(subrs) == 1 {
				local, _ = readIndex(t.from(at + subrs[0]))
			}
		}
		return local
	}
	top := dict(tops.at(0))
	if at := top[dictCharStrings]; len(at) == 1 {
		c.glyphs, _ = readIndex(t.from(at[0]))
	}
	if at := top[dictCharset]; len(at) == 0 || at[0] == 0 {
		c.adobe = true
	} else if at[0] > 2 { // 1 and 2 are of small capitals and such
		c.charset = t.from(at[0])
	}
	if at := top[dictFDArray]; len(at) == 1 {
		// Large fonts are divided into several with a dictionary each.
		fonts, _ := readIndex(t.from(at[0]))
		for i := range min(fonts.n, 256) {
			c.local = append(c.local, private(dict(fonts.at(i))))
		}
		if at := top[dictFDSelect]; len(at) == 1 {
			c.selector = t.from(at[0])
		}
	} else {
		c.local = []index{private(top)}
	}
	if c.glyphs.n == 0 {
		return nil, errors.New("opentype: the CFF table has no glyphs")
	}
	return c, nil
}

// subrs returns the private subroutines for glyph g.
func (c *cff) subrs(g int) index {
	i := 0
	if s := c.selector; s != nil {
		switch s.u8(0) {
		case 0:
			i = s.u8(1 + g)
		case 3: // ranges of glyphs, each its first glyph and dictionary
			n := s.count(s.u16(1), 3, 3)
			k := search(n, func(k int) bool { return s.u16(3+3*k) > g })
			if k > 0 {
				i = s.u8(3 + 3*(k-1) + 2)
			}
		}
	}
	if i >= len(c.local) {
		return index{}
	}
	return c.local[i]
}

// standard has the runs of codes that Adobe's standard encoding uses, as the
// first and last of each. The names of the characters are numbered in order.
var standard = [...][2]uint8{
	{32, 126},
	{161, 175},
	{177, 180},
	{182, 189},
	{191, 191},
	{193, 200},
	{202, 203},
	{205, 208},
	{225, 225},
	{227, 227},
	{232, 235},
	{241, 241},
	{245, 245},
	{248, 251},
}

// standardGlyph returns the glyph for a code of Adobe's standard encoding, or
// 0 if there is none.
func (c *cff) standardGlyph(code int) int {
	name, found := 1, false
	for _, r := range standard {
		if code <= int(r[1]) {
			name += code - int(r[0])
			found = code >= int(r[0])
			break
		}
		name += int(r[1]-r[0]) + 1
	}
	if !found {
		return 0
	}
	if c.adobe {
		if name < c.glyphs.n {
			return name
		}
		return 0
	}
	t := c.charset
	switch format := t.u8(0); format {
	case 0:
		for g := 1; g < c.glyphs.n && 1+2*g <= len(t); g++ {
			if t.u16(2*g-1) == name {
				return g
			}
		}
	case 1, 2: // runs of names, each its first and how many more there are
		size := 2 + format
		for g, at := 1, 1; g < c.glyphs.n && at+size <= len(t); at += size {
			first, more := t.u16(at), t.u8(at+2)
			if format == 2 {
				more = t.u16(at + 2)
			}
			if k := name - first; k >= 0 && k <= more && g+k < c.glyphs.n {
				return g + k
			}
			g += more + 1
		}
	}
	return 0
}

// interpreter runs glyph programs: numbers are pushed on a stack, and
// operators use all of it.
type interpreter struct {
	out    *Outline
	global index
	local  index
	stack  [48]float32
	n      int
	pen    Point
	stems  int
	open   bool // a contour has been started
	steps  int
	accent struct {
		set   bool
		at    Point  // where the accent goes
		codes [2]int // the letter and the accent, in the standard encoding
	}
}

var errProgram = errors.New("opentype: bad glyph program")

func (in *interpreter) run(c *cff, g int, o *Outline) error {
	*in = interpreter{out: o, global: c.global, local: c.subrs(g)}
	_, err := in.exec(c.glyphs.at(g), 0)
	if accent := in.accent; err == nil && accent.set {
		// An old way to make an accented letter out of two other glyphs.
		for i, code := range accent.codes {
			g := c.standardGlyph(code)
			in.n, in.stems, in.pen, in.local = 0, 0, Point{}, c.subrs(g)
			if i == 1 {
				in.pen = accent.at
			}
			if g == 0 {
				continue
			}
			if _, err = in.exec(c.glyphs.at(g), 0); err != nil {
				break
			}
		}
	}
	in.out = nil
	return err
}

// Operators of glyph programs.
const (
	opHStem      = 1
	opVStem      = 3
	opVMoveTo    = 4
	opRLineTo    = 5
	opHLineTo    = 6
	opVLineTo    = 7
	opRRCurveTo  = 8
	opCallSubr   = 10
	opReturn     = 11
	opEscape     = 12
	opEndChar    = 14
	opHStemHM    = 18
	opHintMask   = 19
	opCntrMask   = 20
	opRMoveTo    = 21
	opHMoveTo    = 22
	opVStemHM    = 23
	opRCurveLine = 24
	opRLineCurve = 25
	opVVCurveTo  = 26
	opHHCurveTo  = 27
	opCallGSubr  = 29
	opVHCurveTo  = 30
	opHVCurveTo  = 31
	opHFlex      = 12<<8 | 34
	opFlex       = 12<<8 | 35
	opHFlex1     = 12<<8 | 36
	opFlex1      = 12<<8 | 37
)

// maxSteps is the most numbers and operators a glyph may run to.
const maxSteps = 1 << 17

// exec runs the program t, and reports whether the glyph is finished.
func (in *interpreter) exec(t table, depth int) (done bool, err error) {
	if depth > 10 {
		return false, errTooDeep
	}
	for i := 0; i < len(t); {
		if in.steps++; in.steps > maxSteps {
			return false, errProgram
		}
		b := t.u8(i)
		i++
		if b >= 32 || b == 28 {
			var v float32
			switch {
			case b == 28:
				v = float32(t.i16(i))
				i += 2
			case b <= 246:
				v = float32(b - 139)
			case b <= 250:
				v = float32((b-247)*256 + t.u8(i) + 108)
				i++
			case b <= 254:
				v = float32(-(b-251)*256 - t.u8(i) - 108)
				i++
			default:
				v = float32(int32(t.u32(i))) / (1 << 16)
				i += 4
			}
			if in.n == len(in.stack) {
				return false, errProgram
			}
			in.stack[in.n] = v
			in.n++
			continue
		}
		if b == opEscape {
			b = opEscape<<8 | t.u8(i)
			i++
		}
		switch b {
		case opReturn:
			return false, nil
		case opEndChar:
			if in.n >= 4 && !in.accent.set {
				v := in.stack[in.n-4:]
				in.accent.set = true
				in.accent.at = Point{v[0], v[1]}
				in.accent.codes = [2]int{int(v[2]), int(v[3])}
			}
			return true, nil
		case opCallSubr, opCallGSubr:
			if in.n == 0 {
				return false, errProgram
			}
			in.n--
			subrs := in.local
			if b == opCallGSubr {
				subrs = in.global
			}
			// Numbers are biased so that the commonest take one byte.
			bias := 32768
			if subrs.n < 1240 {
				bias = 107
			} else if subrs.n < 33900 {
				bias = 1131
			}
			done, err := in.exec(subrs.at(int(in.stack[in.n])+bias), depth+1)
			if done || err != nil {
				return done, err
			}
			continue // the rest of the stack stays
		case opHStem, opVStem, opHStemHM, opVStemHM:
			in.stems += in.n / 2
		case opHintMask, opCntrMask:
			// Any numbers left are vertical stems. The mask follows, a bit
			// for each stem.
			in.stems += in.n / 2
			i += (in.stems + 7) / 8
		default:
			if !in.draw(b) {
				return false, errProgram
			}
		}
		in.n = 0
	}
	return false, nil
}

func (in *interpreter) move(dx, dy float32) {
	in.pen.X += dx
	in.pen.Y += dy
	in.out.add(Move, in.pen)
	in.open = true
}

func (in *interpreter) line(dx, dy float32) {
	in.pen.X += dx
	in.pen.Y += dy
	in.out.add(Line, in.pen)
}

func (in *interpreter) curve(dx1, dy1, dx2, dy2, dx3, dy3 float32) {
	a := Point{in.pen.X + dx1, in.pen.Y + dy1}
	b := Point{a.X + dx2, a.Y + dy2}
	in.pen = Point{b.X + dx3, b.Y + dy3}
	in.out.add(Cube, a, b, in.pen)
}

// draw runs an operator that draws, and reports whether it knows it and has
// what it needs.
func (in *interpreter) draw(op int) bool {
	s := in.stack[:in.n]
	switch op {
	case opRMoveTo, opHMoveTo, opVMoveTo:
		need := 1
		if op == opRMoveTo {
			need = 2
		}
		if len(s) < need {
			return false
		}
		s = s[len(s)-need:] // the first may follow the glyph's width
		switch op {
		case opHMoveTo:
			in.move(s[0], 0)
		case opVMoveTo:
			in.move(0, s[0])
		default:
			in.move(s[0], s[1])
		}
		return true
	}
	if !in.open {
		return false
	}
	curves := func(s []float32) {
		for ; len(s) >= 6; s = s[6:] {
			in.curve(s[0], s[1], s[2], s[3], s[4], s[5])
		}
	}
	lines := func(s []float32) {
		for ; len(s) >= 2; s = s[2:] {
			in.line(s[0], s[1])
		}
	}
	switch op {
	case opRLineTo:
		lines(s)
	case opHLineTo, opVLineTo:
		horizontal := op == opHLineTo
		for _, d := range s {
			if horizontal {
				in.line(d, 0)
			} else {
				in.line(0, d)
			}
			horizontal = !horizontal
		}
	case opRRCurveTo:
		curves(s)
	case opRCurveLine:
		if len(s) < 2 {
			return false
		}
		curves(s[:len(s)-2])
		lines(s[len(s)-2:])
	case opRLineCurve:
		if len(s) < 6 {
			return false
		}
		lines(s[:len(s)-6])
		curves(s[len(s)-6:])
	case opVVCurveTo: // starting and ending vertical
		dx := float32(0)
		if len(s)%4 == 1 {
			dx, s = s[0], s[1:]
		}
		for ; len(s) >= 4; s = s[4:] {
			in.curve(dx, s[0], s[1], s[2], 0, s[3])
			dx = 0
		}
	case opHHCurveTo:
		dy := float32(0)
		if len(s)%4 == 1 {
			dy, s = s[0], s[1:]
		}
		for ; len(s) >= 4; s = s[4:] {
			in.curve(s[0], dy, s[1], s[2], s[3], 0)
			dy = 0
		}
	case opHVCurveTo, opVHCurveTo: // starting one way and ending the other
		horizontal := op == opHVCurveTo
		for ; len(s) >= 4; s = s[4:] {
			last := float32(0)
			if len(s) == 5 {
				last = s[4]
			}
			if horizontal {
				in.curve(s[0], 0, s[1], s[2], last, s[3])
			} else {
				in.curve(0, s[0], s[1], s[2], s[3], last)
			}
			horizontal = !horizontal
		}
	case opHFlex:
		if len(s) < 7 {
			return false
		}
		in.curve(s[0], 0, s[1], s[2], s[3], 0)
		in.curve(s[4], 0, s[5], -s[2], s[6], 0)
	case opFlex:
		if len(s) < 12 {
			return false
		}
		curves(s[:12])
	case opHFlex1:
		if len(s) < 9 {
			return false
		}
		in.curve(s[0], s[1], s[2], s[3], s[4], 0)
		in.curve(s[5], 0, s[6], s[7], s[8], -(s[1] + s[3] + s[7]))
	case opFlex1:
		if len(s) < 11 {
			return false
		}
		dx := s[0] + s[2] + s[4] + s[6] + s[8]
		dy := s[1] + s[3] + s[5] + s[7] + s[9]
		in.curve(s[0], s[1], s[2], s[3], s[4], s[5])
		if abs(dx) > abs(dy) {
			in.curve(s[6], s[7], s[8], s[9], s[10], -dy)
		} else {
			in.curve(s[6], s[7], s[8], s[9], -dx, s[10])
		}
	default:
		return false
	}
	return true
}

func abs(v float32) float32 { return max(v, -v) }
