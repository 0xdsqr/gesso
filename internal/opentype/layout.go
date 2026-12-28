package opentype

import (
	"math/bits"
	"slices"
)

// ShapedGlyph is one glyph of a run of text on its way from characters to
// places on a line.
type ShapedGlyph struct {
	ID GlyphID
	// Cluster is the first of the characters the glyph stands for.
	Cluster int32
	// Mask has a bit for each set of features that applies to the glyph.
	Mask uint32
	// Syllable tells the syllables of some scripts apart. Zero is none.
	Syllable uint8
	// Joiner says whether the glyph shows nothing and what it does instead.
	Joiner Joiner
	// Class is what kind of glyph it is.
	Class Class
	// Formed is whether the glyph was made out of several others, and Changed
	// whether it was put in place of another at all.
	Formed, Changed bool
	// Kind and Place are for whoever makes the run. Glyphs keep them when
	// they are replaced.
	Kind, Place uint8

	// Advance is how far the glyph moves the pen, and X and Y how far from
	// the pen it is drawn, in the font's units.
	Advance, X, Y int32

	markClass uint8
	// A ligature and the marks on it share a number. A ligature has how many
	// parts it was made of, and a mark which one it goes on, counted from 1.
	lig         uint16
	parts, part uint8
	attach      int32 // the glyph it is placed against, counted from itself
	attachKind  uint8
}

// Joiner is what a character that shows nothing does to those around it.
type Joiner uint8

const (
	// Visible is an ordinary character.
	Visible Joiner = iota
	// Hidden is one that lookups pass over.
	Hidden
	// NonJoiner is one that keeps its neighbours from becoming a ligature.
	NonJoiner
)

// Class is a kind of glyph.
type Class uint8

// The classes, numbered as in the GDEF table.
const (
	NoClass Class = iota
	Base
	Ligature
	Mark
	Component
)

const (
	attachMark = iota + 1
	attachCursive
)

// Run is a run of glyphs in the order of the text.
type Run struct {
	Glyphs []ShapedGlyph
	// RightToLeft is whether the run is drawn from its last glyph to its
	// first.
	RightToLeft bool

	ligs uint16
	work int // how much more may be done, so that damaged fonts end
	most int // how many glyphs there may be

	pen          []int32 // for Finish: how far the glyphs before each one go
	markAt, base int     // the last mark that baseOf looked for, and its answer
}

// Feature is a set of a font's substitutions or adjustments.
type Feature struct {
	Tag  string
	Mask uint32 // which glyphs it applies to
	// Exact is whether joiners are matched as glyphs instead of passed over.
	Exact bool
	// Syllable is whether what is matched may not leave a syllable.
	Syllable bool
}

// Plan is what a font does to text of one script.
type Plan struct {
	f          *Font
	stages     [][]lookup
	positions  []lookup
	kerns      bool  // GPOS has pair adjustments
	marks      bool  // GPOS places marks
	subs, poss table // the lookup lists
	filters    []table
}

type lookup struct {
	kind   int
	flags  int
	filter int // the set of marks to look at, or -1
	mask   uint32
	exact  bool
	bound  bool // to a syllable
	subs   []table
	first  [4]uint64 // the remainders by 256 of the glyphs it can start at
}

// Lookup flags.
const (
	flagRightToLeft  = 1
	flagSkipBases    = 2
	flagSkipLigs     = 4
	flagSkipMarks    = 8
	flagFilter       = 16
	flagMarkClass    = 0xFF00
	kindSubExtension = 7
	kindPosExtension = 9
)

// scriptTable returns the first of the scripts that the table has, or its
// default one.
func scriptTable(t table, tags []string) table {
	if len(t) == 0 {
		return nil
	}
	scripts := t.from(t.u16(4))
	for _, tags := range [2][]string{tags, {"DFLT", "dflt", "latn"}} {
		for _, tag := range tags {
			for i := range scripts.count(scripts.u16(0), 2, 6) {
				rec := scripts.from(2 + 6*i)
				if string(rec.slice(0, 4)) == tag {
					return scripts.from(rec.u16(4))
				}
			}
		}
	}
	return nil
}

// NewPlan returns what the font does with text in the first of the scripts
// that it knows, or else in any. Substitutions are done in stages, one after
// the other, and adjustments all at once.
func (f *Font) NewPlan(scripts []string, stages [][]Feature, positions []Feature) *Plan {
	p := &Plan{f: f}
	gsub, gpos, gdef := table(f.Table("GSUB")), table(f.Table("GPOS")), table(f.Table("GDEF"))
	if gsub != nil {
		p.subs = gsub.from(gsub.u16(8))
		script := scriptTable(gsub, scripts)
		for i, st := range stages {
			p.stages = append(p.stages, collect(gsub, p.subs, script, st, kindSubExtension, i == 0))
		}
	}
	if gpos != nil {
		p.poss = gpos.from(gpos.u16(8))
		p.positions = collect(gpos, p.poss, scriptTable(gpos, scripts), positions, kindPosExtension, true)
	}
	for _, l := range p.positions {
		p.kerns = p.kerns || l.kind == 2
		p.marks = p.marks || l.kind >= 4 && l.kind <= 6
	}
	if gdef.u32(0) >= 0x00010002 {
		sets := gdef.from(gdef.u16(12))
		if gdef.u16(12) != 0 {
			for i := range sets.count(sets.u16(2), 4, 4) {
				p.filters = append(p.filters, sets.from(sets.u32(4+4*i)))
			}
		}
	}
	return p
}

// collect returns the lookups of the features, in the order of the font's
// list. The script's required feature is added if required is true.
func collect(t, list, script table, want []Feature, extension int, required bool) []lookup {
	if len(script) == 0 {
		return nil
	}
	lang := script.from(script.u16(0))
	if script.u16(0) == 0 {
		return nil
	}
	features := t.from(t.u16(6))
	picked := map[int]Feature{}
	add := func(i int, w Feature) {
		feature := features.from(features.u16(2 + 6*i + 4))
		for j := range feature.count(feature.u16(2), 4, 2) {
			if len(picked) >= maxSubtables {
				return
			}
			n := feature.u16(4 + 2*j)
			had, ok := picked[n]
			if ok {
				w.Mask |= had.Mask
			}
			picked[n] = w
		}
	}
	n := features.count(features.u16(0), 2, 6)
	if r := lang.u16(2); required && r < n {
		add(r, Feature{Mask: ^uint32(0)})
	}
	for i := range lang.count(lang.u16(4), 6, 2) {
		k := lang.u16(6 + 2*i)
		if k >= n {
			continue
		}
		tag := string(features.slice(2+6*k, 4))
		for _, w := range want {
			if w.Tag == tag {
				add(k, w)
			}
		}
	}
	order := make([]int, 0, len(picked))
	for i := range picked {
		order = append(order, i)
	}
	slices.Sort(order)
	var out []lookup
	left, work := maxSubtables, maxStarts
	for _, i := range order {
		l, ok := readLookup(list, i, extension, left)
		if !ok {
			continue
		}
		left -= len(l.subs)
		w := picked[i]
		l.mask, l.exact, l.bound = w.Mask, w.Exact, w.Syllable
		for _, s := range l.subs {
			l.starts(s, extension, &work)
		}
		out = append(out, l)
	}
	return out
}

// maxStarts is how many glyphs and ranges of them are read to find out where
// the lookups of a feature list can start. The subtables of a damaged font can
// all share one long table of them.
const maxStarts = 1 << 20

var anyGlyph = [4]uint64{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}

// readLookup reads the lookup at i, unless it has more than most subtables.
func readLookup(list table, i, extension, most int) (l lookup, ok bool) {
	if i >= list.u16(0) {
		return l, false
	}
	t := list.from(list.u16(2 + 2*i))
	l.kind, l.flags, l.filter = t.u16(0), t.u16(2), -1
	n := t.count(t.u16(4), 6, 2)
	if n > most {
		return l, false
	}
	if l.flags&flagFilter != 0 {
		l.filter = t.u16(6 + 2*n)
	}
	kind := l.kind
	for j := range n {
		s := t.from(t.u16(6 + 2*j))
		if kind == extension {
			if j == 0 {
				l.kind = s.u16(2)
			}
			s = s.from(s.u32(4))
		}
		l.subs = append(l.subs, s)
	}
	return l, l.kind != extension && len(l.subs) > 0
}

// starts notes the glyphs that the subtable can start at, or that it may be
// any of them once work has run out.
func (l *lookup) starts(s table, extension int, work *int) {
	if l.first == anyGlyph {
		return
	}
	at := 2
	context := 5
	if extension == kindPosExtension {
		context = 7
	}
	if s.u16(0) == 3 {
		switch l.kind {
		case context:
			at = 6
		case context + 1:
			back := s.u16(2)
			at = 4 + 2*back + 2
		}
	}
	cov := s.from(s.u16(at))
	set := func(lo, hi int) {
		if *work -= max(hi-lo, 0) + 1; *work < 0 || hi-lo >= 255 {
			l.first = anyGlyph
			return
		}
		for g := lo; g <= hi; g++ {
			l.first[g>>6&3] |= 1 << (g & 63)
		}
	}
	switch cov.u16(0) {
	case 1:
		for i := range cov.count(cov.u16(2), 4, 2) {
			if l.first == anyGlyph {
				return
			}
			g := cov.u16(4 + 2*i)
			set(g, g)
		}
	case 2:
		for i := range cov.count(cov.u16(2), 4, 6) {
			if l.first == anyGlyph {
				return
			}
			set(cov.u16(4+6*i), cov.u16(6+6*i))
		}
	}
}

func (l *lookup) mayStart(g GlyphID) bool { return l.first[g>>6&3]&(1<<(g&63)) != 0 }

// Alone reports whether a substitution could change the glyph whatever is
// next to it.
func (p *Plan) Alone(g GlyphID) bool {
	return p.reacts(g, func(l *lookup, q *rule) bool {
		return q == nil && l.kind != 4 || q != nil && q.nBack == 0 && q.nIn <= 1 && q.nLook == 0
	})
}

// Reacts reports whether a substitution could change either glyph because b
// comes right after a. It looks no further than the two of them, so there may
// be nothing after all. If no two neighbours react, and no glyph is changed
// alone, there is nothing to substitute.
func (p *Plan) Reacts(a, b GlyphID) bool {
	after, before := ShapedGlyph{ID: b}, ShapedGlyph{ID: a}
	return p.reacts(a, func(l *lookup, q *rule) bool {
		switch {
		case l.flags&(flagSkipBases|flagSkipLigs) != 0:
			return true
		case q == nil && l.kind != 4:
			return false
		case q == nil:
			for _, s := range l.subs {
				index := coverage(s.from(s.u16(2)), int(a))
				if index < 0 || index >= s.u16(4) {
					continue
				}
				set := s.from(s.u16(6 + 2*index))
				for i := range set.count(set.u16(0), 2, 2) {
					if lig := set.from(set.u16(2 + 2*i)); lig.u16(2) == 1 || lig.u16(4) == int(b) {
						return true
					}
				}
			}
			return false
		case q.nIn > 1:
			at := 0
			if q.form == 3 {
				at = 2
			}
			return q.accepts(q.ins, q.in.u16(at), &after)
		}
		return q.nLook > 0 && q.accepts(q.looks, q.look.u16(0), &after)
	}) || p.reacts(b, func(_ *lookup, q *rule) bool {
		return q != nil && q.nIn <= 1 && q.nLook == 0 && q.nBack > 0 && q.accepts(q.backs, q.back.u16(0), &before)
	})
}

// reacts reports whether ok is true of a lookup that starts at the glyph. For
// lookups with rules it is asked about each one.
func (p *Plan) reacts(g GlyphID, ok func(l *lookup, q *rule) bool) bool {
	for _, st := range p.stages {
		for i := range st {
			l := &st[i]
			if !l.mayStart(g) || !l.covers(int(g)) {
				continue
			}
			switch l.kind {
			case 5, 6:
				for _, s := range l.subs {
					c := contexts(s, l.kind == 6, int(g))
					for q, more := c.next(); more; q, more = c.next() {
						if ok(l, &q) {
							return true
						}
					}
				}
			case 8: // matches backwards, and is not worth looking into
				return true
			default:
				if ok(l, nil) {
					return true
				}
			}
		}
	}
	return false
}

// Adjusts reports whether the font moves glyphs other than by kerning pairs
// and placing marks, beginning at the glyph.
func (p *Plan) Adjusts(g GlyphID) bool {
	for i := range p.positions {
		if l := &p.positions[i]; (l.kind == 1 || l.kind == 3 || l.kind >= 7) && l.mayStart(g) {
			return true
		}
	}
	return false
}

func (l *lookup) covers(g int) bool {
	for _, s := range l.subs {
		if (l.kind == 5 || l.kind == 6) && s.u16(0) == 3 {
			return true
		}
		if coverage(s.from(s.u16(2)), g) >= 0 {
			return true
		}
	}
	return false
}

// PlacesMarks reports whether the font says where marks go.
func (p *Plan) PlacesMarks() bool { return p.marks }

// Would reports whether the stage would change the glyphs, which are taken to
// follow each other, starting at the first and using them all.
func (p *Plan) Would(stage int, glyphs ...GlyphID) bool {
	if stage >= len(p.stages) || len(glyphs) == 0 {
		return false
	}
	for i := range p.stages[stage] {
		l := &p.stages[stage][i]
		if !l.mayStart(glyphs[0]) {
			continue
		}
		for _, s := range l.subs {
			if p.would(l.kind, s, glyphs) {
				return true
			}
		}
	}
	return false
}

func (p *Plan) would(kind int, s table, glyphs []GlyphID) bool {
	switch kind {
	case 1, 2, 3:
		return len(glyphs) == 1 && coverage(s.from(s.u16(2)), int(glyphs[0])) >= 0
	case 4:
		index := coverage(s.from(s.u16(2)), int(glyphs[0]))
		if index < 0 {
			return false
		}
		set := s.from(s.u16(6 + 2*index))
	next:
		for i := range set.count(set.u16(0), 2, 2) {
			lig := set.from(set.u16(2 + 2*i))
			if lig.u16(2) != len(glyphs) {
				continue
			}
			for k := 1; k < len(glyphs); k++ {
				if lig.u16(4+2*(k-1)) != int(glyphs[k]) {
					continue next
				}
			}
			return true
		}
	case 5, 6:
		r := Run{work: 1 << 12, most: len(glyphs)}
		for _, g := range glyphs {
			r.Glyphs = append(r.Glyphs, ShapedGlyph{ID: g, Mask: ^uint32(0)})
		}
		c := contexts(s, kind == 6, int(glyphs[0]))
		for {
			q, ok := c.next()
			if !ok {
				return false
			}
			if q.nIn == len(glyphs) && q.nBack == 0 && q.nLook == 0 {
				if _, _, ok := p.matches(&r, &lookup{filter: -1, mask: ^uint32(0)}, &q, 0); ok {
					return true
				}
			}
		}
	}
	return false
}

// Start gets the run ready for a plan: it sets what the glyphs' kinds are.
func (p *Plan) Start(r *Run) {
	r.ligs = 0
	r.work = 1<<14 + 256*len(r.Glyphs)
	r.most = 1<<10 + 32*len(r.Glyphs)
	for i := range r.Glyphs {
		p.classify(&r.Glyphs[i])
	}
}

// classify looks the glyph's kind up. A font that does not say leaves what
// was known of the character.
func (p *Plan) classify(g *ShapedGlyph) {
	if len(p.f.classes) > 0 {
		g.Class = Class(min(class(p.f.classes, int(g.ID)), 4))
	}
	g.markClass = uint8(class(p.f.markClasses, int(g.ID)))
}

// Substitute does one stage of the substitutions.
func (p *Plan) Substitute(r *Run, stage int) {
	if stage >= len(p.stages) {
		return
	}
	for k := range p.stages[stage] {
		l := &p.stages[stage][k]
		if l.kind == 8 { // the one kind that goes backwards
			for i := len(r.Glyphs) - 1; i >= 0; i-- {
				if g := &r.Glyphs[i]; g.Mask&l.mask != 0 && l.mayStart(g.ID) && !p.skips(l, g) {
					p.substitute(r, l, i, 0)
				}
			}
			continue
		}
		for i := 0; i < len(r.Glyphs); {
			g := &r.Glyphs[i]
			if g.Mask&l.mask != 0 && l.mayStart(g.ID) && !p.skips(l, g) {
				if next, ok := p.substitute(r, l, i, 0); ok {
					i = max(next, i+1)
					continue
				}
			}
			i++
		}
	}
}

// skips reports whether the lookup is to act as if the glyph were not there.
func (p *Plan) skips(l *lookup, g *ShapedGlyph) bool {
	switch g.Class {
	case Base:
		return l.flags&flagSkipBases != 0
	case Ligature:
		return l.flags&flagSkipLigs != 0
	case Mark:
		if l.flags&flagSkipMarks != 0 {
			return true
		}
		if l.filter >= 0 {
			return l.filter >= len(p.filters) || coverage(p.filters[l.filter], int(g.ID)) < 0
		}
		if m := l.flags & flagMarkClass; m != 0 {
			return int(g.markClass) != m>>8
		}
	}
	return false
}

// find looks for a glyph that ok accepts, from i on in the given direction,
// passing over those the lookup skips and, unless it is exact, those that
// show nothing. Around the glyphs to change, rather than among them, those
// that keep letters apart are passed over too. It returns -1 if the first
// glyph it cannot pass over is not accepted.
func (p *Plan) find(r *Run, l *lookup, i, step int, syllable uint8, around bool, ok func(g *ShapedGlyph) bool) int {
	for ; i >= 0 && i < len(r.Glyphs); i += step {
		g := &r.Glyphs[i]
		if r.work--; r.work < 0 {
			return -1
		}
		if l.bound && g.Syllable != syllable {
			return -1
		}
		if p.skips(l, g) {
			continue
		}
		if (around || g.Mask&l.mask != 0) && ok(g) {
			return i
		}
		if g.Joiner == Hidden && !g.Changed && (!l.exact || around) || g.Joiner == NonJoiner && around && !g.Changed {
			continue
		}
		return -1
	}
	return -1
}

const maxDepth = 6

// substitute applies the lookup at glyph i, and returns where to go on.
func (p *Plan) substitute(r *Run, l *lookup, i, depth int) (next int, ok bool) {
	for _, s := range l.subs {
		if r.work--; r.work < 0 {
			return 0, false
		}
		g := &r.Glyphs[i]
		if l.kind == 5 || l.kind == 6 {
			if next, ok := p.context(r, l, s, i, depth, true); ok {
				return next, true
			}
			continue
		}
		index := coverage(s.from(s.u16(2)), int(g.ID))
		if index < 0 {
			continue
		}
		switch l.kind {
		case 1:
			id := 0
			if s.u16(0) == 1 {
				id = (int(g.ID) + s.u16(4)) & 0xFFFF
			} else if index < s.u16(4) {
				id = s.u16(6 + 2*index)
			} else {
				continue
			}
			p.replace(g, id)
			return i + 1, true
		case 2:
			if index >= s.u16(4) {
				continue
			}
			seq := s.from(s.u16(6 + 2*index))
			n := seq.count(seq.u16(0), 2, 2)
			if n == 0 {
				r.Glyphs = slices.Delete(r.Glyphs, i, i+1)
				return i, true
			}
			if len(r.Glyphs)+n > r.most {
				continue
			}
			if n > 1 {
				one := *g
				if one.parts > 0 {
					one.lig, one.parts = 0, 0
				}
				more := make([]ShapedGlyph, n-1)
				for k := range more {
					more[k] = one
				}
				r.Glyphs = slices.Insert(r.Glyphs, i+1, more...)
			}
			for k := range n {
				p.replace(&r.Glyphs[i+k], seq.u16(2+2*k))
			}
			return i + n, true
		case 3:
			if index >= s.u16(4) {
				continue
			}
			set := s.from(s.u16(6 + 2*index))
			if set.u16(0) == 0 {
				continue
			}
			p.replace(g, set.u16(2))
			return i + 1, true
		case 4:
			if index < s.u16(4) && p.ligate(r, l, s.from(s.u16(6+2*index)), i) {
				return i + 1, true
			}
		case 8:
			if p.reverse(r, l, s, i, index) {
				return i + 1, true
			}
		}
	}
	return 0, false
}

func (p *Plan) replace(g *ShapedGlyph, id int) {
	g.ID = GlyphID(id)
	g.Changed = true
	p.classify(g)
}

// ligate puts the first ligature of the set that fits in place of the glyphs
// from i on.
func (p *Plan) ligate(r *Run, l *lookup, set table, i int) bool {
	var place [32]int
next:
	for k := range set.count(set.u16(0), 2, 2) {
		lig := set.from(set.u16(2 + 2*k))
		n := lig.u16(2)
		if n == 0 || n > len(place) {
			continue
		}
		place[0] = i
		first := &r.Glyphs[i]
		marks := first.Class == Mark
		for c := 1; c < n; c++ {
			want := GlyphID(lig.u16(4 + 2*(c-1)))
			at := p.find(r, l, place[c-1]+1, 1, first.Syllable, false, func(g *ShapedGlyph) bool { return g.ID == want })
			if at < 0 {
				continue next
			}
			g := &r.Glyphs[at]
			// Marks on different parts of one ligature stay apart.
			if g.Class == Mark && first.Class == Mark && (g.lig != first.lig || g.part != first.part) && g.part != 0 {
				continue next
			}
			marks = marks && g.Class == Mark
			place[c] = at
		}
		p.makeLigature(r, place[:n], lig.u16(0), marks)
		return true
	}
	return false
}

func (p *Plan) makeLigature(r *Run, place []int, id int, marks bool) {
	i, last := place[0], place[len(place)-1]
	cluster := r.Glyphs[i].Cluster
	for k := i; k <= last; k++ {
		cluster = min(cluster, r.Glyphs[k].Cluster)
	}
	parts, old := 0, r.Glyphs[i].lig
	if !marks {
		r.ligs++
	}
	n := 0 // of the parts so far
	oldParts, was := 0, uint16(0)
	w := i
	for k := i; k <= last; k++ {
		g := &r.Glyphs[k]
		if n < len(place) && place[n] == k {
			oldParts = 1
			if g.parts > 0 {
				oldParts = int(g.parts)
			}
			was = g.lig
			parts += oldParts
			n++
			if n == 1 {
				w++
			}
			continue // all but the first go
		}
		if !marks && g.Class == Mark {
			// It goes on the part before it, or the one it was on already.
			on := parts
			if g.lig == was && was != 0 && g.part > 0 {
				on = parts - oldParts + min(int(g.part), oldParts)
			}
			g.lig, g.part = r.ligs, uint8(min(on, 255))
		}
		g.Cluster = cluster
		r.Glyphs[w] = *g
		w++
	}
	r.Glyphs = slices.Delete(r.Glyphs, w, last+1)
	if !marks {
		// Marks after the last part go on it.
		for k := w; k < len(r.Glyphs) && r.Glyphs[k].Class == Mark; k++ {
			g := &r.Glyphs[k]
			if was == 0 || g.lig != was || g.part == 0 {
				break
			}
			g.lig, g.part = r.ligs, uint8(min(parts-oldParts+min(int(g.part), oldParts), 255))
		}
	}
	g := &r.Glyphs[i]
	g.Cluster = cluster
	p.replace(g, id)
	g.Formed = true
	if marks {
		g.lig = old
		return
	}
	if len(p.f.classes) == 0 {
		g.Class = Ligature
	}
	g.lig, g.part, g.parts = r.ligs, 0, uint8(min(parts, 255))
}

// reverse does a substitution of a single glyph by what is around it.
func (p *Plan) reverse(r *Run, l *lookup, s table, i, index int) bool {
	nBack := s.u16(4)
	back := s.from(6)
	nLook := back.u16(2 * nBack)
	look := back.from(2*nBack + 2)
	out := look.from(2 * nLook)
	if index >= out.u16(0) {
		return false
	}
	at, syllable := i, r.Glyphs[i].Syllable
	for k := range nBack {
		cov := s.from(back.u16(2 * k))
		if at = p.find(r, l, at-1, -1, syllable, true, func(g *ShapedGlyph) bool { return coverage(cov, int(g.ID)) >= 0 }); at < 0 {
			return false
		}
	}
	at = i
	for k := range nLook {
		cov := s.from(look.u16(2 * k))
		if at = p.find(r, l, at+1, 1, syllable, true, func(g *ShapedGlyph) bool { return coverage(cov, int(g.ID)) >= 0 }); at < 0 {
			return false
		}
	}
	p.replace(&r.Glyphs[i], out.u16(2+2*index))
	return true
}

// rule is a sequence of glyphs with what goes before and after it, and the
// lookups to apply to it.
type rule struct {
	form              int // 1 for glyphs, 2 for classes, 3 for coverage tables
	base              table
	back, in, look    table // the last without its first glyph in forms 1 and 2
	nBack, nIn, nLook int
	backs, ins, looks table // the classes
	actions           table
	nActions          int
}

// ruleList goes through the rules that may apply to a glyph.
type ruleList struct {
	r     rule
	set   table
	chain bool
	i, n  int
}

// contexts returns the rules of the subtable for glyph g.
func contexts(s table, chain bool, g int) (c ruleList) {
	c.chain = chain
	c.r.form, c.r.base = s.u16(0), s
	if c.r.form == 3 {
		c.n = 1
		t := s.from(2)
		if chain {
			c.r.nBack, c.r.back = t.u16(0), t.from(2)
			t = c.r.back.from(2 * c.r.nBack)
			c.r.nIn, c.r.in = t.u16(0), t.from(2)
			t = c.r.in.from(2 * c.r.nIn)
			c.r.nLook, c.r.look = t.u16(0), t.from(2)
			t = c.r.look.from(2 * c.r.nLook)
			c.r.nActions, c.r.actions = t.u16(0), t.from(2)
		} else {
			c.r.nIn, c.r.nActions = t.u16(0), t.u16(2)
			c.r.in = t.from(4)
			c.r.actions = c.r.in.from(2 * c.r.nIn)
		}
		if c.r.nIn == 0 || coverage(s.from(c.r.in.u16(0)), g) < 0 {
			c.n = 0
		}
		return c
	}
	index := coverage(s.from(s.u16(2)), g)
	if index < 0 {
		return c
	}
	sets := s.from(4)
	switch {
	case c.r.form == 2 && chain:
		c.r.backs, c.r.ins, c.r.looks = s.from(s.u16(4)), s.from(s.u16(6)), s.from(s.u16(8))
		sets = s.from(10)
	case c.r.form == 2:
		c.r.ins = s.from(s.u16(4))
		sets = s.from(6)
	case c.r.form != 1:
		return c
	}
	if c.r.form == 2 {
		index = class(c.r.ins, g)
	}
	if at := sets.u16(2 + 2*index); index < sets.u16(0) && at != 0 {
		c.set = s.from(at)
		c.n = c.set.count(c.set.u16(0), 2, 2)
	}
	return c
}

func (c *ruleList) next() (rule, bool) {
	if c.i >= c.n {
		return rule{}, false
	}
	c.i++
	r := c.r
	if r.form == 3 {
		return r, true
	}
	t := c.set.from(c.set.u16(2 * c.i))
	if c.chain {
		r.nBack, r.back = t.u16(0), t.from(2)
		t = r.back.from(2 * r.nBack)
		r.nIn, r.in = t.u16(0), t.from(2)
		t = r.in.from(2 * max(r.nIn-1, 0))
		r.nLook, r.look = t.u16(0), t.from(2)
		t = r.look.from(2 * r.nLook)
		r.nActions, r.actions = t.u16(0), t.from(2)
	} else {
		r.nIn, r.nActions = t.u16(0), t.u16(2)
		r.in = t.from(4)
		r.actions = r.in.from(2 * max(r.nIn-1, 0))
	}
	return r, true
}

// accepts reports whether the glyph is what the rule wants, which is a glyph,
// a class or where to find a coverage table.
func (q *rule) accepts(classes table, want int, g *ShapedGlyph) bool {
	switch q.form {
	case 1:
		return int(g.ID) == want
	case 2:
		return class(classes, int(g.ID)) == want
	}
	return coverage(q.base.from(want), int(g.ID)) >= 0
}

const maxContext = 64

// matches reports whether the rule fits at glyph i, and returns where the
// glyphs it is about are.
func (p *Plan) matches(r *Run, l *lookup, q *rule, i int) (place [maxContext]int, n int, ok bool) {
	if q.nIn == 0 || q.nIn > maxContext {
		return place, 0, false
	}
	syllable := r.Glyphs[i].Syllable
	place[0] = i
	skip := 1 // form 3 lists the first glyph, which contexts looked at
	if q.form == 3 {
		skip = 0
	}
	at := i
	for k := 1; k < q.nIn; k++ {
		want := q.in.u16(2 * (k - skip))
		if at = p.find(r, l, at+1, 1, syllable, false, func(g *ShapedGlyph) bool { return q.accepts(q.ins, want, g) }); at < 0 {
			return place, 0, false
		}
		place[k] = at
	}
	for k := range q.nLook {
		want := q.look.u16(2 * k)
		if at = p.find(r, l, at+1, 1, syllable, true, func(g *ShapedGlyph) bool { return q.accepts(q.looks, want, g) }); at < 0 {
			return place, 0, false
		}
	}
	at = i
	for k := range q.nBack {
		want := q.back.u16(2 * k)
		if at = p.find(r, l, at-1, -1, syllable, true, func(g *ShapedGlyph) bool { return q.accepts(q.backs, want, g) }); at < 0 {
			return place, 0, false
		}
	}
	return place, q.nIn, true
}

// context applies the first rule that fits at glyph i.
func (p *Plan) context(r *Run, l *lookup, s table, i, depth int, subs bool) (next int, ok bool) {
	c := contexts(s, l.kind == 6 && subs || l.kind == 8 && !subs, int(r.Glyphs[i].ID))
	for {
		q, more := c.next()
		if !more {
			return 0, false
		}
		if r.work--; r.work < 0 {
			return 0, false
		}
		place, n, ok := p.matches(r, l, &q, i)
		if !ok {
			continue
		}
		end := place[n-1] + 1
		if depth >= maxDepth {
			return end, true
		}
		for k := range q.actions.count(q.nActions, 0, 4) {
			at := q.actions.u16(4 * k)
			if at >= n || place[at] >= len(r.Glyphs) {
				continue
			}
			if r.work -= 16; r.work < 0 { // reading a lookup takes a while
				break
			}
			list, extension := p.subs, kindSubExtension
			if !subs {
				list, extension = p.poss, kindPosExtension
			}
			nested, ok := readLookup(list, q.actions.u16(4*k+2), extension, maxSubtables)
			if !ok {
				continue
			}
			nested.mask, nested.exact, nested.bound = ^uint32(0), l.exact, l.bound
			before := len(r.Glyphs)
			if !subs {
				p.position(r, &nested, place[at], depth+1)
				continue
			}
			if nested.kind == 8 || p.skips(&nested, &r.Glyphs[place[at]]) {
				continue
			}
			if _, ok := p.substitute(r, &nested, place[at], depth+1); !ok {
				continue
			}
			// Keep the places right when there are more or fewer glyphs.
			change := len(r.Glyphs) - before
			if change == 0 {
				continue
			}
			end = max(end+change, place[at])
			if change < 0 {
				gone := min(-change, n-at-1)
				copy(place[at+1:], place[at+1+gone:n])
				n -= gone
				for j := at + 1; j < n; j++ {
					place[j] += change
				}
				continue
			}
			add := min(change, maxContext-n)
			copy(place[at+1+add:], place[at+1:n])
			n += add
			for j := at + 1; j < n; j++ {
				if j <= at+add {
					place[j] = place[at] + j - at
				} else {
					place[j] += change
				}
			}
		}
		return min(end, len(r.Glyphs)), true
	}
}

// Position gives the glyphs their advances and offsets.
func (p *Plan) Position(r *Run) {
	r.markAt = -1
	for i := range r.Glyphs {
		g := &r.Glyphs[i]
		g.Advance, g.X, g.Y, g.attach = int32(p.f.Advance(g.ID)), 0, 0, 0
		if g.Joiner != Visible && !g.Changed {
			g.Advance = 0
		}
	}
	for k := range p.positions {
		l := &p.positions[k]
		for i := 0; i < len(r.Glyphs); {
			g := &r.Glyphs[i]
			if g.Mask&l.mask != 0 && l.mayStart(g.ID) && !p.skips(l, g) {
				if next, ok := p.position(r, l, i, 0); ok {
					i = max(next, i+1)
					continue
				}
			}
			i++
		}
	}
	if !p.kerns {
		prev := -1
		for i := range r.Glyphs {
			if g := &r.Glyphs[i]; g.Joiner == Visible && g.Class != Mark {
				if prev >= 0 {
					r.Glyphs[prev].Advance += int32(p.f.Kern(r.Glyphs[prev].ID, g.ID))
				}
				prev = i
			}
		}
	}
}

// Finish moves glyphs to what they are attached to. It comes after anything
// that changes advances.
func (p *Plan) Finish(r *Run) {
	r.pen = append(r.pen[:0], 0)
	pen := int32(0)
	for i := range r.Glyphs {
		pen += r.Glyphs[i].Advance
		r.pen = append(r.pen, pen)
	}
	for i := range r.Glyphs {
		r.settle(i, 0)
	}
}

func (r *Run) settle(i, depth int) {
	g := &r.Glyphs[i]
	at := i + int(g.attach)
	if g.attach == 0 || at < 0 || at >= len(r.Glyphs) {
		return
	}
	g.attach = 0
	if depth < 64 {
		r.settle(at, depth+1)
	}
	to := &r.Glyphs[at]
	g.Y += to.Y
	if g.attachKind == attachCursive {
		return
	}
	g.X += to.X
	// The pen is not where it was at the other glyph.
	if r.RightToLeft {
		g.X += r.pen[i+1] - r.pen[at+1]
	} else {
		g.X -= r.pen[i] - r.pen[at]
	}
}

// baseOf returns the last glyph before i that is not a mark, or -1. The marks
// of a letter ask one after the other, so it goes on from the last answer.
func (r *Run) baseOf(i int) int {
	j := i - 1
	for j >= 0 && (r.Glyphs[j].Class == Mark || r.Glyphs[j].Joiner != Visible) {
		if j == r.markAt {
			j = r.base
			break
		}
		j--
	}
	r.markAt, r.base = i, j
	return j
}

// value adjusts the glyph by a value record with the fields format has bits
// for.
func value(g *ShapedGlyph, format int, t table) {
	at := 0
	for bit := range 4 {
		if format&(1<<bit) == 0 {
			continue
		}
		v := int32(t.i16(at))
		at += 2
		switch bit {
		case 0:
			g.X += v
		case 1:
			g.Y += v
		case 2:
			g.Advance += v
		}
	}
}

func anchor(t table) (x, y int32) { return int32(t.i16(2)), int32(t.i16(4)) }

// position applies the lookup at glyph i, and returns where to go on.
func (p *Plan) position(r *Run, l *lookup, i, depth int) (next int, ok bool) {
	g := &r.Glyphs[i]
	for _, s := range l.subs {
		if r.work--; r.work < 0 {
			return 0, false
		}
		if l.kind == 7 || l.kind == 8 {
			if next, ok := p.context(r, l, s, i, depth, false); ok {
				return next, true
			}
			continue
		}
		index := coverage(s.from(s.u16(2)), int(g.ID))
		if index < 0 {
			continue
		}
		switch l.kind {
		case 1:
			format := s.u16(4)
			if s.u16(0) == 1 {
				value(g, format, s.from(6))
			} else if index < s.u16(6) {
				value(g, format, s.from(8+2*index*bits.OnesCount(uint(format))))
			}
			return i + 1, true
		case 2:
			any := func(*ShapedGlyph) bool { return true }
			j := p.find(r, l, i+1, 1, g.Syllable, true, any)
			for j >= 0 && r.Glyphs[j].Joiner != Visible {
				j = p.find(r, l, j+1, 1, g.Syllable, true, any)
			}
			if j < 0 {
				return 0, false
			}
			h := &r.Glyphs[j]
			rec, format1, format2, ok := pairRecord(s, index, int(g.ID), int(h.ID))
			if !ok {
				continue
			}
			value(g, format1, rec)
			if format2 != 0 {
				value(h, format2, rec.from(2*bits.OnesCount(uint(format1))))
				return j + 1, true
			}
			return j, true
		case 3:
			if p.cursive(r, l, s, i, index) {
				return i + 1, true
			}
		case 4, 5, 6:
			if p.attachMark(r, l, s, i, index) {
				return i + 1, true
			}
		}
	}
	return 0, false
}

// cursive joins the glyph at i to the one before it, exit to entry.
func (p *Plan) cursive(r *Run, l *lookup, s table, i, index int) bool {
	entry := s.u16(6 + 4*index)
	if entry == 0 || index >= s.u16(4) {
		return false
	}
	j := p.find(r, l, i-1, -1, r.Glyphs[i].Syllable, true, func(*ShapedGlyph) bool { return true })
	if j < 0 {
		return false
	}
	before := coverage(s.from(s.u16(2)), int(r.Glyphs[j].ID))
	if before < 0 || before >= s.u16(4) {
		return false
	}
	exit := s.u16(6 + 4*before + 2)
	if exit == 0 {
		return false
	}
	ex, ey := anchor(s.from(exit))
	nx, ny := anchor(s.from(entry))
	a, b := &r.Glyphs[j], &r.Glyphs[i]
	if r.RightToLeft {
		d := ex + a.X
		a.Advance -= d
		a.X -= d
		b.Advance = nx + b.X
	} else {
		a.Advance = ex + a.X
		d := nx + b.X
		b.Advance -= d
		b.X -= d
	}
	// One of the two stays on the line and the other goes up or down to it.
	child, parent, dy := i, j, ey-ny
	if l.flags&flagRightToLeft != 0 {
		child, parent, dy = j, i, ny-ey
	}
	c := &r.Glyphs[child]
	if q := &r.Glyphs[parent]; q.attach != 0 && q.attachKind == attachCursive && parent+int(q.attach) == child {
		q.attach = 0
	}
	c.attach, c.attachKind, c.Y = int32(parent-child), attachCursive, dy
	return true
}

// attachMark puts the mark at i on the glyph before it that it belongs to.
func (p *Plan) attachMark(r *Run, l *lookup, s table, i, index int) bool {
	g := &r.Glyphs[i]
	var j int
	if l.kind == 6 {
		j = p.find(r, l, i-1, -1, 0, true, func(*ShapedGlyph) bool { return true })
		if j < 0 || r.Glyphs[j].Class != Mark {
			return false
		}
		a, b := g, &r.Glyphs[j]
		// They must be on the same letter, or on the same part of it.
		if a.lig != b.lig || a.lig != 0 && a.part != b.part {
			if !(a.lig != 0 && a.part == 0 || b.lig != 0 && b.part == 0) {
				return false
			}
		}
	} else {
		if j = r.baseOf(i); j < 0 {
			return false
		}
	}
	base := &r.Glyphs[j]
	on := coverage(s.from(s.u16(4)), int(base.ID))
	classes := s.u16(6)
	marks, bases := s.from(s.u16(8)), s.from(s.u16(10))
	if on < 0 || on >= bases.u16(0) || index >= marks.u16(0) {
		return false
	}
	rec := marks.from(2 + 4*index)
	c := rec.u16(0)
	if c >= classes {
		return false
	}
	at := bases
	row := on
	if l.kind == 5 {
		at = bases.from(bases.u16(2 + 2*on))
		parts := at.u16(0)
		if parts == 0 {
			return false
		}
		row = parts - 1
		if g.lig == base.lig && g.lig != 0 && g.part > 0 {
			row = min(int(g.part), parts) - 1
		}
	}
	to := at.u16(2 + 2*(row*classes+c))
	if to == 0 {
		return false
	}
	bx, by := anchor(at.from(to))
	mx, my := anchor(marks.from(rec.u16(2)))
	g.X, g.Y = bx-mx, by-my
	g.attach, g.attachKind = int32(j-i), attachMark
	return true
}
