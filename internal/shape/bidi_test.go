package shape

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestBidi checks a sample of the standard's own tests or, if GESSO_UCD names
// a copy of the Unicode Character Database, all of them.
func TestBidi(t *testing.T) {
	path, least := "testdata/bidi.txt", 500
	if dir := os.Getenv("GESSO_UCD"); dir != "" {
		path, least = filepath.Join(dir, "BidiCharacterTest.txt"), 90000
	}
	var b Bidi
	n, failed := 0, 0
	eachLine(t, path, func(line string) {
		f := strings.Split(line, ";")
		var rs []rune
		for _, h := range strings.Fields(f[0]) {
			v, err := strconv.ParseUint(h, 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			rs = append(rs, rune(v))
		}
		base, _ := strconv.Atoi(f[1])
		if base == 2 {
			base = -1
		}
		b.Resolve(rs, base)
		n++
		if want, _ := strconv.Atoi(f[2]); int(b.Base) != want || !sameLevels(b.Levels, f[3], f[4]) {
			if failed++; failed < 10 {
				t.Errorf("%s: line %d, levels %v", line, b.Base, b.Levels)
			}
		}
	})
	t.Logf("%d of %d fail", failed, n)
	if n < least {
		t.Errorf("only %d tests", n)
	}
}

// sameLevels compares levels, and the order they give, with the test's, in
// which x is for characters that are taken out.
func sameLevels(got []uint8, levels, order string) bool {
	want := strings.Fields(levels)
	if len(want) != len(got) {
		return false
	}
	for i, w := range want {
		if w != "x" && w != strconv.Itoa(int(got[i])) {
			return false
		}
	}
	var seen []string
	for _, r := range Order(got) {
		at := make([]string, 0, r[1]-r[0])
		for i := r[0]; i < r[1]; i++ {
			if want[i] == "x" {
				continue
			}
			if got[i]&1 != 0 {
				at = append([]string{strconv.Itoa(i)}, at...)
			} else {
				at = append(at, strconv.Itoa(i))
			}
		}
		seen = append(seen, at...)
	}
	return strings.Join(seen, " ") == strings.Join(strings.Fields(order), " ")
}

func TestBidiClasses(t *testing.T) {
	dir := os.Getenv("GESSO_UCD")
	if dir == "" {
		t.Skip("set GESSO_UCD to a copy of the Unicode Character Database")
	}
	names := map[string]uint8{}
	for i, s := range strings.Fields("L R AL EN ES ET AN CS NSM BN B S WS ON LRE LRO RLE RLO PDF LRI RLI FSI PDI") {
		names[s] = uint8(i)
	}
	var b Bidi
	var levels, order string
	n, failed := 0, 0
	eachLine(t, filepath.Join(dir, "BidiTest.txt"), func(line string) {
		if s, ok := strings.CutPrefix(line, "@Levels:"); ok {
			levels = s
			return
		}
		if s, ok := strings.CutPrefix(line, "@Reorder:"); ok {
			order = s
			return
		}
		classes, set, ok := strings.Cut(line, ";")
		if !ok {
			return
		}
		bits, _ := strconv.Atoi(strings.TrimSpace(set))
		for bit, base := range []int{-1, 0, 1} {
			if bits&(1<<bit) == 0 {
				continue
			}
			b.given = b.given[:0]
			for _, c := range strings.Fields(classes) {
				b.given = append(b.given, names[c])
			}
			b.resolve(nil, base)
			n++
			if !sameLevels(b.Levels, levels, order) {
				if failed++; failed < 10 {
					t.Errorf("%s in %d: %v, want %s", classes, base, b.Levels, levels)
				}
			}
		}
	})
	t.Logf("%d of %d fail", failed, n)
}

func eachLine(t *testing.T, path string, fn func(string)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := sc.Text(); line != "" && line[0] != '#' {
			fn(line)
		}
	}
	if sc.Err() != nil {
		t.Fatal(sc.Err())
	}
}

func FuzzBidi(f *testing.F) {
	f.Add("a\u202Eb(\u05D0)\u2067c\u2069")
	f.Fuzz(func(t *testing.T, s string) {
		var b Bidi
		rs := []rune(s)
		b.Resolve(rs, -1)
		n := 0
		for _, r := range Order(b.Levels) {
			n += r[1] - r[0]
		}
		if n != len(rs) {
			t.Fatal("characters are missing")
		}
	})
}
