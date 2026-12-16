package platform

import (
	"math"

	"github.com/ebitengine/purego/objc"

	"github.com/0xdsqr/gesso/input"
)

type nsRange struct {
	Loc, Len uint
}

const nsNotFound = uint(math.MaxInt64)

type imeState struct {
	key      objc.ID
	consumed bool
	marked   string
	// committed is composed text that commitMarked inserted itself. Told
	// the composition is over, an input method may insert it again, and
	// that second copy is dropped.
	committed string
}

func (w *Window) textActive() bool {
	if w.opts.TextInput == nil {
		return false
	}
	active, _ := w.opts.TextInput()
	return active
}

func (w *Window) keyDown(self, ev objc.ID) {
	w.ime.committed = ""
	if w.ime.marked != "" && !w.textActive() {
		// Focus left the text field mid-composition: end it rather than
		// sending the next keys through the input method.
		w.ime.marked = ""
		w.view.Send(sel("inputContext")).Send(sel("discardMarkedText"))
	}
	if !w.textActive() && w.ime.marked == "" {
		if !w.dispatch(ev, keyEvent(ev)) {
			self.SendSuper(sel("keyDown:"), ev)
		}
		return
	}
	w.ime.key, w.ime.consumed = ev, false
	self.Send(sel("interpretKeyEvents:"), class("NSArray").Send(sel("arrayWithObject:"), ev))
	if !w.ime.consumed && w.ime.marked == "" {
		w.dispatch(ev, keyEvent(ev))
	}
	w.ime.key = 0
}

func nsText(s objc.ID) string {
	if s == 0 {
		return ""
	}
	if objc.Send[bool](s, sel("isKindOfClass:"), class("NSAttributedString")) {
		s = s.Send(sel("string"))
	}
	return goString(s)
}

func (w *Window) insertText(s string) {
	if c := w.ime.committed; c != "" {
		w.ime.committed = ""
		if s == c && w.ime.key == 0 && w.ime.marked == "" {
			return
		}
	}
	hadMarked := w.ime.marked != ""
	w.ime.marked = ""
	if ev := w.ime.key; ev != 0 && !hadMarked {
		e := keyEvent(ev)
		if e.Text == s {
			w.ime.consumed = true
			w.dispatch(ev, e)
			return
		}
	}
	w.ime.consumed = true
	w.dispatch(0, input.Event{Kind: input.KeyDown, Text: s})
}

// commitMarked finishes any composition in progress as typed text, as a
// click elsewhere should, and tells the input method it is over.
func (w *Window) commitMarked() {
	text := w.ime.marked
	if text == "" {
		return
	}
	w.insertText(text)
	// Input methods built on InputMethodKit answer by committing the
	// composition, inserting the same text again.
	w.ime.committed = text
	w.view.Send(sel("inputContext")).Send(sel("discardMarkedText"))
}

func (w *Window) setMarked(s string) {
	w.ime.committed = ""
	w.ime.marked = s
	w.ime.consumed = true
	w.dispatch(0, input.Event{Kind: input.Compose, Text: s})
}

// utf16Len returns the length of s in UTF-16 code units, the unit of
// NSRange.
func utf16Len(s string) uint {
	n := uint(0)
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

func (w *Window) command() {
	if ev := w.ime.key; ev != 0 && !w.ime.consumed {
		w.ime.consumed = true
		w.dispatch(ev, keyEvent(ev))
	}
}

func (w *Window) caretScreenRect() nsRect {
	if w.opts.TextInput == nil {
		return nsRect{}
	}
	_, caret := w.opts.TextInput()
	b := objc.Send[nsRect](w.view, sel("bounds"))
	r := nsRect{
		Origin: nsPoint{X: float64(caret.X), Y: b.Size.H - float64(caret.Y+caret.H)},
		Size:   nsSize{W: max(float64(caret.W), 1), H: float64(caret.H)},
	}
	r = objc.Send[nsRect](w.view, sel("convertRect:toView:"), r, objc.ID(0))
	return objc.Send[nsRect](w.ns, sel("convertRectToScreen:"), r)
}

func imeMethods() []objc.MethodDef {
	view := func(self objc.ID) *Window { return app.byView[self] }
	return []objc.MethodDef{
		{Cmd: sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, ev objc.ID) {
			if w := view(self); w != nil {
				w.keyDown(self, ev)
				return
			}
			self.SendSuper(sel("keyDown:"), ev)
		}},
		{Cmd: sel("insertText:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, s objc.ID, _ nsRange) {
			if w := view(self); w != nil {
				w.insertText(nsText(s))
			}
		}},
		{Cmd: sel("insertText:"), Fn: func(self objc.ID, _ objc.SEL, s objc.ID) {
			if w := view(self); w != nil {
				w.insertText(nsText(s))
			}
		}},
		{Cmd: sel("doCommandBySelector:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.SEL) {
			if w := view(self); w != nil {
				w.command()
			}
		}},
		{Cmd: sel("setMarkedText:selectedRange:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, s objc.ID, _ nsRange, _ nsRange) {
			if w := view(self); w != nil {
				w.setMarked(nsText(s))
			}
		}},
		{Cmd: sel("unmarkText"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := view(self); w != nil && w.ime.marked != "" {
				w.insertText(w.ime.marked)
			}
		}},
		{Cmd: sel("hasMarkedText"), Fn: func(self objc.ID, _ objc.SEL) bool {
			w := view(self)
			return w != nil && w.ime.marked != ""
		}},
		{Cmd: sel("markedRange"), Fn: func(self objc.ID, _ objc.SEL) nsRange {
			if w := view(self); w != nil && w.ime.marked != "" {
				return nsRange{Loc: 0, Len: utf16Len(w.ime.marked)}
			}
			return nsRange{Loc: nsNotFound}
		}},
		{Cmd: sel("selectedRange"), Fn: func(objc.ID, objc.SEL) nsRange { return nsRange{Loc: 0} }},
		{Cmd: sel("validAttributesForMarkedText"), Fn: func(objc.ID, objc.SEL) objc.ID {
			return class("NSArray").Send(sel("array"))
		}},
		{Cmd: sel("attributedSubstringForProposedRange:actualRange:"), Fn: func(objc.ID, objc.SEL, nsRange, *nsRange) objc.ID { return 0 }},
		{Cmd: sel("characterIndexForPoint:"), Fn: func(objc.ID, objc.SEL, nsPoint) uint { return nsNotFound }},
		{Cmd: sel("firstRectForCharacterRange:actualRange:"), Fn: func(self objc.ID, _ objc.SEL, _ nsRange, _ *nsRange) nsRect {
			if w := view(self); w != nil {
				return w.caretScreenRect()
			}
			return nsRect{}
		}},
	}
}
