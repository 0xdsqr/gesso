package shape

import "unicode"

// Script is a writing system, as a place in the list of those that are told
// apart. 0 is for characters that go with any.
type Script uint8

type scriptInfo struct {
	table *unicode.RangeTable
	tags  []string // the font's names for it, the best first
	joins bool     // letters join to those next to them
	indic *indicScript
}

// Thai and Lao have a vowel that is written in two parts.
const (
	thai Script = 1 + iota
	lao
	latin
)

// scripts lists Script's values from 1.
var scripts = [...]scriptInfo{
	{table: unicode.Thai, tags: []string{"thai"}},
	{table: unicode.Lao, tags: []string{"lao "}},
	{table: unicode.Latin, tags: []string{"latn"}},
	{table: unicode.Greek, tags: []string{"grek"}},
	{table: unicode.Cyrillic, tags: []string{"cyrl"}},
	{table: unicode.Han, tags: []string{"hani"}},
	{table: unicode.Hiragana, tags: []string{"kana"}},
	{table: unicode.Katakana, tags: []string{"kana"}},
	{table: unicode.Hangul, tags: []string{"hang"}},
	{table: unicode.Arabic, tags: []string{"arab"}, joins: true},
	{table: unicode.Hebrew, tags: []string{"hebr"}},
	{table: unicode.Devanagari, tags: []string{"dev2", "deva"}, indic: &indicScript{
		virama: 0x94D, ra: 0x930, reph: beforePost, right: afterSub, top: afterSub, bottom: afterSub,
	}},
	{table: unicode.Bengali, tags: []string{"bng2", "beng"}, indic: &indicScript{
		virama: 0x9CD, ra: 0x9B0, reph: afterSub, right: afterPost, top: afterSub, bottom: afterSub,
	}},
	{table: unicode.Gurmukhi, tags: []string{"gur2", "guru"}, indic: &indicScript{
		virama: 0xA4D, ra: 0xA30, reph: beforeSub, right: afterPost, top: afterPost, bottom: afterPost,
	}},
	{table: unicode.Gujarati, tags: []string{"gjr2", "gujr"}, indic: &indicScript{
		virama: 0xACD, ra: 0xAB0, reph: beforePost, right: afterPost, top: afterSub, bottom: afterPost,
	}},
	{table: unicode.Oriya, tags: []string{"ory2", "orya"}, indic: &indicScript{
		virama: 0xB4D, ra: 0xB30, reph: afterMain, right: afterPost, top: afterMain, bottom: afterSub,
	}},
	{table: unicode.Tamil, tags: []string{"tml2", "taml"}, indic: &indicScript{
		virama: 0xBCD, ra: 0xBB0, reph: afterPost, right: afterPost, top: afterSub, bottom: afterPost, whole: true,
	}},
	{table: unicode.Telugu, tags: []string{"tel2", "telu"}, indic: &indicScript{
		virama: 0xC4D, ra: 0xC30, reph: afterPost, right: beforeSub, top: beforeSub, bottom: beforeSub, late: [2]rune{0xC43, 0xC44}, explicitReph: true, belowAfter: true,
	}},
	{table: unicode.Kannada, tags: []string{"knd2", "knda"}, indic: &indicScript{
		virama: 0xCCD, ra: 0xCB0, reph: afterPost, right: beforeSub, top: beforeSub, bottom: beforeSub, late: [2]rune{0xCC3, 0xCD6}, belowAfter: true,
	}},
	{table: unicode.Malayalam, tags: []string{"mlm2", "mlym"}, indic: &indicScript{
		virama: 0xD4D, ra: 0xD30, reph: afterMain, right: afterPost, top: afterSub, bottom: afterPost, whole: true, noReph: true,
	}},
	{table: unicode.Sinhala, tags: []string{"sinh"}},
	{table: unicode.Armenian, tags: []string{"armn"}},
	{table: unicode.Georgian, tags: []string{"geor"}},
	{table: unicode.Khmer, tags: []string{"khmr"}},
	{table: unicode.Myanmar, tags: []string{"mym2", "mymr"}},
	{table: unicode.Tibetan, tags: []string{"tibt"}},
	{table: unicode.Ethiopic, tags: []string{"ethi"}},
	{table: unicode.Thaana, tags: []string{"thaa"}},
	{table: unicode.Syriac, tags: []string{"syrc"}, joins: true},
	{table: unicode.Nko, tags: []string{"nko "}, joins: true},
	{table: unicode.Mongolian, tags: []string{"mong"}, joins: true},
	{table: unicode.Adlam, tags: []string{"adlm"}, joins: true},
	{table: unicode.Hanifi_Rohingya, tags: []string{"rohg"}, joins: true},
	{table: unicode.Mandaic, tags: []string{"mand"}, joins: true},
	{table: unicode.Phags_Pa, tags: []string{"phag"}, joins: true},
	{table: unicode.Cherokee, tags: []string{"cher"}},
	{table: unicode.Bopomofo, tags: []string{"bopo"}},
}

func scriptOf(r rune, guess Script) Script {
	switch {
	case r < 'A' || r > 'Z' && r < 'a' || r > 'z' && r < 0xAA:
		return 0
	case r <= 'z':
		return latin
	}
	if guess > 0 && unicode.Is(scripts[guess-1].table, r) {
		return guess
	}
	for i := range scripts {
		if unicode.Is(scripts[i].table, r) {
			return Script(i + 1)
		}
	}
	return 0
}

// Scripts appends to dst the script of each character. Those that go with any
// get that of what is before them, or at the start of what follows.
func Scripts(rs []rune, dst []Script) []Script {
	at := len(dst)
	var now Script
	for _, r := range rs {
		if s := scriptOf(r, now); s != 0 {
			if now == 0 {
				for i := at; i < len(dst); i++ {
					dst[i] = s
				}
			}
			now = s
		}
		dst = append(dst, now)
	}
	return dst
}
