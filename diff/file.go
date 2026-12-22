package diff

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is what a [Line] of a hunk is.
type Kind uint8

const (
	// Context is an unchanged line, shown for its surroundings.
	Context Kind = iota
	// Removed is a line of the old text that is not in the new one.
	Removed
	// Added is a line of the new text that was not in the old one.
	Added
)

// Line is one line of a [Hunk].
type Line struct {
	// Kind says whether the line was kept, removed or added.
	Kind Kind
	// Old and New are the line's numbers in the old and new texts, from 1,
	// or 0 on the side the line is not in.
	Old, New int
	// Text is the line without its line feed. A carriage return before the
	// line feed is kept, so a change of line endings is a change of text.
	Text string
	// NoNewline is set on the last line of a text that does not end with a
	// line feed, which a unified diff marks with "\ No newline at end of
	// file". On a context line it holds for both texts.
	NoNewline bool
	// Changed are the parts of Text that differ from the line it replaced
	// or was replaced by, for a removed or added line paired with one on the
	// other side. It is nil when the pair has too little in common, or when
	// either line is longer than 16 KiB, as in minified files.
	Changed []Range
}

// Hunk is a run of changes with the unchanged lines around them, as between
// two @@ lines of a unified diff.
type Hunk struct {
	// OldStart and OldCount are the first line and number of lines the hunk
	// covers in the old text; NewStart and NewCount the same in the new text.
	// As in a unified diff, a side with no lines starts at the line before
	// the hunk.
	OldStart, OldCount, NewStart, NewCount int
	// Section is the text after the second @@, such as the enclosing
	// function's first line.
	Section string
	// Lines are the hunk's context, removed and added lines in order.
	Lines []Line
}

// Header returns the hunk's @@ line, such as "@@ -12,7 +12,9 @@ func main() {".
func (h *Hunk) Header() string {
	var b strings.Builder
	b.WriteString("@@ -")
	writeRange(&b, h.OldStart, h.OldCount)
	b.WriteString(" +")
	writeRange(&b, h.NewStart, h.NewCount)
	b.WriteString(" @@")
	if h.Section != "" {
		b.WriteByte(' ')
		b.WriteString(h.Section)
	}
	return b.String()
}

func writeRange(b *strings.Builder, start, count int) {
	b.WriteString(strconv.Itoa(start))
	if count != 1 {
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(count))
	}
}

// oldFrom and newFrom return the first line the hunk covers or, for a side
// with no lines, the line it comes before.
func (h *Hunk) oldFrom() int {
	if h.OldCount == 0 {
		return h.OldStart + 1
	}
	return h.OldStart
}

func (h *Hunk) newFrom() int {
	if h.NewCount == 0 {
		return h.NewStart + 1
	}
	return h.NewStart
}

// File is the difference between two versions of one file: its hunks and
// how many lines were added and removed. Get one from [Compare] or [Parse].
type File struct {
	// OldName and NewName are the file's paths before and after, or "" for
	// a side that does not exist, as for a new or deleted file.
	OldName, NewName string
	// Hunks are the changed regions in order.
	Hunks []Hunk
	// Added and Removed count the added and removed lines.
	Added, Removed int
	// Binary is set for a binary file, which has no hunks.
	Binary bool
	// Combined is set for a combined diff of a merge (diff --cc), whose
	// @@@ hunks [Parse] does not read, so it has none.
	Combined bool

	old     []string
	hasOld  bool
	oldNoNL bool
	version uint64
}

// Version counts the changes made to the file through [File.SetOld] and
// [File.Touch]. A view showing the file compares it with the version it last
// drew to know when to rebuild.
func (f *File) Version() uint64 { return f.version }

// Touch records that the file was changed in place, such as by editing its
// Hunks, so views showing it rebuild.
func (f *File) Touch() { f.version++ }

// Gap is a run of unchanged lines between hunks, or before the first or
// after the last.
type Gap struct {
	// Old and New are the run's first line in the old and new texts, from 1.
	Old, New int
	// Count is the number of lines in the run.
	Count int
}

// Gaps returns the unchanged runs around the hunks: Gaps()[i] comes before
// Hunks[i], and the last entry follows the last hunk. Runs can be empty. The
// run after the last hunk is known only when the old text is (see
// [File.SetOld]); otherwise it is empty.
func (f *File) Gaps() []Gap {
	gaps := make([]Gap, 0, len(f.Hunks)+1)
	o, n := 1, 1
	for i := range f.Hunks {
		h := &f.Hunks[i]
		gaps = append(gaps, Gap{Old: o, New: n, Count: max(h.oldFrom()-o, 0)})
		o, n = h.oldFrom()+h.OldCount, h.newFrom()+h.NewCount
	}
	tail := 0
	if f.hasOld {
		tail = max(len(f.old)-o+1, 0)
	}
	return append(gaps, Gap{Old: o, New: n, Count: tail})
}

// Expandable reports whether the unchanged lines of gaps can be shown with
// [File.Unchanged], because the old text is known.
func (f *File) Expandable() bool { return f.hasOld }

// Unchanged returns the lines of g as context lines, or nil when the old
// text is not known.
func (f *File) Unchanged(g Gap) []Line {
	if !f.hasOld || g.Count <= 0 || g.Old < 1 || g.Old-1+g.Count > len(f.old) {
		return nil
	}
	out := make([]Line, g.Count)
	for i := range out {
		out[i] = Line{Kind: Context, Old: g.Old + i, New: g.New + i, Text: f.old[g.Old-1+i]}
	}
	if f.oldNoNL && g.Old-1+g.Count == len(f.old) {
		out[len(out)-1].NoNewline = true
	}
	return out
}

// SetOld gives a parsed file its old text, so the unchanged lines between
// its hunks can be shown, and advances its [File.Version]. [Compare] sets it
// already.
func (f *File) SetOld(text string) {
	f.old, f.hasOld, f.oldNoNL = SplitLines(text), true, !endsLine(text)
	f.version++
}

// SplitLines splits s into lines at each line feed, without the line feed.
// A final line feed does not start another line. Carriage returns are kept,
// so a line of a CRLF text ends with one; lines with different endings are
// different lines, as git compares them.
func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := make([]string, 0, strings.Count(s, "\n")+1)
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i])
		s = s[i+1:]
	}
	return lines
}

// endsLine reports whether s is empty or ends with a line feed, so that its
// last line is complete.
func endsLine(s string) bool { return s == "" || s[len(s)-1] == '\n' }

// DefaultContext is the number of unchanged lines [Compare] keeps around
// each change when given a negative context, as git does.
const DefaultContext = 3

// Compare diffs two versions of a text line by line and returns them as a
// [File] with context unchanged lines around each change; hunks closer than
// twice that merge into one. A negative context means [DefaultContext].
// Changed line pairs get word highlights. A last line without a line feed
// differs from the same line with one, so adding or removing the final
// newline, or changing CRLF line endings to LF, shows as a change.
func Compare(old, new string, context int) *File {
	if context < 0 {
		context = DefaultContext
	}
	a, b := SplitLines(old), SplitLines(new)
	aNL, bNL := endsLine(old), endsLine(new)
	f := &File{old: a, hasOld: true, oldNoNL: !aNL}
	ia, ib, n := intern(a, b)
	// A last line without a line feed matches only the other text's last
	// line, and only when that one has no line feed either.
	la, lb := len(ia)-1, len(ib)-1
	switch {
	case !aNL && !bNL && a[la] == b[lb]:
		ia[la], ib[lb] = n, n
	default:
		if !aNL {
			ia[la] = n
		}
		if !bNL {
			ib[lb] = n + 1
		}
	}
	es := script(ia, ib)
	noNL := func(k, last int, nl bool) bool { return !nl && k == last }
	sec, scanned := "", 0
	for i := 0; i < len(es); i++ {
		if es[i].Op == Equal {
			continue
		}
		lead := 0
		if i > 0 {
			lead = min(context, es[i-1].N)
		}
		h := Hunk{OldStart: es[i].A - lead + 1, NewStart: es[i].B - lead + 1}
		sec, scanned = section(a, h.OldStart-1, scanned, sec)
		h.Section = sec
		for k := es[i].A - lead; k < es[i].A; k++ {
			h.Lines = append(h.Lines, Line{Kind: Context, Old: k + 1, New: k - es[i].A + es[i].B + 1, Text: a[k], NoNewline: noNL(k, la, aNL)})
		}
		for ; i < len(es); i++ {
			e := es[i]
			if e.Op == Delete {
				for k := e.A; k < e.A+e.N; k++ {
					h.Lines = append(h.Lines, Line{Kind: Removed, Old: k + 1, Text: a[k], NoNewline: noNL(k, la, aNL)})
				}
				f.Removed += e.N
				continue
			}
			if e.Op == Insert {
				for k := e.B; k < e.B+e.N; k++ {
					h.Lines = append(h.Lines, Line{Kind: Added, New: k + 1, Text: b[k], NoNewline: noNL(k, lb, bNL)})
				}
				f.Added += e.N
				continue
			}
			last := i == len(es)-1
			keep := e.N
			if last || e.N > 2*context {
				keep = min(e.N, context)
			}
			for k := range keep {
				o := e.A + k
				h.Lines = append(h.Lines, Line{Kind: Context, Old: o + 1, New: e.B + k + 1, Text: a[o], NoNewline: noNL(o, la, aNL)})
			}
			if keep < e.N || last {
				break
			}
		}
		h.count()
		pairWords(h.Lines)
		f.Hunks = append(f.Hunks, h)
	}
	return f
}

// maxSection is the most bytes of a line [Compare] keeps as a hunk's
// section, as git does.
const maxSection = 80

// section finds the nearest line before line index at (from 0) that starts
// with a letter, underscore or dollar sign, as git does for the text after
// a hunk's @@. It scans back only to stop, where the previous search ended,
// and returns prev when nothing newer is found.
func section(a []string, at, stop int, prev string) (string, int) {
	for k := at - 1; k >= stop; k-- {
		if l := a[k]; l != "" {
			if c := l[0]; c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				return sectionText(l), max(at, stop)
			}
		}
	}
	return prev, max(at, stop)
}

// sectionText cuts l to at most maxSection bytes, backing off to the start
// of a rune, and drops spaces and carriage returns from its end, as git
// does and as [Parse] reads a hunk header back.
func sectionText(l string) string {
	if len(l) > maxSection {
		n := maxSection
		for n > 0 && !utf8.RuneStart(l[n]) {
			n--
		}
		l = l[:n]
	}
	return strings.TrimRight(l, sectionSpace)
}

// sectionSpace are the bytes trimmed from the end of a hunk's section.
const sectionSpace = " \t\r\v\f"

// count sets the hunk's line counts from its lines and, for a side with no
// lines, moves its start to the line before, as unified diffs write it.
func (h *Hunk) count() {
	h.OldCount, h.NewCount = 0, 0
	for _, l := range h.Lines {
		switch l.Kind {
		case Context:
			h.OldCount++
			h.NewCount++
		case Removed:
			h.OldCount++
		case Added:
			h.NewCount++
		}
	}
	if h.OldCount == 0 {
		h.OldStart--
	}
	if h.NewCount == 0 {
		h.NewStart--
	}
}

// maxWordLine is the longest line in bytes that gets word highlights. A
// line of a megabyte would take seconds to compare word by word.
const maxWordLine = 16 << 10

// pairWords pairs the removed and added lines of each change block in
// order, as a side-by-side view shows them, and sets their word highlights.
func pairWords(lines []Line) {
	for i := 0; i < len(lines); {
		if lines[i].Kind == Context {
			i++
			continue
		}
		j := i
		for j < len(lines) && lines[j].Kind != Context {
			j++
		}
		var rem, add []int
		for k := i; k < j; k++ {
			if lines[k].Kind == Removed {
				rem = append(rem, k)
			} else {
				add = append(add, k)
			}
		}
		for k := range min(len(rem), len(add)) {
			r, a := &lines[rem[k]], &lines[add[k]]
			if len(r.Text) <= maxWordLine && len(a.Text) <= maxWordLine {
				r.Changed, a.Changed = Words(r.Text, a.Text)
			}
		}
		i = j
	}
}

// ErrMismatch is returned by [File.Apply] when the text does not match the
// diff's context and removed lines.
var ErrMismatch = errors.New("diff: text does not match the hunk")

// Apply applies the file's hunks to the lines of its old text and returns
// the lines of the new text. Lines are as [SplitLines] gives them; whether
// the texts end with a line feed is not checked.
func (f *File) Apply(old []string) ([]string, error) {
	out := make([]string, 0, max(len(old)+f.Added-f.Removed, 0))
	at := 0
	for i := range f.Hunks {
		h := &f.Hunks[i]
		from := h.oldFrom() - 1
		if from < at || from > len(old) {
			return nil, ErrMismatch
		}
		out = append(out, old[at:from]...)
		at = from
		for _, l := range h.Lines {
			switch l.Kind {
			case Context, Removed:
				if at >= len(old) || old[at] != l.Text {
					return nil, ErrMismatch
				}
				at++
				if l.Kind == Context {
					out = append(out, l.Text)
				}
			case Added:
				out = append(out, l.Text)
			}
		}
	}
	return append(out, old[at:]...), nil
}

// needsQuotes reports whether a path must be quoted in a diff header.
func needsQuotes(p string) bool {
	for i := 0; i < len(p); i++ {
		if c := p[i]; c < ' ' || c == 0x7f || c == '"' || c == '\\' {
			return true
		}
	}
	return false
}

// noNewline is the line a unified diff puts after a line that has no line
// feed.
const noNewline = "\\ No newline at end of file"

// quote returns a name in quotes, the way git writes and reads it: with
// octal escapes for bytes that have no short one.
func quote(name string) string {
	b := []byte{'"'}
	for i := range len(name) {
		switch c := name[i]; {
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		case c == '\n':
			b = append(b, `\n`...)
		case c == '\t':
			b = append(b, `\t`...)
		case c < 0x20 || c == 0x7F:
			b = fmt.Appendf(b, `\%03o`, c)
		default:
			b = append(b, c)
		}
	}
	return string(append(b, '"'))
}

// gitName returns the name as git writes it, in quotes only if it needs them.
func gitName(name string) string {
	if needsQuotes(name) {
		return quote(name)
	}
	return name
}

// String returns the file as a unified diff, with --- and +++ headers and
// its hunks, and git's lines for a rename if the names differ, as [Parse] reads it and git apply accepts it. Names get git's
// a/ and b/ prefixes, and are quoted when they hold control characters,
// quotes or backslashes. An empty name is /dev/null; when both names are
// empty, as for a [Compare] result nobody has named, the headers read
// "--- a" and "+++ b", as diff -u a b writes them.
func (f *File) String() string {
	var b strings.Builder
	side := func(prefix, dir, name string) {
		b.WriteString(prefix)
		switch {
		case name == "":
			b.WriteString("/dev/null")
		case needsQuotes(name):
			b.WriteString(quote(dir + name))
		default:
			b.WriteString(dir)
			b.WriteString(name)
		}
		b.WriteByte('\n')
	}
	if f.OldName == "" && f.NewName == "" {
		b.WriteString("--- a\n+++ b\n")
	} else {
		if f.OldName != "" && f.NewName != "" && f.OldName != f.NewName {
			// Without this git takes both names for the new one.
			b.WriteString("diff --git " + gitName("a/"+f.OldName) + " " + gitName("b/"+f.NewName) + "\n")
			b.WriteString("rename from " + gitName(f.OldName) + "\n")
			b.WriteString("rename to " + gitName(f.NewName) + "\n")
			if len(f.Hunks) == 0 {
				return b.String()
			}
		}
		side("--- ", "a/", f.OldName)
		side("+++ ", "b/", f.NewName)
	}
	for i := range f.Hunks {
		h := &f.Hunks[i]
		b.WriteString(h.Header())
		b.WriteByte('\n')
		for _, l := range h.Lines {
			b.WriteByte(" -+"[l.Kind])
			b.WriteString(l.Text)
			b.WriteByte('\n')
			if l.NoNewline {
				b.WriteString(noNewline)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}
