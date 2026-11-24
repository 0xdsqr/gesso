package text

import (
	"strings"

	"golang.org/x/image/font/sfnt"
)

func (fc *Face) Wrap(s string, width float32) []string {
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
	fc.walk(s, toFixed(fc.size), func(i int, _ sfnt.GlyphIndex, x float32) bool {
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

func (fc *Face) WrapPre(s string, width float32) []string {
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
