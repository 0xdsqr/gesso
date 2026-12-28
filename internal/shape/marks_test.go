package shape

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/internal/plainfont"
)

// TestSortMarks compares sortMarks with moving marks one place at a time.
func TestSortMarks(t *testing.T) {
	letters := []rune{'a', 'b', 0x301, 0x302, 0x323, 0x327, 0x64B, 0x651, 0x654, 0x5B0, 0x5BC, 0x345}
	r := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		var got []char
		at := int32(0)
		for range r.IntN(12) {
			got = append(got, char{letters[r.IntN(len(letters))], at})
			at += int32(r.IntN(2))
		}
		want := slices.Clone(got)
		for i := 1; i < len(want); i++ {
			c := order(want[i].r)
			for j := i; c != 0 && j > 0 && order(want[j-1].r) > c; j-- {
				want[j], want[j-1] = want[j-1], want[j]
				low := min(want[j].index, want[j-1].index)
				want[j].index, want[j-1].index = low, low
			}
		}
		in := slices.Clone(got)
		sortMarks(got)
		if !slices.Equal(got, want) {
			t.Fatalf("%v\n got %v\nwant %v", in, got, want)
		}
	}
}

// quickly fails the test if fn takes far longer than work that grows with its
// input would.
func quickly(t *testing.T, fn func()) {
	t.Helper()
	start := time.Now()
	fn()
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestManyMarks shapes one letter with a great many marks on it.
func TestManyMarks(t *testing.T) {
	f, err := opentype.Parse(plainfont.Regular(), 0)
	if err != nil {
		t.Fatal(err)
	}
	rs := []rune{'a'}
	for i := range 100_000 {
		rs = append(rs, []rune{0x301, 0x323}[i*2/100_000])
	}
	quickly(t, func() { NewShaper(f).Shape(rs, 0, len(rs), latin, false) })
}

// TestSharedCoverage plans with a font whose subtables all share one long list
// of the glyphs they start at.
func TestSharedCoverage(t *testing.T) {
	const subtables, ranges = 4000, 10000
	b := make([]byte, 5018+2*subtables+6*ranges)
	put := func(at int, vs ...int) {
		for i, v := range vs {
			binary.BigEndian.PutUint16(b[at+2*i:], uint16(v))
		}
	}
	put(0, 1, 0, 10, 50, 1000)
	put(10, 1)
	copy(b[12:], "latn")
	put(16, 8, 4, 0, 0, 0xffff, 1, 0)
	put(50, 1)
	copy(b[52:], "liga")
	put(56, 8, 0, 1, 0)
	put(1000, 1, 4, 1, 0, subtables)
	const shared = 1010 + 2*subtables
	for i := range subtables {
		put(1010+2*i, shared-1004)
	}
	put(shared, 1, 6)
	put(shared+6, 2, ranges)
	for i := range ranges {
		put(shared+10+6*i, 0, 253, 0)
	}
	f, err := opentype.Parse(withTable(plainfont.Regular(), "GSUB", b), 0)
	if err != nil {
		t.Fatal(err)
	}
	quickly(t, func() {
		if !NewShaper(f).plan(latin).Alone(1) {
			t.Error("the font's lookup is not used")
		}
	})
}

// withTable returns the font with one more table.
func withTable(font []byte, tag string, data []byte) []byte {
	n := int(binary.BigEndian.Uint16(font[4:]))
	out := slices.Clone(font[:12])
	binary.BigEndian.PutUint16(out[4:], uint16(n+1))
	for i := range n {
		rec := slices.Clone(font[12+16*i:][:16])
		binary.BigEndian.PutUint32(rec[8:], binary.BigEndian.Uint32(rec[8:])+16)
		out = append(out, rec...)
	}
	out = append(append(out, tag...), 0, 0, 0, 0)
	out = binary.BigEndian.AppendUint32(out, uint32(len(font)+16))
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
	return append(append(out, font[12+16*n:]...), data...)
}
