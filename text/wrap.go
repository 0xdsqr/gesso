package text

import "strings"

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
	end := 0
	for i := range s {
		if i > 0 && fc.Measure(s[:i]) > width {
			break
		}
		end = i
	}
	if end == 0 {
		for i := range s {
			if i > 0 {
				return i
			}
		}
		return len(s)
	}
	return end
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
