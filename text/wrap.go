package text

import (
	"strings"

	"golang.org/x/image/font/sfnt"
)

type wrapKey struct {
	s     string
	width float32
	pre   bool
}

type truncKey struct {
	s     string
	width float32
}

const maxCachedWraps = 1024

func (fc *Face) Wrap(s string, width float32) []string { return fc.cachedWrap(s, width, false) }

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

func (fc *Face) Truncate(s string, width float32, ellipsis string) string {
	if fc.Measure(s) <= width {
		return s
	}
	k := truncKey{s, width}
	if t, ok := fc.truncs[k]; ok {
		return t
	}
	if len(fc.truncs) >= maxCachedWraps {
		clear(fc.truncs)
	}
	avail := width - fc.Measure(ellipsis)
	end := 0
	fc.walk(s, toFixed(fc.size), func(i int, _ *Face, _ sfnt.GlyphIndex, x float32) bool {
		if x > avail {
			return false
		}
		end = i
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
		var line strings.Builder
		var w float32
		flush := func() {
			lines = append(lines, line.String())
			line.Reset()
			w = 0
		}
		for _, word := range strings.Fields(para) {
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
			for ww > width && len(word) > 1 {
				head := fc.fitPrefix(word, width)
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
	fc.walk(s, toFixed(fc.size), func(i int, _ *Face, _ sfnt.GlyphIndex, x float32) bool {
		if i == 0 {
			return true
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
		for len(l) > 1 && fc.Measure(l) > width {
			n := fc.fitPrefix(l, width)
			lines = append(lines, l[:n])
			l = l[n:]
		}
		lines = append(lines, l)
	}
	return lines
}
