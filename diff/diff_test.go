package diff

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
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
	if got := SplitLines("a\r\nb\n\nc"); !slices.Equal(got, []string{"a\r", "b", "", "c"}) {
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
		"@@ -0,2 +0,2 @@\n-a\n-b\n+c\n+d\n",
		"@@ -0 +1 @@\n-a\n+b\n",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) succeeded", bad)
		}
	}
}

// parseOne parses a patch of one file.
func parseOne(t *testing.T, patch string) *File {
	t.Helper()
	files, err := Parse(patch)
	if err != nil || len(files) != 1 {
		t.Fatalf("Parse gave %d files, %v\n%s", len(files), err, patch)
	}
	return files[0]
}

func TestLineEndingsAreChanges(t *testing.T) {
	const mark = "\\ No newline at end of file\n"
	for _, tt := range []struct{ old, new, want string }{
		{"a", "a\n", "@@ -1 +1 @@\n-a\n" + mark + "+a\n"},
		{"a\n", "a", "@@ -1 +1 @@\n-a\n+a\n" + mark},
		{"a", "b", "@@ -1 +1 @@\n-a\n" + mark + "+b\n" + mark},
		{"y", "y\nz", "@@ -1 +1,2 @@\n-y\n" + mark + "+y\n+z\n" + mark},
		{"x\nb", "y\nb", "@@ -1,2 +1,2 @@\n-x\n+y\n b\n" + mark},
		{"a\nb\n", "a\r\nb\r\n", "@@ -1,2 +1,2 @@\n-a\n-b\n+a\r\n+b\r\n"},
		{"a", "a", ""},
		{"a\r\n", "a\r\n", ""},
	} {
		f := Compare(tt.old, tt.new, 3)
		if got := strings.TrimPrefix(f.String(), "--- a\n+++ b\n"); got != tt.want {
			t.Errorf("Compare(%q, %q) =\n%s\nwant\n%s", tt.old, tt.new, got, tt.want)
		}
		if tt.want == "" {
			continue
		}
		if again := parseOne(t, f.String()); !reflect.DeepEqual(again.Hunks, f.Hunks) {
			t.Errorf("Compare(%q, %q) does not survive String and Parse: %+v", tt.old, tt.new, again.Hunks)
		}
	}

	f := Compare("a\nb\nc", "A\nb\nc", 0)
	if g := f.Gaps(); !f.Unchanged(g[1])[1].NoNewline {
		t.Error("an unchanged last line does not say it has no line feed")
	}
}

func TestParseKeepsCarriageReturns(t *testing.T) {
	// The patch ends in a carriage return with no line feed after it.
	for _, patch := range []string{
		"--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\r",
		"@@ -1,7 +1,8 @@\n\n\n\n\n+\n\n\n-\n+\r",
	} {
		f := parseOne(t, patch)
		ls := f.Hunks[0].Lines
		if l := ls[len(ls)-1]; !strings.HasSuffix(l.Text, "\r") {
			t.Errorf("last line of %q = %q", patch, l.Text)
		}
		if again := parseOne(t, f.String()); !reflect.DeepEqual(again.Hunks, f.Hunks) {
			t.Errorf("%q does not survive String and Parse", patch)
		}
	}
	f := parseOne(t, "diff --git a/x b/x\r\n--- a/x\r\n+++ b/x\r\n@@ -1 +1 @@ f()\r\n-a\r\n+b\r\n")
	if f.OldName != "x" || f.NewName != "x" || f.Hunks[0].Section != "f()" || f.Hunks[0].Lines[0].Text != "a\r" {
		t.Errorf("CRLF patch = %+v", f)
	}
}

// fileList describes files by name, flags and counts of hunks.
func fileList(files []*File) string {
	var out []string
	for _, f := range files {
		d := f.OldName + ">" + f.NewName
		if f.Binary {
			d += " binary"
		}
		if f.Combined {
			d += " combined"
		}
		out = append(out, d+" "+strconv.Itoa(len(f.Hunks)))
	}
	return strings.Join(out, "; ")
}

func TestParseFiles(t *testing.T) {
	const hunk = "@@ -1 +1 @@\n-a\n+b\n"
	const ccHunk = "@@@ -1,1 -1,1 +1,1 @@@\n- a\n -b\n++c\n--- x\n+++ y\n"
	for _, tt := range []struct{ name, patch, want string }{
		{"combined", "diff --cc one.go\nindex 1,2..3\n--- a/one.go\n+++ b/one.go\n" + ccHunk +
			"diff --combined two.go\n--- a/two.go\n+++ b/two.go\n" + ccHunk +
			"diff --git a/x b/x\n--- a/x\n+++ b/x\n" + hunk, "one.go>one.go combined 0; two.go>two.go combined 0; x>x 1"},
		{"rename then combined", "diff --git a/old b/new\nrename from old\nrename to new\ndiff --cc x.go\n--- a/x.go\n+++ b/x.go\n" + ccHunk, "old>new 0; x.go>x.go combined 0"},
		{"headers without hunks", "--- a/x\n+++ b/x\n--- a/y\n+++ b/y\n" + hunk, "x>x 0; y>y 1"},
		{"GNU binary", "diff -ru a/x.txt b/x.txt\n--- a/x.txt\t2024\n+++ b/x.txt\t2024\n" + hunk + "Binary files a/img.png and b/img.png differ\n--- a/z\n+++ b/z\n" + hunk, "x.txt>x.txt 1; img.png>img.png binary 0; z>z 1"},
		{"GNU binary with and", "Binary files a/x and y and b/x and y differ\n", "x and y>x and y binary 0"},
		{"git binary added", "diff --git a/x b/x\nnew file mode 100644\nBinary files /dev/null and b/x differ\n", ">x binary 0"},
		{"git binary patch", "diff --git a/x.bin b/x.bin\nindex 1..2 100644\nGIT binary patch\nliteral 3\nKcmZQzWMT{e00031\n\n", "x.bin>x.bin binary 0"},
		{"quoted", `diff --git "a/sp ace\tx.go" "b/sp ace\tx.go"` + "\n" + `--- "a/sp ace\tx.go"` + "\n" + `+++ "b/sp ace\tx.go"` + "\n" + hunk, "sp ace\tx.go>sp ace\tx.go 1"},
		{"quoted second", `diff --git a/x "b/t\303\244"` + "\n", "x>tä 0"},
		{"quoted rename", `diff --git "a/t\303\244.go" "b/t\303\244 2.go"` + "\n" + `rename from "t\303\244.go"` + "\n" + `rename to "t\303\244 2.go"` + "\n", "tä.go>tä 2.go 0"},
		{"rename with spaces", "diff --git a/old name.go b/new name.go\nrename from old name.go\nrename to new name.go\n", "old name.go>new name.go 0"},
		{"name holding b/", "diff --git a/x b/y b/x b/y\nold mode 100644\nnew mode 100755\n", "x b/y>x b/y 0"},
		{"other prefixes", "diff --git i/x w/x\n--- i/x\n+++ w/x\n" + hunk, "x>x 1"},
		{"no prefixes", "diff --git src/x.go src/x.go\n--- src/x.go\n+++ src/x.go\n" + hunk, "src/x.go>src/x.go 1"},
		{"no prefixes or directory", "diff --git x.go x.go\n--- x.go\n+++ x.go\n" + hunk, "x.go>x.go 1"},
		{"no prefixes, renamed", "diff --git src/x.go src/y.go\nrename from src/x.go\nrename to src/y.go\n", "src/x.go>src/y.go 0"},
		{"@@ in the message", "Subject: x\n\n@@ is the hunk marker\n---\n\ndiff --git a/x b/x\n--- a/x\n+++ b/x\n" + hunk, "x>x 1"},
		{"empty added", "diff --git a/e b/e\nnew file mode 100644\nindex 0000000..e69de29\n", ">e 0"},
		{"empty deleted", "diff --git a/e b/e\ndeleted file mode 100644\nindex e69de29..0000000\n", "e> 0"},
		{"no --- lines", "diff --git a/x b/x\n" + hunk, "x>x 1"},
		{"prose in the message", "Subject: [PATCH] x\n\n--- not a header, just prose\n---\n x | 2 +-\n\ndiff --git a/x b/x\n--- a/x\n+++ b/x\n" + hunk, "x>x 1"},
	} {
		files, err := Parse(tt.patch)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got := fileList(files); got != tt.want {
			t.Errorf("%s: files %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestStringNames(t *testing.T) {
	f := Compare("a\n", "b\n", 3)
	for _, tt := range []struct{ old, new, want string }{
		{"", "", "--- a\n+++ b\n"},
		{"", "x", "--- /dev/null\n+++ b/x\n"},
		{"x", "", "--- a/x\n+++ /dev/null\n"},
		{"a\tb", "a b", "diff --git \"a/a\\tb\" b/a b\nrename from \"a\\tb\"\nrename to a b\n--- \"a/a\\tb\"\n+++ b/a b\n"},
		{"a\x01b", "a\x01b", "--- \"a/a\\001b\"\n+++ \"b/a\\001b\"\n"},
	} {
		f.OldName, f.NewName = tt.old, tt.new
		if got := f.String(); !strings.HasPrefix(got, tt.want) {
			t.Errorf("names %q, %q give\n%s", tt.old, tt.new, got)
		}
		if again := parseOne(t, f.String()); tt.old+tt.new != "" && (again.OldName != tt.old || again.NewName != tt.new) {
			t.Errorf("names %q, %q read back as %q, %q", tt.old, tt.new, again.OldName, again.NewName)
		}
	}
}

func TestSectionEndsOnARune(t *testing.T) {
	line := "f" + strings.Repeat("y", 78) + "é tail"
	f := Compare(line+"\n1\n2\n3\n", line+"\n1\n2\nX\n", 1)
	if got, want := f.Hunks[0].Section, line[:79]; got != want {
		t.Errorf("section = %q, want %q", got, want)
	}
	f = Compare("f() {  \r\n1\r\n2\r\n", "f() {  \r\n1\r\nX\r\n", 0)
	if got := f.Hunks[0].Section; got != "f() {" {
		t.Errorf("section = %q", got)
	}
}

func TestVersion(t *testing.T) {
	f := parseOne(t, "@@ -1 +1 @@\n-a\n+b\n")
	v := f.Version()
	f.SetOld("a\n")
	if f.Version() == v {
		t.Error("SetOld kept the version")
	}
	v = f.Version()
	f.Touch()
	if f.Version() == v {
		t.Error("Touch kept the version")
	}
}

func TestWordsUnicode(t *testing.T) {
	for _, tt := range []struct{ a, b, ra, rb string }{
		{"x := \"你好世界\"", "x := \"你好地界\"", "世", "地"},
		{"日本語のテキストです", "日本語のテキストでした", "す", "した"},
		{"안녕하세요", "안녕하시요", "세", "시"},
		{"see 👨‍👩‍👧 here", "see 👨‍👩‍👦 here", "👨‍👩‍👧", "👨‍👩‍👦"},
		{"go 🇩🇪🇫🇷 now", "go 🇩🇪🇫🇮 now", "🇫🇷", "🇫🇮"},
		{"thumbs 👍🏻", "thumbs 👍🏿", "👍🏻", "👍🏿"},
		{"one\u00a0two\u00a0six", "one\u00a0ten\u00a0six", "two", "ten"},
		{"one—two—six", "one—ten—six", "two", "ten"},
		{"name cafe\u0301 x", "name cafe x", "cafe\u0301", "cafe"},
		{"имя = старое", "имя = новое x", "старое", "новое x"},
		{"line\r", "line", "\r", ""},
	} {
		ra, rb := Words(tt.a, tt.b)
		cut := func(s string, rs []Range) string {
			var out []string
			for _, r := range rs {
				out = append(out, s[r.Start:r.End])
			}
			return strings.Join(out, "|")
		}
		if ga, gb := cut(tt.a, ra), cut(tt.b, rb); ga != tt.ra || gb != tt.rb {
			t.Errorf("Words(%q, %q) = %q, %q; want %q, %q", tt.a, tt.b, ga, gb, tt.ra, tt.rb)
		}
	}
}

func TestLongLinesGetNoHighlights(t *testing.T) {
	long := strings.Repeat("x,", maxWordLine/2)
	if l := Compare(long[2:]+"a\n", long[2:]+"b\n", 0).Hunks[0].Lines; l[0].Changed == nil || l[1].Changed == nil {
		t.Error("a line within the limit has no highlights")
	}
	if l := Compare(long+"a\n", long+"b\n", 0).Hunks[0].Lines; l[0].Changed != nil || l[1].Changed != nil {
		t.Error("a line over the limit has highlights")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(gitPatch)
	f.Add("@@ -1,2 +1,2 @@\n x\n-y\n+z\n")
	f.Add("diff --cc a.go\n--- a/a.go\n+++ b/a.go\n@@@ -1,1 -1,1 +1,1 @@@\n- a\n++c\n")
	f.Add("Binary files a/x and b/x differ\n")
	f.Fuzz(func(t *testing.T, s string) {
		files, err := Parse(s)
		if err != nil {
			return
		}
		for _, f := range files {
			if len(f.Hunks) == 0 {
				continue
			}
			if f.Binary || f.Combined {
				t.Fatalf("a binary or combined file has hunks\n%s", f)
			}
			again, err := Parse(f.String())
			if err != nil {
				t.Fatalf("reparse: %v\n%s", err, f)
			}
			if len(again) != 1 || !reflect.DeepEqual(again[0].Hunks, f.Hunks) {
				t.Fatalf("reparse changed the hunks\n%s", f)
			}
			if f.OldName+f.NewName != "" && (again[0].OldName != f.OldName || again[0].NewName != f.NewName) {
				t.Fatalf("reparse changed the names %q, %q to %q, %q", f.OldName, f.NewName, again[0].OldName, again[0].NewName)
			}
		}
	})
}

func FuzzCompare(f *testing.F) {
	f.Add("a\nb\nc\n", "a\nc\nd", 3)
	f.Add("0", "\r", 0)
	f.Add("f() {\r\n1\r\n", "f() {\n1\n", 1)
	f.Fuzz(func(t *testing.T, old, new string, context int) {
		d := Compare(old, new, context%6)
		if (len(d.Hunks) == 0) != (old == new) {
			t.Fatalf("%d hunks for %q and %q", len(d.Hunks), old, new)
		}
		if old == new {
			return
		}
		again, err := Parse(d.String())
		if err != nil || len(again) != 1 || !reflect.DeepEqual(again[0].Hunks, d.Hunks) {
			t.Fatalf("reparse: %v\n%s", err, d)
		}
		got, err := again[0].Apply(SplitLines(old))
		if err != nil || !slices.Equal(got, SplitLines(new)) {
			t.Fatalf("applying gives %q, %v\n%s", got, err, d)
		}
	})
}

func FuzzWords(f *testing.F) {
	f.Add("a b c", "a x c")
	f.Add("👨‍👩‍👧 é 世界", "👨‍👩‍👦 e\u0301 世")
	f.Fuzz(func(t *testing.T, a, b string) {
		ra, rb := Words(a, b)
		check := func(s string, rs []Range) {
			prev := -1
			for _, r := range rs {
				if r.Start <= prev || r.Start >= r.End || r.End > len(s) {
					t.Fatalf("ranges %v of %q", rs, s)
				}
				if utf8.ValidString(s) && !utf8.ValidString(s[r.Start:r.End]) {
					t.Fatalf("range %v of %q splits a rune", r, s)
				}
				prev = r.End
			}
		}
		check(a, ra)
		check(b, rb)
	})
}

func TestApplyToTooLittle(t *testing.T) {
	f := parseOne(t, "--- a/x\n+++ b/x\n@@ -1,4 +0,0 @@\n-a\n-b\n-c\n-d\n")
	if _, err := f.Apply([]string{"a"}); err != ErrMismatch {
		t.Errorf("got %v", err)
	}
}
