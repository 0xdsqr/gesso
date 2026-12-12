package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse reads a unified diff, such as the output of git diff or diff -u,
// and returns one [File] per file it changes. Lines outside the file headers
// and hunks, such as commit messages and index lines, are skipped. Changed
// line pairs get word highlights. The files' old texts are not known, so
// their unchanged runs cannot be expanded until [File.SetOld] is called.
func Parse(patch string) ([]*File, error) {
	var (
		files    []*File
		f        *File
		h        *Hunk
		rem, add int
	)
	finish := func() {
		pairWords(h.Lines)
		h = nil
	}
	for n, l := range SplitLines(patch) {
		if h != nil {
			kind := Context
			switch {
			case l == "" || l[0] == ' ':
				rem--
				add--
			case l[0] == '-':
				kind = Removed
				rem--
				f.Removed++
			case l[0] == '+':
				kind = Added
				add--
				f.Added++
			case l[0] == '\\':
				continue
			default:
				return nil, fmt.Errorf("diff: line %d: hunk ends early", n+1)
			}
			if rem < 0 || add < 0 {
				return nil, fmt.Errorf("diff: line %d: hunk is longer than its header says", n+1)
			}
			line := Line{Kind: kind}
			if l != "" {
				line.Text = l[1:]
			}
			if kind != Added {
				line.Old = h.oldFrom() + h.OldCount - rem - 1
			}
			if kind != Removed {
				line.New = h.newFrom() + h.NewCount - add - 1
			}
			h.Lines = append(h.Lines, line)
			if rem == 0 && add == 0 {
				finish()
			}
			continue
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			f = &File{}
			files = append(files, f)
			names := l[len("diff --git "):]
			if i := strings.Index(names, " b/"); i >= 0 {
				f.OldName, f.NewName = strings.TrimPrefix(names[:i], "a/"), names[i+3:]
			}
		case strings.HasPrefix(l, "--- "):
			if f == nil || len(f.Hunks) > 0 {
				f = &File{}
				files = append(files, f)
			}
			f.OldName = name(l[4:], "a/")
		case strings.HasPrefix(l, "+++ ") && f != nil:
			f.NewName = name(l[4:], "b/")
		case strings.HasPrefix(l, "rename from ") && f != nil:
			f.OldName = l[len("rename from "):]
		case strings.HasPrefix(l, "rename to ") && f != nil:
			f.NewName = l[len("rename to "):]
		case strings.HasPrefix(l, "Binary files ") && f != nil:
			f.Binary = true
		case strings.HasPrefix(l, "@@ "):
			if f == nil {
				f = &File{}
				files = append(files, f)
			}
			hk, err := header(l)
			if err != nil {
				return nil, fmt.Errorf("diff: line %d: %w", n+1, err)
			}
			f.Hunks = append(f.Hunks, hk)
			h = &f.Hunks[len(f.Hunks)-1]
			rem, add = h.OldCount, h.NewCount
			if rem == 0 && add == 0 {
				finish()
			}
		}
	}
	if h != nil {
		return nil, fmt.Errorf("diff: hunk %q is cut short", h.Header())
	}
	return files, nil
}

// header parses "@@ -a,b +c,d @@ section".
func header(l string) (Hunk, error) {
	rest := l[3:]
	end := strings.Index(rest, " @@")
	if end < 0 {
		return Hunk{}, fmt.Errorf("bad hunk header %q", l)
	}
	ranges := strings.Fields(rest[:end])
	if len(ranges) != 2 || !strings.HasPrefix(ranges[0], "-") || !strings.HasPrefix(ranges[1], "+") {
		return Hunk{}, fmt.Errorf("bad hunk header %q", l)
	}
	var h Hunk
	var err1, err2 error
	h.OldStart, h.OldCount, err1 = span(ranges[0][1:])
	h.NewStart, h.NewCount, err2 = span(ranges[1][1:])
	if err1 != nil || err2 != nil {
		return Hunk{}, fmt.Errorf("bad hunk header %q", l)
	}
	h.Section = strings.TrimPrefix(rest[end+3:], " ")
	return h, nil
}

// span parses "start,count" or "start", whose count is 1.
func span(s string) (start, count int, err error) {
	count = 1
	if a, b, ok := strings.Cut(s, ","); ok {
		s = a
		if count, err = strconv.Atoi(b); err != nil {
			return 0, 0, err
		}
	}
	if start, err = strconv.Atoi(s); err != nil || start < 0 || count < 0 {
		return 0, 0, fmt.Errorf("bad range %q", s)
	}
	return start, count, nil
}

// name reads a path from a ---/+++ line: it drops a trailing timestamp, a
// git a/ or b/ prefix, and quotes, and maps /dev/null to "".
func name(s, prefix string) string {
	if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	if s == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(s, prefix)
}
