package shape

import (
	"slices"

	"github.com/0xdsqr/gesso/internal/opentype"
)

// The scripts of India write what is spoken in one breath as one shape, in an
// order of its own: some vowels go before the consonants they are said after,
// and an r at the start goes on top at the end. This follows Microsoft's
// descriptions of how fonts for them expect to be used, such as
// https://learn.microsoft.com/typography/script-development/devanagari.

// What a character is in a syllable. The first ones are numbered as in
// ucdgen's list.
const (
	kindOther uint8 = iota
	kindConsonant
	kindVowel
	kindMatra // a vowel sign on a consonant
	kindNukta
	kindVirama
	kindBindu
	kindVisarga
	kindPlaceholder
	kindDead
	kindStacker
	kindRepha
	kindCantillation
	kindModifier
	kindAvagraha
	kindMedial
	kindGemination
	kindNumber
	kindJoiner
	kindNonJoiner
	kindRa // the consonant that can become a reph
)

// The places in a syllable, in the order that they are put in.
const (
	placeStart uint8 = iota
	placeReph
	preMatra
	preBase
	placeBase
	afterMain
	aboveBase
	beforeSub
	belowBase
	afterSub
	beforePost
	postBase
	afterPost
	placeSigns
)

// indicScript is what is particular to one of the scripts.
type indicScript struct {
	virama, ra         rune
	reph               uint8   // where a reph goes
	right, top, bottom uint8   // where vowel signs go, by the side they are on
	late               [2]rune // signs on the right that go after the ones below
	explicitReph       bool    // only with a joiner
	noReph             bool    // it has a character of its own
	belowAfter         bool    // consonants before the base are never below it
	whole              bool    // signs go before all of the consonants
}

type indicStages struct {
	reph, pref, blwf, pstf, basic, last int
}

func indicProps(r rune) uint8 {
	if r < 0x900 || r > 0xA8FF {
		return 0
	}
	return lookup(indicRuns[:], r)
}

func indicKind(r rune) uint8 {
	switch r {
	case 0x200C:
		return kindNonJoiner
	case 0x200D:
		return kindJoiner
	case 0x25CC, 0xA0, 0xD7, 0x2010, 0x2011, 0x2012, 0x2013, 0x2014:
		return kindPlaceholder
	}
	return indicProps(r) & 31
}

func consonant(k uint8) bool {
	return k == kindConsonant || k == kindRa || k == kindVowel || k == kindPlaceholder || k == kindDead || k == kindStacker
}

func (p *plan) indicStages() (out [][]opentype.Feature) {
	stage := func(mask uint32, tags ...string) int {
		var fs []opentype.Feature
		for _, t := range tags {
			fs = append(fs, opentype.Feature{Tag: t, Mask: mask, Exact: true, Syllable: true})
		}
		out = append(out, fs)
		return len(out) - 1
	}
	stage(maskAll, "locl", "ccmp", "rvrn")
	stage(maskAll, "nukt")
	stage(maskAll, "akhn")
	p.indic.reph = stage(maskReph, "rphf")
	stage(maskAll, "rkrf")
	p.indic.pref = stage(maskPref, "pref")
	p.indic.blwf = stage(maskBlwf, "blwf")
	stage(maskAbvf, "abvf")
	stage(maskHalf, "half")
	p.indic.pstf = stage(maskPstf, "pstf")
	stage(maskAll, "vatu")
	p.indic.basic = stage(maskAll, "cjct")
	p.indic.last = stage(maskAll, "pres", "abvs", "blws", "psts", "haln")
	out[p.indic.last] = append(out[p.indic.last], opentype.Feature{Tag: "init", Mask: maskStart, Exact: true, Syllable: true})
	out[p.indic.last] = append(out[p.indic.last], all("calt", "clig", "liga", "rlig", "rclt")...)
	return out
}

// syllable returns the end of the syllable at the start of gs, and whether
// its consonant is missing.
func syllable(gs []opentype.ShapedGlyph) (end int, broken bool) {
	i := 0
	is := func(at int, kinds ...uint8) bool { return at < len(gs) && slices.Contains(kinds, gs[at].Kind) }
	nukta := func() {
		for n := 0; n < 2 && is(i, kindNukta); n++ {
			i++
		}
	}
	if is(i, kindRepha, kindStacker) && i+1 < len(gs) && consonant(gs[i+1].Kind) {
		i++
	}
	switch {
	case i < len(gs) && consonant(gs[i].Kind):
		i++
		nukta()
	case is(i, kindMatra, kindVirama, kindNukta, kindBindu, kindVisarga, kindModifier, kindCantillation, kindMedial, kindGemination, kindJoiner, kindNonJoiner, kindRepha):
		if is(i, kindRepha) {
			i++
		}
		nukta()
		broken = true
	default:
		return i + 1, false
	}
	// More consonants, each after a virama.
	for n := 0; n < 5; n++ {
		j := i
		if is(j, kindJoiner, kindNonJoiner) && is(j+1, kindVirama) {
			j++
		}
		if !is(j, kindVirama) {
			break
		}
		j++
		if is(j, kindJoiner, kindNonJoiner) {
			j++
			if is(j, kindNukta) {
				j++
			}
		}
		i = j
		if i >= len(gs) || !consonant(gs[i].Kind) || gs[i-1].Kind == kindNonJoiner {
			break
		}
		i++
		nukta()
	}
	if is(i, kindMedial) {
		i++
	}
	for n := 0; n < 4; n++ {
		j := i
		for k := 0; k < 3 && is(j, kindJoiner, kindNonJoiner); k++ {
			j++
		}
		if !is(j, kindMatra) {
			break
		}
		i = j + 1
		if is(i, kindNukta) {
			i++
		}
		if is(i, kindVirama) {
			i++
		}
	}
	for n := 0; n < 3; n++ {
		j := i
		if is(j, kindJoiner, kindNonJoiner) {
			j++
		}
		if !is(j, kindBindu, kindVisarga, kindModifier, kindGemination) {
			break
		}
		i = j + 1
		if is(i, kindNonJoiner) {
			i++
		}
	}
	for is(i, kindCantillation) {
		i++
	}
	if i == 0 {
		return 1, false
	}
	if onlyJoiners := !slices.ContainsFunc(gs[:i], func(g opentype.ShapedGlyph) bool {
		return g.Kind != kindJoiner && g.Kind != kindNonJoiner
	}); onlyJoiners {
		return i, false
	}
	return i, broken
}

// indic shapes a run of one of the scripts of India.
func (s *Shaper) indic(p *plan) {
	r, sc := &s.run, p.info.indic
	for i := range r.Glyphs {
		// The characters and glyphs are still one to one.
		ch := s.chars[i].r
		g := &r.Glyphs[i]
		g.Kind = indicKind(ch)
		if ch == sc.ra {
			g.Kind = kindRa
		}
		g.Place = placeStart
		switch props := indicProps(ch); {
		case g.Kind == kindMatra:
			switch props >> 5 {
			case 1:
				g.Place = preMatra
			case 2:
				g.Place = sc.top
			case 3:
				g.Place = sc.bottom
			case 4:
				g.Place = sc.right
				if ch >= sc.late[0] && ch <= sc.late[1] {
					g.Place = afterSub
				}
			}
		case g.Kind == kindBindu, g.Kind == kindVisarga, g.Kind == kindModifier, g.Kind == kindCantillation, g.Kind == kindGemination, g.Kind == kindAvagraha:
			g.Place = placeSigns
		case consonant(g.Kind):
			g.Place = placeBase
		}
	}
	virama := s.font.Glyph(sc.virama)
	// Find the syllables, giving those without a consonant a dotted circle.
	number := uint8(0)
	for i := 0; i < len(r.Glyphs); {
		n, broken := syllable(r.Glyphs[i:])
		if circle := s.font.Glyph(0x25CC); broken && circle != 0 {
			c := opentype.ShapedGlyph{ID: circle, Cluster: r.Glyphs[i].Cluster, Mask: maskAll, Class: opentype.Base, Kind: kindPlaceholder, Place: placeBase}
			at := i
			if r.Glyphs[i].Kind == kindRepha {
				at++
			}
			r.Glyphs = slices.Insert(r.Glyphs, at, c)
			n++
		}
		if number++; number == 0 {
			number = 1
		}
		first := r.Glyphs[i].Cluster
		for k := i; k < i+n; k++ {
			first = min(first, r.Glyphs[k].Cluster)
		}
		for k := i; k < i+n; k++ {
			r.Glyphs[k].Syllable = number
			r.Glyphs[k].Cluster = first
		}
		i += n
	}
	eachSyllable(r, func(gs []opentype.ShapedGlyph, _ int) { p.arrange(gs, virama) })
	for i := range p.indic.last {
		p.Substitute(r, i)
	}
	eachSyllable(r, func(gs []opentype.ShapedGlyph, at int) {
		p.rearrange(gs, virama)
		if gs[0].Place == preMatra && (at == 0 || r.Glyphs[at-1].Kind == kindOther || r.Glyphs[at-1].Kind == kindNumber) {
			gs[0].Mask |= maskStart
		}
	})
	p.Substitute(r, p.indic.last)
}

func eachSyllable(r *opentype.Run, fn func(gs []opentype.ShapedGlyph, at int)) {
	for i := 0; i < len(r.Glyphs); {
		j := i + 1
		for j < len(r.Glyphs) && r.Glyphs[j].Syllable == r.Glyphs[i].Syllable {
			j++
		}
		if k := r.Glyphs[i].Kind; k != kindOther && k != kindNumber {
			fn(r.Glyphs[i:j:j], i)
		}
		i = j
	}
}

func isVirama(g *opentype.ShapedGlyph) bool { return g.Kind == kindVirama && !g.Formed }

func isJoiner(g *opentype.ShapedGlyph) bool {
	return (g.Kind == kindJoiner || g.Kind == kindNonJoiner) && !g.Formed
}

// arrange puts a syllable in the order that the font's basic features expect
// and says which apply to what.
func (p *plan) arrange(gs []opentype.ShapedGlyph, virama opentype.GlyphID) {
	sc, end := p.info.indic, len(gs)
	// Where each consonant goes if it is not the base.
	for i := range gs {
		if g := &gs[i]; g.Kind == kindConsonant || g.Kind == kindRa {
			switch {
			case p.Would(p.indic.blwf, virama, g.ID) || p.Would(p.indic.blwf, g.ID, virama):
				g.Place = belowBase
			case p.Would(p.indic.pstf, virama, g.ID) || p.Would(p.indic.pstf, g.ID, virama),
				p.Would(p.indic.pref, virama, g.ID) || p.Would(p.indic.pref, g.ID, virama):
				g.Place = postBase
			}
		}
	}
	// An r with a virama at the start goes on top.
	limit, reph := 0, false
	if !sc.noReph && end >= 3 && gs[0].Kind == kindRa && gs[1].Kind == kindVirama &&
		(sc.explicitReph && gs[2].Kind == kindJoiner || !sc.explicitReph && !isJoiner(&gs[2])) {
		if p.Would(p.indic.reph, gs[0].ID, gs[1].ID) || sc.explicitReph && p.Would(p.indic.reph, gs[0].ID, gs[1].ID, gs[2].ID) {
			reph = true
			limit = 2
			for limit < end && isJoiner(&gs[limit]) {
				limit++
			}
		}
	} else if gs[0].Kind == kindRepha {
		reph = true
		limit = 1
	}
	// The base is the last consonant that has no form for below or after.
	base := end
	if reph {
		base = 0
	}
	below := false
	for i := end - 1; i >= limit; i-- {
		if consonant(gs[i].Kind) {
			if gs[i].Place != belowBase && (gs[i].Place != postBase || below) {
				base = i
				break
			}
			below = below || gs[i].Place == belowBase
			base = i
		} else if i > 0 && gs[i].Kind == kindJoiner && gs[i-1].Kind == kindVirama {
			break // the half form was asked for
		}
	}
	if reph && base == 0 && limit <= 2 {
		reph = false
	}
	for i := range min(base, end) {
		gs[i].Place = min(gs[i].Place, preBase)
		if gs[i].Kind != kindMatra && gs[i].Place == placeStart {
			gs[i].Place = preBase
		}
	}
	if base < end {
		gs[base].Place = placeBase
	}
	if reph {
		gs[0].Place = placeReph
	}
	// Nuktas, viramas and joiners stay with what they are on.
	last := placeStart
	for i := range gs {
		g := &gs[i]
		switch g.Kind {
		case kindJoiner, kindNonJoiner, kindNukta, kindMedial, kindVirama:
			g.Place = last
			if g.Kind == kindVirama && last == preMatra {
				// Not with a sign that goes to the front, though.
				for j := i - 1; j >= 0; j-- {
					if gs[j].Place != preMatra {
						g.Place = gs[j].Place
						break
					}
				}
			}
		default:
			if g.Place != placeSigns {
				last = g.Place
			}
		}
	}
	// What is between two consonants after the base goes with the second.
	from := base
	for i := base + 1; i < end; i++ {
		if consonant(gs[i].Kind) {
			for j := from + 1; j < i; j++ {
				if gs[j].Place < placeSigns {
					gs[j].Place = gs[i].Place
				}
			}
			from = i
		} else if gs[i].Kind == kindMatra {
			from = i
		}
	}
	slices.SortStableFunc(gs, func(a, b opentype.ShapedGlyph) int { return int(a.Place) - int(b.Place) })
	base = end
	for i := range gs {
		if gs[i].Place == placeBase {
			base = i
			break
		}
	}
	// Several signs at the front are written from the last.
	a := slices.IndexFunc(gs, func(g opentype.ShapedGlyph) bool { return g.Place == preMatra })
	if a >= 0 {
		z := a
		for z < end && gs[z].Place == preMatra {
			z++
		}
		slices.Reverse(gs[a:z])
		for i := a; i < z; { // each with the marks after it
			j := i
			for j < z && gs[j].Kind != kindMatra {
				j++
			}
			slices.Reverse(gs[i:min(j+1, z)])
			i = j + 1
		}
	}
	for i := range gs {
		g := &gs[i]
		switch {
		case g.Place == placeReph:
			g.Mask |= maskReph
		case i < base:
			g.Mask |= maskHalf
			if !sc.belowAfter {
				g.Mask |= maskBlwf
			}
		case i > base:
			g.Mask |= maskBlwf | maskAbvf | maskPstf
		}
	}
	for i := base + 1; i+1 < end; i++ {
		if p.Would(p.indic.pref, gs[i].ID, gs[i+1].ID) {
			gs[i].Mask |= maskPref
			gs[i+1].Mask |= maskPref
			break
		}
	}
	// A non-joiner after a virama keeps the consonant whole.
	for i := 1; i < end; i++ {
		if gs[i].Kind != kindNonJoiner {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			gs[j].Mask &^= maskHalf
			if consonant(gs[j].Kind) {
				break
			}
		}
	}
}

// move takes glyph i to place j, and those between one closer.
func move(gs []opentype.ShapedGlyph, i, j int) {
	g := gs[i]
	if i < j {
		copy(gs[i:j], gs[i+1:j+1])
	} else {
		copy(gs[j+1:i+1], gs[j:i])
	}
	gs[j] = g
}

// rearrange puts vowel signs and the reph where they go now that it is known
// which consonants became one.
func (p *plan) rearrange(gs []opentype.ShapedGlyph, virama opentype.GlyphID) {
	sc, end := p.info.indic, len(gs)
	for i := range gs {
		// A virama that was made part of something and then left again.
		if g := &gs[i]; g.ID == virama && g.Formed {
			g.Kind, g.Formed = kindVirama, false
		}
	}
	base := 0
	for base < end && gs[base].Place < placeBase {
		base++
	}
	if base < end && base > 0 && gs[base].Place > placeBase {
		base--
	}
	if base == end && base > 0 && isJoiner(&gs[base-1]) {
		base--
	}
	if base < end {
		for base > 0 && (gs[base].Kind == kindNukta || isVirama(&gs[base])) {
			base--
		}
	}
	// Signs at the front go after the last virama before the base, since the
	// consonants before that show whole.
	if end > 1 && base > 0 {
		to := base - 1
		if base == end {
			to = max(base-2, 0)
		}
		if !sc.whole {
			for {
				for to > 0 && gs[to].Kind != kindMatra && !isVirama(&gs[to]) {
					to--
				}
				if !isVirama(&gs[to]) || gs[to].Place == preMatra {
					to = 0
					break
				}
				if to+1 < end && isJoiner(&gs[to+1]) {
					if gs[to+1].Kind == kindJoiner && to > 0 {
						to-- // a half form was asked for, so look further
						continue
					}
					to++
				}
				break
			}
		}
		if to > 0 && gs[to].Place != preMatra {
			for i := to; i > 0; i-- {
				if gs[i-1].Place == preMatra {
					move(gs, i-1, to)
					if i-1 < base && base <= to {
						base--
					}
					to--
				}
			}
		}
	}
	if end > 1 && gs[0].Place == placeReph && (gs[0].Kind == kindRepha) != gs[0].Formed {
		to := p.rephPlace(gs, base)
		move(gs, 0, to)
		if base > 0 && base <= to {
			base--
		}
	}
	// A form that goes before the base does so if the font made one.
	for i := base + 1; i < end; i++ {
		if gs[i].Mask&maskPref == 0 {
			continue
		}
		if gs[i].Formed {
			to := base
			if !sc.whole {
				for to > 0 && gs[to-1].Kind != kindMatra && !isVirama(&gs[to-1]) {
					to--
				}
			}
			if to > 0 && isVirama(&gs[to-1]) && isJoiner(&gs[to]) {
				to++
			}
			move(gs, i, to)
		}
		break
	}
}

// rephPlace returns where the reph at the start of a syllable goes.
func (p *plan) rephPlace(gs []opentype.ShapedGlyph, base int) int {
	sc, end := p.info.indic, len(gs)
	afterVirama := func() (int, bool) {
		to := 1
		for to < base && !isVirama(&gs[to]) {
			to++
		}
		if to >= base || !isVirama(&gs[to]) {
			return 0, false
		}
		if to+1 < end && isJoiner(&gs[to+1]) {
			to++
		}
		return to, true
	}
	if sc.reph != afterPost {
		if to, ok := afterVirama(); ok {
			return to
		}
		stop := func(place uint8) bool { return false }
		switch sc.reph {
		case afterMain:
			stop = func(place uint8) bool { return place > afterMain }
		case afterSub:
			stop = func(place uint8) bool { return place == postBase || place == afterPost || place == placeSigns }
		}
		if (sc.reph == afterMain || sc.reph == afterSub) && base < end {
			to := base
			for to+1 < end && !stop(gs[to+1].Place) {
				to++
			}
			return to
		}
	}
	if to, ok := afterVirama(); ok {
		return to
	}
	to := end - 1
	for to > 0 && gs[to].Place == placeSigns {
		to--
	}
	// Not after a virama that is seen, if a vowel sign follows the base.
	if isVirama(&gs[to]) {
		for i := base + 1; i < to; i++ {
			if gs[i].Kind == kindMatra {
				to--
				break
			}
		}
	}
	return to
}
