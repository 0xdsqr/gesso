package diff

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// apply runs an edit script over a, taking inserted lines from b.
func apply(t *testing.T, a, b []string, es []Edit) []string {
	t.Helper()
	var out []string
	i, j := 0, 0
	for _, e := range es {
		if e.A != i || e.B != j || e.N <= 0 {
			t.Fatalf("edit %+v does not continue at a[%d], b[%d]", e, i, j)
		}
		switch e.Op {
		case Equal:
			for k := range e.N {
				if a[i+k] != b[j+k] {
					t.Fatalf("equal run %+v pairs %q with %q", e, a[i+k], b[j+k])
				}
			}
			out = append(out, a[i:i+e.N]...)
			i += e.N
			j += e.N
		case Delete:
			i += e.N
		case Insert:
			out = append(out, b[j:j+e.N]...)
			j += e.N
		}
	}
	if i != len(a) || j != len(b) {
		t.Fatalf("script stops at a[%d], b[%d] of %d, %d", i, j, len(a), len(b))
	}
	return out
}

// lcs returns the length of the longest common subsequence, by dynamic
// programming, to check that scripts are minimal.
func lcs(a, b []string) int {
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for i := range a {
		for j := range b {
			if a[i] == b[j] {
				cur[j+1] = prev[j] + 1
			} else {
				cur[j+1] = max(cur[j], prev[j+1])
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func randomLines(r *rand.Rand, n, alphabet int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = string(rune('a' + r.IntN(alphabet)))
	}
	return out
}

func TestEditsProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		a := randomLines(r, r.IntN(40), 1+r.IntN(6))
		b := randomLines(r, r.IntN(40), 1+r.IntN(6))
		if r.IntN(2) == 0 {
			b = mutate(r, a)
		}
		es := Edits(a, b)
		if got := apply(t, a, b, es); !slices.Equal(got, b) {
			t.Fatalf("applying Edits(%q, %q) = %q", a, b, got)
		}
		cost := 0
		for _, e := range es {
			if e.Op != Equal {
				cost += e.N
			}
		}
		if want := len(a) + len(b) - 2*lcs(a, b); cost != want {
			t.Fatalf("Edits(%q, %q) costs %d, want %d", a, b, cost, want)
		}
	}
}

// mutate returns a copy of a with a few lines deleted, inserted or changed.
func mutate(r *rand.Rand, a []string) []string {
	b := slices.Clone(a)
	for range r.IntN(5) {
		i := r.IntN(len(b) + 1)
		switch r.IntN(3) {
		case 0:
			b = slices.Insert(b, i, "x"+strconv.Itoa(r.IntN(3)))
		case 1:
			if i < len(b) {
				b = slices.Delete(b, i, i+1)
			}
		default:
			if i < len(b) {
				b[i] = "y"
			}
		}
	}
	return b
}

func TestEditsLargeUnrelated(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	a := randomLines(r, 4000, 20)
	b := randomLines(r, 4000, 20)
	if got := apply(t, a, b, Edits(a, b)); !slices.Equal(got, b) {
		t.Fatal("script for unrelated texts does not rebuild b")
	}
}

func TestEditsSlidesInsertionDown(t *testing.T) {
	a := []string{"}", "", "func a() {", "}"}
	b := []string{"}", "", "func n() {", "}", "", "func a() {", "}"}
	es := Edits(a, b)
	want := []Edit{{Equal, 0, 0, 2}, {Insert, 2, 2, 3}, {Equal, 2, 5, 2}}
	if !reflect.DeepEqual(es, want) {
		t.Errorf("Edits = %+v, want %+v", es, want)
	}
}

func TestCompareProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 2000 {
		a := randomLines(r, r.IntN(60), 1+r.IntN(8))
		b := mutate(r, a)
		if r.IntN(4) == 0 {
			b = randomLines(r, r.IntN(60), 4)
		}
		ctx := r.IntN(5)
		old, new := strings.Join(a, "\n"), strings.Join(b, "\n")
		f := Compare(old, new, ctx)
		got, err := f.Apply(SplitLines(old))
		if err != nil || !slices.Equal(got, SplitLines(new)) {
			t.Fatalf("Compare(%q, %q, %d).Apply = %q, %v", a, b, ctx, got, err)
		}
		checkFile(t, f, ctx)
		parsed, err := Parse(f.String())
		if err != nil {
			t.Fatalf("Parse(String()): %v\n%s", err, f)
		}
		if len(f.Hunks) == 0 {
			continue
		}
		if len(parsed) != 1 {
			t.Fatalf("Parse(String()) gave %d files", len(parsed))
		}
		if got, err := parsed[0].Apply(SplitLines(old)); err != nil || !slices.Equal(got, SplitLines(new)) {
			t.Fatalf("parsed patch applies to %q, %v\n%s", got, err, f)
		}
		if !reflect.DeepEqual(parsed[0].Hunks, f.Hunks) {
			t.Fatalf("parsed hunks differ\n%s", f)
		}
	}
}

// checkFile checks hunk counts, line numbers, context and gaps.
func checkFile(t *testing.T, f *File, ctx int) {
	t.Helper()
	added, removed := 0, 0
	gaps := f.Gaps()
	if len(gaps) != len(f.Hunks)+1 {
		t.Fatalf("%d gaps for %d hunks", len(gaps), len(f.Hunks))
	}
	for i := range f.Hunks {
		h := &f.Hunks[i]
		o, n := h.oldFrom(), h.newFrom()
		if g := gaps[i]; g.Old+g.Count != o || g.New+g.Count != n {
			t.Fatalf("gap %+v does not reach hunk %s", g, h.Header())
		}
		if i > 0 && gaps[i].Count == 0 && ctx > 0 {
			t.Fatalf("hunks %d and %d touch but were not merged", i-1, i)
		}
		lead := 0
		for lead < len(h.Lines) && h.Lines[lead].Kind == Context {
			lead++
		}
		if lead > ctx {
			t.Fatalf("hunk %s starts with %d context lines", h.Header(), lead)
		}
		for _, l := range h.Lines {
			switch l.Kind {
			case Context:
				if l.Old != o || l.New != n {
					t.Fatalf("context line numbered %d,%d, want %d,%d", l.Old, l.New, o, n)
				}
				o++
				n++
			case Removed:
				if l.Old != o || l.New != 0 {
					t.Fatalf("removed line numbered %d,%d, want %d,0", l.Old, l.New, o)
				}
				o++
				removed++
			case Added:
				if l.New != n || l.Old != 0 {
					t.Fatalf("added line numbered %d,%d, want 0,%d", l.Old, l.New, n)
				}
				n++
				added++
			}
		}
	}
	if added != f.Added || removed != f.Removed {
		t.Fatalf("counted +%d -%d, file says +%d -%d", added, removed, f.Added, f.Removed)
	}
	last := gaps[len(gaps)-1]
	if last.Old+last.Count-1 != len(f.old) {
		t.Fatalf("last gap %+v does not end at line %d", last, len(f.old))
	}
}

func TestCompare(t *testing.T) {
	var old, new []string
	for i := range 30 {
		old = append(old, "line "+strconv.Itoa(i+1))
	}
	new = slices.Clone(old)
	new[4] = "line five"
	new = slices.Insert(new, 20, "inserted")
	f := Compare(strings.Join(old, "\n")+"\n", strings.Join(new, "\n")+"\n", 3)
	var headers []string
	for _, h := range f.Hunks {
		headers = append(headers, h.Header())
	}
	want := []string{"@@ -2,7 +2,7 @@ line 1", "@@ -18,6 +18,7 @@ line 17"}
	if !slices.Equal(headers, want) {
		t.Errorf("headers = %q, want %q", headers, want)
	}
	if f.Added != 2 || f.Removed != 1 {
		t.Errorf("+%d -%d, want +2 -1", f.Added, f.Removed)
	}
	gaps := f.Gaps()
	if gaps[0] != (Gap{1, 1, 1}) || gaps[1] != (Gap{9, 9, 9}) || gaps[2] != (Gap{24, 25, 7}) {
		t.Errorf("gaps = %+v", gaps)
	}
	u := f.Unchanged(gaps[1])
	if len(u) != 9 || u[0].Text != "line 9" || u[0].Old != 9 || u[8].New != 17 {
		t.Errorf("Unchanged(gap 1) = %+v", u)
	}
	l := f.Hunks[0].Lines
	if l[3].Kind != Removed || l[4].Kind != Added || !reflect.DeepEqual(l[3].Changed, []Range{{5, 6}}) || !reflect.DeepEqual(l[4].Changed, []Range{{5, 9}}) {
		t.Errorf("changed pair = %+v, %+v", l[3], l[4])
	}
}

func TestCompareEdges(t *testing.T) {
	if f := Compare("a\nb\n", "a\nb\n", 3); len(f.Hunks) != 0 || f.Gaps()[0].Count != 2 {
		t.Errorf("identical texts: %d hunks, gaps %+v", len(f.Hunks), f.Gaps())
	}
	f := Compare("", "x\ny\n", 3)
	if len(f.Hunks) != 1 || f.Hunks[0].Header() != "@@ -0,0 +1,2 @@" || f.Added != 2 {
		t.Errorf("new file: %s", f)
	}
	f = Compare("x\ny\n", "", 3)
	if len(f.Hunks) != 1 || f.Hunks[0].Header() != "@@ -1,2 +0,0 @@" || f.Removed != 2 {
		t.Errorf("deleted file: %s", f)
	}
	if got := SplitLines("a\r\nb\n\nc"); !slices.Equal(got, []string{"a", "b", "", "c"}) {
		t.Errorf("SplitLines = %q", got)
	}
}

func TestWords(t *testing.T) {
	tests := []struct {
		a, b   string
		ra, rb []Range
	}{
		{"\treturn a + b", "\treturn a - b", []Range{{10, 11}}, []Range{{10, 11}}},
		{"x := f(a)", "x := f(a, b)", nil, []Range{{8, 11}}},
		{"call(one two)", "call(three four)", []Range{{5, 12}}, []Range{{5, 15}}},
		{"completely different", "nothing alike here", nil, nil},
		{"same", "same", nil, nil},
	}
	for _, tt := range tests {
		ra, rb := Words(tt.a, tt.b)
		if !reflect.DeepEqual(ra, tt.ra) || !reflect.DeepEqual(rb, tt.rb) {
			t.Errorf("Words(%q, %q) = %v, %v; want %v, %v", tt.a, tt.b, ra, rb, tt.ra, tt.rb)
		}
	}
}

const gitPatch = `commit 0123456
Author: Someone <a@example.com>

    Change things

diff --git a/cache.go b/cache.go
index 1111111..2222222 100644
--- a/cache.go
+++ b/cache.go
@@ -3,7 +3,8 @@ package cache
 import "sync"

 type Cache struct {
-	mu sync.Mutex
+	mu   sync.RWMutex
+	hits int
 	m  map[string]string
 }

@@ -20,3 +21,2 @@ func (c *Cache) Get(k string) string {
 	defer c.mu.Unlock()
-	return c.m[k]
+	v := c.m[k]
-}
\ No newline at end of file
diff --git a/new.txt b/new.txt
new file mode 100644
index 0000000..3333333
--- /dev/null
+++ b/new.txt
@@ -0,0 +1 @@
+hello
diff --git a/old.go b/renamed.go
similarity index 100%
rename from old.go
rename to renamed.go
diff --git a/logo.png b/logo.png
Binary files a/logo.png and b/logo.png differ
`

func TestParse(t *testing.T) {
	files, err := Parse(gitPatch)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("%d files, want 4", len(files))
	}
	f := files[0]
	if f.OldName != "cache.go" || f.NewName != "cache.go" || len(f.Hunks) != 2 || f.Added != 3 || f.Removed != 3 {
		t.Fatalf("file 0 = %s %s, %d hunks, +%d -%d", f.OldName, f.NewName, len(f.Hunks), f.Added, f.Removed)
	}
	h := f.Hunks[0]
	if h.OldStart != 3 || h.OldCount != 7 || h.NewStart != 3 || h.NewCount != 8 || h.Section != "package cache" {
		t.Errorf("hunk 0 = %+v", h)
	}
	if l := h.Lines[3]; l.Kind != Removed || l.Old != 6 || l.Text != "\tmu sync.Mutex" {
		t.Errorf("line 3 = %+v", l)
	}
	if l := h.Lines[5]; l.Kind != Added || l.New != 7 || l.Text != "\thits int" {
		t.Errorf("line 5 = %+v", l)
	}
	if l := h.Lines[6]; l.Kind != Context || l.Old != 7 || l.New != 8 {
		t.Errorf("line 6 = %+v", l)
	}
	if h.Lines[3].Changed == nil || h.Lines[4].Changed == nil {
		t.Error("changed pair has no word highlights")
	}
	if g := f.Gaps(); g[1] != (Gap{Old: 10, New: 11, Count: 10}) || f.Unchanged(g[1]) != nil {
		t.Errorf("gaps = %+v", g)
	}
	if n := files[1]; n.OldName != "" || n.NewName != "new.txt" || n.Hunks[0].Lines[0].New != 1 {
		t.Errorf("new file = %+v", n)
	}
	if r := files[2]; r.OldName != "old.go" || r.NewName != "renamed.go" || len(r.Hunks) != 0 {
		t.Errorf("rename = %+v", r)
	}
	if b := files[3]; !b.Binary {
		t.Errorf("binary = %+v", b)
	}
}

func TestParsePlainAndErrors(t *testing.T) {
	files, err := Parse("--- a.txt\t2024-01-01\n+++ b.txt\t2024-01-02\n@@ -1 +1 @@\n-a\n+b\n--- c.txt\n+++ c.txt\n@@ -1,2 +1,2 @@\n x\n-y\n+z\n")
	if err != nil || len(files) != 2 || files[0].OldName != "a.txt" || files[0].NewName != "b.txt" || files[1].Removed != 1 {
		t.Fatalf("plain patch: %v %+v", err, files)
	}
	files[1].SetOld("x\ny\nw\n")
	if g := files[1].Gaps(); g[1].Count != 1 || files[1].Unchanged(g[1])[0].Text != "w" {
		t.Errorf("gaps after SetOld = %+v", g)
	}
	for _, bad := range []string{
		"@@ -1,2 +1,2 @@\n x\n",
		"@@ -a +1 @@\n",
		"@@ -1 +1\n",
		"@@ -1,3 +1,3 @@\n x\nnot a hunk line\n",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) succeeded", bad)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(gitPatch)
	f.Add("@@ -1,2 +1,2 @@\n x\n-y\n+z\n")
	f.Fuzz(func(t *testing.T, s string) {
		files, err := Parse(s)
		if err != nil {
			return
		}
		for _, f := range files {
			again, err := Parse(f.String())
			if err != nil {
				t.Fatalf("reparse: %v\n%s", err, f)
			}
			if len(f.Hunks) > 0 && (len(again) != 1 || !reflect.DeepEqual(again[0].Hunks, f.Hunks)) {
				t.Fatalf("reparse changed the hunks\n%s", f)
			}
		}
	})
}
