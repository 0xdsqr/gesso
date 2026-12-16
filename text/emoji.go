package text

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/internal/opentype"
)

func (t *sbixTable) sequences(f *Font) map[string]opentype.GlyphID {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seqs != nil {
		return t.seqs
	}
	t.seqs = map[string]opentype.GlyphID{}
	f.ot.CustomNames(func(g opentype.GlyphID, name string) bool {
		if !strings.HasPrefix(name, "u") {
			return true
		}
		head, suffix, _ := strings.Cut(name, ".")
		codes := strings.Split(head, "_")
		ok := true
		for k, c := range codes {
			c = strings.TrimPrefix(c, "u")
			if _, err := strconv.ParseUint(c, 16, 32); err != nil {
				ok = false
				break
			}
			codes[k] = strings.ToUpper(c)
		}
		if !ok {
			return true
		}
		key := strings.Join(codes, "_")
		if suffix != "" {
			key += "." + suffix
		}
		t.seqs[key] = g
		return true
	})
	return t.seqs
}

func clusterStart(s string, r rune, size int) bool {
	if regional(r) {
		return true
	}
	if size >= len(s) {
		return false
	}
	n := s[size:]
	switch {
	case len(n) >= 3 && n[0] == 0xEF && n[1] == 0xB8 && n[2] == 0x8F:
		return true
	case len(n) >= 3 && n[0] == 0xE2 && (n[1] == 0x80 && n[2] == 0x8D || n[1] == 0x83 && n[2] == 0xA3):
		return true
	case len(n) >= 4 && n[0] == 0xF0 && n[1] == 0x9F && n[2] == 0x8F && n[3] >= 0xBB && n[3] <= 0xBF:
		return true
	}
	return false
}

func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func tone(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

func (fc *Face) emoji() *Face {
	for i := range len(fallbackPaths) {
		if f := fallbackFont(i); f != nil && f.color != nil {
			return fc.sub(i, f)
		}
	}
	return nil
}

func (fc *Face) cluster(s string) (*Face, opentype.GlyphID, int) {
	if fc.font.fallback {
		return nil, 0, 0
	}
	r0, n := utf8.DecodeRuneInString(s)
	codes := []rune{r0}
	tones, gender, forced := "", "", false
	if regional(r0) {
		r1, m := utf8.DecodeRuneInString(s[n:])
		if !regional(r1) {
			return nil, 0, 0
		}
		codes, n = append(codes, r1), n+m
	} else {
		for n < len(s) {
			r, m := utf8.DecodeRuneInString(s[n:])
			switch {
			case r == 0xFE0F:
				forced = true
			case tone(r):
				tones += strconv.Itoa(int(r-0x1F3FB) + 1)
			case r == 0x20E3:
				codes = append(codes, r)
			case r == 0x200D:
				c, k := utf8.DecodeRuneInString(s[n+m:])
				if k == 0 || c == utf8.RuneError {
					goto done
				}
				switch c {
				case 0x2640:
					gender = "W"
				case 0x2642:
					gender = "M"
				default:
					codes = append(codes, c)
				}
				m += k
			default:
				goto done
			}
			n += m
		}
	}
done:
	if len(codes) == 1 && tones == "" && gender == "" && !forced {
		return nil, 0, 0
	}
	e := fc.emoji()
	if e == nil {
		return nil, 0, 0
	}
	seqs := e.font.color.sequences(e.font)
	var key strings.Builder
	for i, c := range codes {
		if i > 0 {
			key.WriteByte('_')
		}
		h := strings.ToUpper(strconv.FormatInt(int64(c), 16))
		key.WriteString(strings.Repeat("0", max(4-len(h), 0)) + h)
	}
	base := key.String()
	try := []string{}
	switch {
	case gender != "" && tones != "":
		try = append(try, base+"."+tones+"."+gender)
	case gender != "":
		try = append(try, base+".0."+gender, base+"."+gender)
	case tones != "":
		try = append(try, base+"."+tones)
	}
	try = append(try, base, base+".0", base+".66")
	for _, k := range try {
		if idx, ok := seqs[k]; ok {
			return e, idx, n
		}
	}
	if forced && len(codes) == 1 {
		if idx := e.font.ot.Glyph(r0); idx != 0 {
			return e, idx, n
		}
	}
	return nil, 0, 0
}
