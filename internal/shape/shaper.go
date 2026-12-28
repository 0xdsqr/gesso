package shape

import (
	"slices"
	"sync"
	"unicode"

	"github.com/0xdsqr/gesso/internal/opentype"
)

// Shaper shapes text in one font. It is not safe for concurrent use.
type Shaper struct {
	font  *opentype.Font
	plans [len(scripts) + 1]*plan
	run   opentype.Run
	chars []char
}

// char is a character of the run and which one of the text it is.
type char struct {
	r     rune
	index int32
}

// plan is a font's plan for a script.
type plan struct {
	*opentype.Plan
	info   *scriptInfo
	stages int
	// The numbers of the stages of an Indic script's features.
	indic indicStages
}

// Bits of a glyph's mask.
const (
	maskAll uint32 = 1 << iota
	maskIsol
	maskFina
	maskMedi
	maskInit
	maskFin2
	maskFin3
	maskMed2
	maskReph
	maskPref
	maskBlwf
	maskAbvf
	maskHalf
	maskPstf
	maskStart
)

// NewShaper returns a shaper for the font.
func NewShaper(f *opentype.Font) *Shaper { return &Shaper{font: f} }

func all(tags ...string) (fs []opentype.Feature) {
	for _, t := range tags {
		fs = append(fs, opentype.Feature{Tag: t, Mask: maskAll})
	}
	return fs
}

func (s *Shaper) plan(script Script) *plan {
	if p := s.plans[script]; p != nil {
		return p
	}
	p := &plan{info: &scriptInfo{}}
	if script > 0 {
		p.info = &scripts[script-1]
	}
	var stages [][]opentype.Feature
	switch {
	case p.info.indic != nil:
		stages = p.indicStages()
	case p.info.joins:
		stages = [][]opentype.Feature{all("ccmp", "locl", "rvrn")}
		for _, f := range []opentype.Feature{
			{Tag: "isol", Mask: maskIsol},
			{Tag: "fina", Mask: maskFina},
			{Tag: "fin2", Mask: maskFin2},
			{Tag: "fin3", Mask: maskFin3},
			{Tag: "medi", Mask: maskMedi},
			{Tag: "med2", Mask: maskMed2},
			{Tag: "init", Mask: maskInit},
		} {
			stages = append(stages, []opentype.Feature{f})
		}
		stages = append(stages, all("rlig"), all("calt", "rclt", "liga", "clig", "mset"))
	default:
		stages = [][]opentype.Feature{all("rvrn"), all("ccmp", "locl", "rlig", "calt", "rclt", "liga", "clig")}
	}
	p.Plan = s.font.NewPlan(p.info.tags, stages, all("kern", "mark", "mkmk", "curs", "dist", "abvm", "blwm"))
	p.stages = len(stages)
	s.plans[script] = p
	return p
}

// Simple reports whether shaping does nothing to the character's glyph but
// kern it, unless it [Shaper.Reacts] with another, in text of the given script.
func (s *Shaper) Simple(script Script, r rune, g opentype.GlyphID) bool {
	p := s.plan(script)
	return p.info.indic == nil && !p.info.joins && script != thai && script != lao && !p.Alone(g) && !p.Adjusts(g) && !unicode.Is(unicode.M, r) && !Ignorable(r)
}

// Reacts reports whether shaping may change either glyph when b follows a.
func (s *Shaper) Reacts(script Script, a, b opentype.GlyphID) bool {
	return s.plan(script).Reacts(a, b)
}

// Ignorable reports whether the character shows nothing even in a font that
// does not have it.
func Ignorable(r rune) bool {
	switch {
	case r < 0xAD:
		return false
	case r == 0xAD, r == 0x34F, r == 0x61C, r == 0x115F, r == 0x1160, r == 0x17B4, r == 0x17B5, r >= 0x180B && r <= 0x180F,
		r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2060 && r <= 0x206F, r == 0x3164,
		r >= 0xFE00 && r <= 0xFE0F, r == 0xFEFF, r == 0xFFA0, r >= 0x1BCA0 && r <= 0x1BCA3, r >= 0x1D173 && r <= 0x1D17A, r >= 0xE0000 && r <= 0xE0FFF:
		return true
	}
	return false
}

// Shape returns the glyphs for the characters of rs from lo to hi, which are
// all of one script and direction, in the order of the text. What is around
// them only decides how letters at the ends join. The glyphs' clusters are
// places in rs. They are good until the next call.
func (s *Shaper) Shape(rs []rune, lo, hi int, script Script, rightToLeft bool) []opentype.ShapedGlyph {
	p := s.plan(script)
	s.chars = s.chars[:0]
	for i := lo; i < hi; i++ {
		s.chars = append(s.chars, char{rs[i], int32(i)})
	}
	s.normalize(p, script)
	r := &s.run
	r.RightToLeft = rightToLeft
	r.Glyphs = r.Glyphs[:0]
	for _, c := range s.chars {
		g := opentype.ShapedGlyph{Cluster: c.index, Mask: maskAll}
		ch := c.r
		if rightToLeft {
			if m := Mirror(ch); m != ch && s.font.Glyph(m) != 0 {
				ch = m
			}
		}
		g.ID = s.font.Glyph(ch)
		if Ignorable(c.r) && c.r != 0xAD {
			g.Joiner = opentype.Hidden
			if c.r == 0x200C {
				g.Joiner = opentype.NonJoiner
			}
		}
		if unicode.Is(unicode.Mn, c.r) {
			g.Class = opentype.Mark
		} else if g.Joiner == opentype.Visible {
			g.Class = opentype.Base
		}
		r.Glyphs = append(r.Glyphs, g)
	}
	p.Start(r)
	switch {
	case p.info.indic != nil:
		s.indic(p)
	case p.info.joins:
		s.join(rs)
		for i := range p.stages {
			p.Substitute(r, i)
		}
	default:
		for i := range p.stages {
			p.Substitute(r, i)
		}
	}
	p.Position(r)
	letter := -1
	for i := range r.Glyphs {
		g := &r.Glyphs[i]
		if g.Class != opentype.Mark {
			letter = i
		} else if p.info.indic == nil {
			if !p.PlacesMarks() && letter >= 0 {
				s.placeMark(r, i, letter)
			}
			g.Advance = 0
		}
	}
	p.Finish(r)
	return r.Glyphs
}

// placeMark puts the mark at i over the middle of its letter, for a font that
// does not say where it goes.
func (s *Shaper) placeMark(r *opentype.Run, i, letter int) {
	var o opentype.Outline
	if s.font.Load(&o, r.Glyphs[i].ID) != nil || len(o.Segments) == 0 {
		return
	}
	lo, hi := o.Bounds()
	base := r.Glyphs[letter].Advance
	x := base/2 - int32((lo.X+hi.X)/2)
	if !r.RightToLeft {
		x -= base // the pen is past the letter by now
	}
	r.Glyphs[i].X = x
}

var compositions struct {
	sync.Once
	of map[rune][2]rune // the two each is made of
}

func parts(r rune) (a, b rune, ok bool) {
	if r < 0xC0 {
		return 0, 0, false
	}
	const sBase, lBase, vBase, tBase, nV, nT, nS = 0xAC00, 0x1100, 0x1161, 0x11A7, 21, 28, 11172
	if i := r - sBase; i >= 0 && i < nS {
		if i%nT != 0 {
			return r - i%nT, tBase + i%nT, true
		}
		return lBase + i/(nV*nT), vBase + i%(nV*nT)/nT, true
	}
	compositions.Do(func() {
		compositions.of = make(map[rune][2]rune, len(pairs))
		for _, p := range pairs {
			compositions.of[rune(p>>1&(1<<21-1))] = [2]rune{rune(p >> 43), rune(p >> 22 & (1<<21 - 1))}
		}
	})
	d, ok := compositions.of[r]
	return d[0], d[1], ok
}

// compose returns the character that is the same as a and b after it, or 0.
func compose(a, b rune) rune {
	const sBase, lBase, vBase, tBase, nL, nV, nT, nS = 0xAC00, 0x1100, 0x1161, 0x11A7, 19, 21, 28, 11172
	if l, v := a-lBase, b-vBase; l >= 0 && l < nL && v >= 0 && v < nV {
		return sBase + (l*nV+v)*nT
	}
	if i, t := a-sBase, b-tBase; i >= 0 && i < nS && i%nT == 0 && t > 0 && t < nT {
		return a + t
	}
	key := uint64(a)<<43 | uint64(b)<<22
	i, _ := slices.BinarySearch(pairs[:], key)
	// Hebrew letters with a dot are not to be stored as one, but look best so.
	hebrew := a >= 0x5D0 && a <= 0xFB4F && b >= 0x5B9 && b <= 0x5C2
	if i < len(pairs) && pairs[i]>>22 == key>>22 && (pairs[i]&1 == 0 || hebrew) {
		return rune(pairs[i] >> 1 & (1<<21 - 1))
	}
	return 0
}

// order returns where a mark goes among the others on its letter. A few are
// drawn closer to the letter than Unicode's order of them says.
func order(r rune) uint8 {
	c := lookup(combiningRuns[:], r)
	switch {
	case c == 33: // shadda comes before the vowels
		return 27
	case c >= 27 && c < 33:
		return c + 1
	case r == 0x654 || r == 0x655 || r == 0x658 || r >= 0x6DC && r <= 0x6E8 && c != 0: // hamza before other marks
		return min(c, 26)
	}
	return c
}

// normalize picks the characters to look glyphs up for: letters with their
// marks in one if the font has that, and apart if it only has the parts.
func (s *Shaper) normalize(p *plan, script Script) {
	in := s.chars
	busy := false
	for _, c := range in {
		if c.r >= 0x300 || c.r >= 0xC0 && s.font.Glyph(c.r) == 0 {
			busy = true
			break
		}
	}
	if !busy {
		return
	}
	var out []char
	var split func(c char, depth int)
	split = func(c char, depth int) {
		if a, b, ok := parts(c.r); ok && depth < 4 {
			always := p.info.indic != nil && indicKind(c.r) == kindMatra
			if always || s.font.Glyph(c.r) == 0 && s.font.Glyph(b) != 0 {
				split(char{a, c.index}, depth+1)
				out = append(out, char{b, c.index})
				return
			}
		}
		if script == thai && c.r == 0xE33 || script == lao && c.r == 0xEB3 {
			// The ring of this vowel goes under the tone mark, if there is
			// one, which is written before.
			ring, tail := c.r+0x1A, c.r-1
			if s.font.Glyph(ring) != 0 {
				i := len(out)
				for i > 0 && lookup(combiningRuns[:], out[i-1].r) != 0 && lookup(combiningRuns[:], out[i-1].r) != 103 && lookup(combiningRuns[:], out[i-1].r) != 118 {
					i--
				}
				at := c.index
				if i < len(out) {
					at = out[i].index
				}
				out = slices.Insert(out, i, char{ring, at})
				out = append(out, char{tail, c.index})
				return
			}
		}
		out = append(out, c)
	}
	for _, c := range in {
		split(c, 0)
	}
	sortMarks(out)
	// Put letters and marks together.
	w, base := 0, -1
	last := uint8(0) // the order of the last mark that stayed apart
	for _, c := range out {
		o := lookup(combiningRuns[:], c.r)
		if base >= 0 && (w == base+1 || o != 0 && last < o) && (p.info.indic == nil || indicKind(out[base].r) != kindMatra) {
			if m := compose(out[base].r, c.r); m != 0 && s.font.Glyph(m) != 0 {
				out[base].r = m
				continue
			}
		}
		out[w] = c
		if o == 0 {
			base, last = w, 0
		} else {
			last = o
		}
		w++
	}
	s.chars = append(s.chars[:0], out[:w]...)
}

// sortMarks puts the marks of each letter in order. One that moves in front of
// others takes the lowest index of them, so that indexes still go up.
func sortMarks(cs []char) {
	for i := 0; i < len(cs); i++ {
		last := order(cs[i].r)
		if last == 0 {
			continue
		}
		start, sorted := i, true
		for i+1 < len(cs) {
			o := order(cs[i+1].r)
			if o == 0 {
				break
			}
			sorted = sorted && last <= o
			last = o
			i++
		}
		if sorted {
			continue
		}
		marks := cs[start : i+1]
		slices.SortStableFunc(marks, func(a, b char) int { return int(order(a.r)) - int(order(b.r)) })
		for j := len(marks) - 2; j >= 0; j-- {
			marks[j].index = min(marks[j].index, marks[j+1].index)
		}
	}
}

// Values of Joining_Type, in the order ucdgen numbers them.
const (
	jNone  uint8 = iota
	jRight       // joins what is before it only
	jDual
	jCausing
	jLeft
	jPassed
)

// join picks the form of each letter by whether its neighbours join to it.
func (s *Shaper) join(rs []rune) {
	at := func(i, step int) uint8 {
		for ; i >= 0 && i < len(rs); i += step {
			if t := lookup(joiningRuns[:], rs[i]); t != jPassed {
				return t
			}
		}
		return jNone
	}
	form := func(i int) uint32 {
		t := lookup(joiningRuns[:], rs[i])
		if t == jPassed {
			return 0
		}
		before, after := at(i-1, -1), at(i+1, 1)
		left := (t == jDual || t == jLeft || t == jCausing) && (after == jDual || after == jRight || after == jCausing)
		right := (t == jDual || t == jRight || t == jCausing) && (before == jDual || before == jLeft || before == jCausing)
		switch {
		case left && right:
			return maskMedi
		case left:
			return maskInit
		case right:
			if rs[i] == 0x710 { // the Syriac alaph has forms of its own
				return maskMed2
			}
			return maskFina
		case t == jNone:
			return maskIsol
		case rs[i] == 0x710 && before != jNone:
			if b := prevLetter(rs, i); b == 0x715 || b == 0x716 || b == 0x72A || b == 0x72F {
				return maskFin3
			}
			return maskFin2
		}
		return maskIsol
	}
	for i := range s.run.Glyphs {
		s.run.Glyphs[i].Mask |= form(int(s.run.Glyphs[i].Cluster))
	}
}

func prevLetter(rs []rune, i int) rune {
	for i--; i >= 0; i-- {
		if lookup(joiningRuns[:], rs[i]) != jPassed {
			return rs[i]
		}
	}
	return 0
}

// Covers reports whether the font has glyphs for the characters, which are a
// letter and what goes with it, whole or in parts.
func (s *Shaper) Covers(rs []rune, script Script) bool {
	s.chars = s.chars[:0]
	for i, r := range rs {
		s.chars = append(s.chars, char{r, int32(i)})
	}
	s.normalize(s.plan(script), script)
	for _, c := range s.chars {
		if s.font.Glyph(c.r) == 0 && !Ignorable(c.r) {
			return false
		}
	}
	return true
}

// ScriptOf returns the script of a character, or Latin for one that goes with
// any.
func ScriptOf(r rune) Script {
	if s := scriptOf(r, latin); s != 0 {
		return s
	}
	return latin
}
