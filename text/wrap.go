package text

import (
	"strings"

	"github.com/0xdsqr/gesso/internal/opentype"
)

type wrapKey struct {
	s     string
	width float32
	pre   bool
}

type truncKey struct {
	s, ellipsis string
	width       float32
}

const maxCachedWraps = 1024

// Wrap breaks s into lines no wider than width at spaces and tabs, collapsing
// runs of them into one space; other spaces, such as no-break spaces, do not
// break. Newlines, with or without a carriage return before them, start new
// lines, and a word wider than width is broken between characters. The
// result is cached and shared; do not modify it.
func (fc *Face) Wrap(s string, width float32) []string { return fc.cachedWrap(s, width, false) }

// WrapPre breaks s at newlines, dropping a carriage return before each, and
// then between characters wherever a line is wider than width, keeping all
// spaces and tabs, as for logs and code. Tabs are kept in the lines and
// measured and drawn to the next tab stop, as everywhere else. The result is
// cached and shared; do not modify it.
func (fc *Face) WrapPre(s string, width float32) []string { return fc.cachedWrap(s, width, true) }

func (fc *Face) cachedWrap(s string, width float32, pre bool) []string {
	k := wrapKey{s, width, pre}
	if l, ok := fc.wraps[k]; ok {
		return l
	}
	if len(fc.wraps) >= maxCachedWraps {
		clear(fc.wraps)
	}
	var l []string
	if pre {
		l = fc.wrapPre(s, width)
	} else {
		l = fc.wrap(s, width)
	}
	fc.wraps[k] = l
	return l
}

// Truncate returns s if it fits in width, or else the longest prefix of s
// that fits with ellipsis appended. It returns "" when even the ellipsis does
// not fit.
func (fc *Face) Truncate(s string, width float32, ellipsis string) string {
	if fc.Measure(s) <= width {
		return s
	}
	k := truncKey{s, ellipsis, width}
	if t, ok := fc.truncs[k]; ok {
		return t
	}
	if len(fc.truncs) >= maxCachedWraps {
		clear(fc.truncs)
	}
	avail := width - fc.Measure(ellipsis)
	end := 0
	fc.walk(s, toFixed(fc.size), func(i int, _ *Face, _ opentype.GlyphID, x float32) bool {
		if x > avail {
			return false
		}
		if boundaryAt(s, i) {
			end = i
		}
		return true
	})
	t := s[:end] + ellipsis
	if avail < 0 {
		t = ""
	}
	fc.truncs[k] = t
	return t
}

func (fc *Face) wrap(s string, width float32) []string {
	var lines []string
	space := fc.Measure(" ")
	for para := range strings.SplitSeq(s, "\n") {
		para = strings.TrimSuffix(para, "\r")
		var line strings.Builder
		var w float32
		flush := func() {
			lines = append(lines, line.String())
			line.Reset()
			w = 0
		}
		for {
			// Words are separated by spaces and tabs only, so a no-break
			// space keeps its neighbours together.
			i := 0
			for i < len(para) && (para[i] == ' ' || para[i] == '\t') {
				i++
			}
			para = para[i:]
			if para == "" {
				break
			}
			i = 0
			for i < len(para) && para[i] != ' ' && para[i] != '\t' {
				i++
			}
			word := para[:i]
			para = para[i:]
			ww := fc.Measure(word)
			if line.Len() > 0 && w+space+ww <= width {
				line.WriteByte(' ')
				line.WriteString(word)
				w += space + ww
				continue
			}
			if line.Len() > 0 {
				flush()
			}
			for ww > width {
				head := fc.fitPrefix(word, width)
				if head >= len(word) {
					break
				}
				lines = append(lines, word[:head])
				word = word[head:]
				ww = fc.Measure(word)
			}
			line.WriteString(word)
			w = ww
		}
		flush()
	}
	return lines
}

func (fc *Face) fitPrefix(s string, width float32) int {
	end, first := 0, 0
	fc.walk(s, toFixed(fc.size), func(i int, _ *Face, _ opentype.GlyphID, x float32) bool {
		if i == 0 || !boundaryAt(s, i) {
			return x <= width || first == 0
		}
		if first == 0 {
			first = i
		}
		if x > width {
			return false
		}
		end = i
		return true
	})
	switch {
	case end > 0:
		return end
	case first > 0:
		return first
	}
	return len(s)
}

func (fc *Face) wrapPre(s string, width float32) []string {
	var lines []string
	for l := range strings.SplitSeq(s, "\n") {
		l = strings.TrimSuffix(l, "\r")
		for fc.Measure(l) > width {
			n := fc.fitPrefix(l, width)
			if n >= len(l) {
				break
			}
			lines = append(lines, l[:n])
			l = l[n:]
		}
		lines = append(lines, l)
	}
	return lines
}
