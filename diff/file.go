package diff

import (
	"errors"
	"strconv"
	"strings"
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
	// Text is the line without its line ending.
	Text string
	// Changed are the parts of Text that differ from the line it replaced
	// or was replaced by, for a removed or added line paired with one on the
	// other side. It is nil when the pair has too little in common.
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

	old    []string
	hasOld bool
}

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
	return out
}

// SetOld gives a parsed file its old text, so the unchanged lines between
// its hunks can be shown. [Compare] sets it already.
func (f *File) SetOld(text string) { f.old, f.hasOld = SplitLines(text), true }

// SplitLines splits s into lines without their line endings. A final line
// ending does not start another line, and a carriage return before a line
// feed is dropped.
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
		l := s[:i]
		if n := len(l); n > 0 && l[n-1] == '\r' {
			l = l[:n-1]
		}
		lines = append(lines, l)
		s = s[i+1:]
	}
	return lines
}

// DefaultContext is the number of unchanged lines [Compare] keeps around
// each change when given a negative context, as git does.
const DefaultContext = 3

// Compare diffs two versions of a text line by line and returns them as a
// [File] with context unchanged lines around each change; hunks closer than
// twice that merge into one. A negative context means [DefaultContext].
// Changed line pairs get word highlights.
func Compare(old, new string, context int) *File {
	if context < 0 {
		context = DefaultContext
	}
	a, b := SplitLines(old), SplitLines(new)
	f := &File{old: a, hasOld: true}
	es := Edits(a, b)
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
			h.Lines = append(h.Lines, Line{Kind: Context, Old: k + 1, New: k - es[i].A + es[i].B + 1, Text: a[k]})
		}
		for ; i < len(es); i++ {
			e := es[i]
			if e.Op == Delete {
				for k := e.A; k < e.A+e.N; k++ {
					h.Lines = append(h.Lines, Line{Kind: Removed, Old: k + 1, Text: a[k]})
				}
				f.Removed += e.N
				continue
			}
			if e.Op == Insert {
				for k := e.B; k < e.B+e.N; k++ {
					h.Lines = append(h.Lines, Line{Kind: Added, New: k + 1, Text: b[k]})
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
				h.Lines = append(h.Lines, Line{Kind: Context, Old: e.A + k + 1, New: e.B + k + 1, Text: a[e.A+k]})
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

// section finds the nearest line before line index at (from 0) that starts
// with a letter, underscore or dollar sign, as git does for the text after
// a hunk's @@. It scans back only to stop, where the previous search ended,
// and returns prev when nothing newer is found.
func section(a []string, at, stop int, prev string) (string, int) {
	for k := at - 1; k >= stop; k-- {
		if l := a[k]; l != "" {
			if c := l[0]; c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				if len(l) > 80 {
					l = l[:80]
				}
				return l, max(at, stop)
			}
		}
	}
	return prev, max(at, stop)
}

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
			r.Changed, a.Changed = Words(r.Text, a.Text)
		}
		i = j
	}
}

// ErrMismatch is returned by [File.Apply] when the text does not match the
// diff's context and removed lines.
var ErrMismatch = errors.New("diff: text does not match the hunk")

// Apply applies the file's hunks to the lines of its old text and returns
// the lines of the new text.
func (f *File) Apply(old []string) ([]string, error) {
	out := make([]string, 0, len(old)+f.Added-f.Removed)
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

// String returns the file as a unified diff, with --- and +++ headers and
// its hunks, as [Parse] reads it.
func (f *File) String() string {
	var b strings.Builder
	side := func(prefix, dir, name string) {
		b.WriteString(prefix)
		if name == "" {
			b.WriteString("/dev/null")
		} else {
			b.WriteString(dir)
			b.WriteString(name)
		}
		b.WriteByte('\n')
	}
	side("--- ", "a/", f.OldName)
	side("+++ ", "b/", f.NewName)
	for i := range f.Hunks {
		h := &f.Hunks[i]
		b.WriteString(h.Header())
		b.WriteByte('\n')
		for _, l := range h.Lines {
			b.WriteByte(" -+"[l.Kind])
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}
