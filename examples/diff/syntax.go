package main

import (
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/svg"
	"github.com/0xdsqr/gesso/widget"
)

var fileIcon = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/></svg>`)

// palette colours Go source for the diff's Highlight hook. It is a few
// lines of lexing, not a real highlighter: keywords, strings, comments,
// numbers, calls and types.
type palette struct {
	keyword, str, comment, number, call, typ gfx.Color
}

var (
	lightSyntax = palette{
		keyword: gfx.Hex(0x8250df), str: gfx.Hex(0x0a3069), comment: gfx.Hex(0x6e7781),
		number: gfx.Hex(0x0550ae), call: gfx.Hex(0x953800), typ: gfx.Hex(0x0969da),
	}
	darkSyntax = palette{
		keyword: gfx.Hex(0xd2a8ff), str: gfx.Hex(0xa5d6ff), comment: gfx.Hex(0x8b949e),
		number: gfx.Hex(0x79c0ff), call: gfx.Hex(0xffa657), typ: gfx.Hex(0x56d4dd),
	}
)

var keywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
	"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
	"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
	"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true,
	"var": true, "nil": true, "true": true, "false": true,
}

var builtinTypes = map[string]bool{
	"bool": true, "byte": true, "error": true, "int": true, "int64": true, "int32": true,
	"string": true, "rune": true, "any": true, "float32": true, "float64": true, "uint64": true,
}

func (p *palette) highlight(s string) []widget.Span {
	var out []widget.Span
	add := func(a, b int, c gfx.Color) { out = append(out, widget.Span{Start: a, End: b, Color: c}) }
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == '/' && i+1 < len(s) && s[i+1] == '/':
			add(i, len(s), p.comment)
			return out
		case ch == '"' || ch == '`' || ch == '\'':
			j := i + 1
			for j < len(s) && s[j] != ch {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(s))
			add(i, j, p.str)
			i = j
		case ch >= '0' && ch <= '9':
			j := i
			for j < len(s) && (isWord(s[j]) || s[j] == '.') {
				j++
			}
			add(i, j, p.number)
			i = j
		case isWord(ch):
			j := i
			for j < len(s) && isWord(s[j]) {
				j++
			}
			w := s[i:j]
			switch {
			case keywords[w]:
				add(i, j, p.keyword)
			case builtinTypes[w] || w[0] >= 'A' && w[0] <= 'Z' && (j >= len(s) || s[j] != '('):
				add(i, j, p.typ)
			case j < len(s) && s[j] == '(':
				add(i, j, p.call)
			}
			i = j
		default:
			i++
		}
	}
	return out
}

func isWord(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
