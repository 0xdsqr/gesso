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
//
// A file starts at a diff --git line, or at a --- line directly followed by
// a +++ line, and takes its names from git's headers when it has them: the
// rename and copy lines, new and deleted file modes and quoted paths. Binary
// files, from git or diff -r, have no hunks. Combined diffs of merges (diff
// --cc) are listed with [File.Combined] set but their hunks are skipped.
// Hunk lines keep a carriage return before their line feed, and header
// lines drop it.
func Parse(patch string) ([]*File, error) {
	var (
		files    []*File
		f        *File
		h        *Hunk
		last     *Line
		rem, add int
		// git is set when f began at a diff --git or diff --cc line; sure
		// when its names came from a header git writes them in exactly;
		// paired once its --- and +++ lines are read; skip while lines of a
		// combined diff are passed over.
		git, sure, paired, skip bool
	)
	start := func() {
		f = &File{}
		files = append(files, f)
		git, sure, paired, skip = false, false, false, false
	}
	finish := func() {
		pairWords(h.Lines)
		h = nil
	}
	lines := SplitLines(patch)
	for n := 0; n < len(lines); n++ {
		l := lines[n]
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
				if last != nil {
					last.NoNewline = true
				}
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
			last = &h.Lines[len(h.Lines)-1]
			if rem == 0 && add == 0 {
				finish()
			}
			continue
		}
		if l != "" && l[0] == '\\' {
			// "\ No newline at end of file" after a hunk's last line.
			if last != nil {
				last.NoNewline = true
			}
			continue
		}
		last = nil
		l = strings.TrimRight(l, "\r")
		if skip && !strings.HasPrefix(l, "diff ") {
			continue
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			start()
			git = true
			f.OldName, f.NewName, sure = gitNames(l[len("diff --git "):])
		case strings.HasPrefix(l, "diff --cc "), strings.HasPrefix(l, "diff --combined "):
			start()
			git, sure = true, true
			f.Combined = true
			_, p, _ := strings.Cut(l[len("diff --"):], " ")
			f.OldName = unquote(p)
			f.NewName = f.OldName
		case strings.HasPrefix(l, "--- ") && n+1 < len(lines) && strings.HasPrefix(lines[n+1], "+++ "):
			if f == nil || paired || len(f.Hunks) > 0 || f.Binary {
				start()
			}
			paired = true
			n++
			o, nw := name(l[len("--- "):], "a/"), name(strings.TrimRight(lines[n], "\r")[len("+++ "):], "b/")
			if sure {
				// The header named the file already; /dev/null still says
				// a side is missing.
				if o == "" {
					f.OldName = ""
				}
				if nw == "" {
					f.NewName = ""
				}
			} else {
				f.OldName, f.NewName = o, nw
			}
		case f != nil && git && len(f.Hunks) == 0 && !paired && gitHeader(f, l, &sure):
		case isBinaryLine(l):
			o, nw := binaryNames(l[len(binaryStart) : len(l)-len(binaryEnd)])
			if f == nil || !git || paired || len(f.Hunks) > 0 || f.Binary {
				// diff -r gives a binary file no header of its own.
				start()
				f.OldName, f.NewName = o, nw
			} else {
				if o == "" {
					f.OldName = ""
				}
				if nw == "" {
					f.NewName = ""
				}
			}
			f.Binary = true
		case strings.HasPrefix(l, "@@@") && f != nil && f.Combined:
			skip = true
		case strings.HasPrefix(l, "@@ -"):
			if f == nil || f.Binary || f.Combined {
				start()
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

// gitHeader reads one of the extended header lines git writes between diff
// --git and the file's --- line, setting f's names and binary flag. It
// reports whether l was one.
func gitHeader(f *File, l string, sure *bool) bool {
	switch {
	case strings.HasPrefix(l, "rename from "):
		f.OldName, *sure = unquote(l[len("rename from "):]), true
	case strings.HasPrefix(l, "rename to "):
		f.NewName, *sure = unquote(l[len("rename to "):]), true
	case strings.HasPrefix(l, "copy from "):
		f.OldName, *sure = unquote(l[len("copy from "):]), true
	case strings.HasPrefix(l, "copy to "):
		f.NewName, *sure = unquote(l[len("copy to "):]), true
	case strings.HasPrefix(l, "new file mode "):
		f.OldName = ""
	case strings.HasPrefix(l, "deleted file mode "):
		f.NewName = ""
	case l == "GIT binary patch":
		f.Binary = true
	default:
		return false
	}
	return true
}

// gitNames reads the two paths of a diff --git line, "a/x b/x", dropping
// their first directory, as git does: quoted paths are unquoted, and
// unquoted ones are split where both halves name the same file, which
// works for paths with spaces. It reports whether it found such a split;
// when it did not, as for a rename of a path with spaces, it guesses at the
// first " b/" and the rename lines or --- and +++ lines that follow give
// the names.
func gitNames(s string) (old, new string, sure bool) {
	if half := len(s) / 2; len(s)%2 == 1 && s[half] == ' ' && s[:half] == s[half+1:] {
		// With diff.noprefix set there is no first directory to drop.
		n := unquote(s[:half])
		return n, n, true
	}
	if strings.HasPrefix(s, `"`) {
		q, err := strconv.QuotedPrefix(s)
		if err == nil && strings.HasPrefix(s[len(q):], " ") {
			a, _ := strconv.Unquote(q)
			b := s[len(q)+1:]
			if strings.HasPrefix(b, `"`) {
				q2, err := strconv.QuotedPrefix(b)
				if err != nil || len(q2) != len(b) {
					return "", "", false
				}
				b, _ = strconv.Unquote(q2)
			}
			return dropDir(a), dropDir(b), true
		}
		return "", "", false
	}
	if i := strings.LastIndex(s, ` "`); i >= 0 && strings.HasSuffix(s, `"`) {
		if q, err := strconv.QuotedPrefix(s[i+1:]); err == nil && len(q) == len(s)-i-1 {
			b, _ := strconv.Unquote(q)
			return dropDir(s[:i]), dropDir(b), true
		}
	}
	// Find the space where what follows, after its first directory,
	// matches what precedes it after its own: name = s[a:sp] and, from the
	// slash at sl after sp, s[sl+1:] must equal it. Since name grows with sp
	// and the tail shrinks, a single pass finds the one split that fits.
	a := strings.IndexByte(s, '/') + 1
	if a > 0 {
		sl := a - 1
		for sp := a; sp < len(s); sp++ {
			if s[sp] != ' ' {
				continue
			}
			if sl <= sp {
				k := strings.IndexByte(s[sp+1:], '/')
				if k < 0 {
					break
				}
				sl = sp + 1 + k
			}
			if strings.IndexByte(s[sp+1:sl], ' ') >= 0 {
				continue
			}
			if name := s[a:sp]; len(s)-sl-1 == len(name) && name != "" && s[sl+1:] == name {
				return name, name, true
			}
		}
	}
	if i := strings.Index(s, " b/"); i >= 0 {
		return strings.TrimPrefix(s[:i], "a/"), s[i+3:], false
	}
	return "", "", false
}

// dropDir drops the first directory of a path, the a/ or b/ of git's names.
func dropDir(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// binaryStart and binaryEnd surround the names in the line diff and git
// write for a binary file.
const (
	binaryStart = "Binary files "
	binaryEnd   = " differ"
)

// isBinaryLine reports whether l says that two binary files differ.
func isBinaryLine(l string) bool {
	return len(l) > len(binaryStart)+len(binaryEnd) && strings.HasPrefix(l, binaryStart) && strings.HasSuffix(l, binaryEnd)
}

// binaryNames reads the two paths of "Binary files X and Y differ", given
// "X and Y". Paths may contain " and ": a side that is /dev/null, or
// halves that name the same file, settle where to split; otherwise the
// first " and " does.
func binaryNames(s string) (old, new string) {
	const sep = " and "
	at := -1
	switch half := (len(s) - len(sep)) / 2; {
	case strings.HasPrefix(s, "/dev/null"+sep):
		at = len("/dev/null")
	case strings.HasSuffix(s, sep+"/dev/null"):
		at = len(s) - len(sep+"/dev/null")
	case half > 0 && (len(s)-len(sep))%2 == 0 && s[half:half+len(sep)] == sep && dropDir(s[:half]) == dropDir(s[half+len(sep):]):
		at = half
	default:
		at = strings.Index(s, sep)
	}
	if at < 0 {
		return name(s, "a/"), name(s, "b/")
	}
	return name(s[:at], "a/"), name(s[at+len(sep):], "b/")
}

// unquote reads a path git may have quoted, as in a rename line.
func unquote(s string) string {
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	return s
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
	h.Section = strings.TrimRight(strings.TrimPrefix(rest[end+3:], " "), sectionSpace)
	return h, nil
}

// span parses "start,count" or "start", whose count is 1. Only an empty
// range starts at line 0.
func span(s string) (start, count int, err error) {
	count = 1
	if a, b, ok := strings.Cut(s, ","); ok {
		s = a
		if count, err = strconv.Atoi(b); err != nil {
			return 0, 0, err
		}
	}
	if start, err = strconv.Atoi(s); err != nil || start < 0 || count < 0 || start == 0 && count != 0 {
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
