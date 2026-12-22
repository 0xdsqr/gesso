package platform

import (
	"math"

	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/internal/objc"
)

const nsNotFound = uint(math.MaxInt64)

type imeState struct {
	key      objc.ID
	consumed bool // something was done for key
	command  bool // and that included a command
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
			self.SendSuper(class("NSView"), sel("keyDown:"), ev)
		}
		return
	}
	w.ime.key, w.ime.consumed, w.ime.command = ev, false, false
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
	if s.Bool(sel("isKindOfClass:"), class("NSAttributedString")) {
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
	// A key that ends a composition and does something besides, such as
	// Return, comes as the text and then the command.
	if ev := w.ime.key; ev != 0 && !w.ime.command {
		w.ime.consumed, w.ime.command = true, true
		w.dispatch(ev, keyEvent(ev))
	}
}

func (w *Window) caretScreenRect() objc.Rect {
	if w.opts.TextInput == nil {
		return objc.Rect{}
	}
	_, caret := w.opts.TextInput()
	b := w.view.Rect(sel("bounds"))
	r := objc.Rect{
		X: float64(caret.X), Y: b.H - float64(caret.Y+caret.H),
		W: max(float64(caret.W), 1), H: float64(caret.H),
	}
	r = w.view.Rect(sel("convertRect:toView:"), r, objc.ID(0))
	return w.ns.Rect(sel("convertRectToScreen:"), r)
}

func imeMethods() []objc.Method {
	// onText runs fn with the method's first argument, some text.
	onText := func(name string, sig objc.Signature, fn func(w *Window, s string)) objc.Method {
		return objc.Method{Name: name, Sig: sig, Fn: func(self objc.ID, m *objc.Msg) {
			if w := app.byView[self]; w != nil {
				fn(w, nsText(m.ID()))
			}
		}}
	}
	return []objc.Method{
		{Name: "keyDown:", Sig: objc.VoidID, Fn: func(self objc.ID, m *objc.Msg) {
			ev := m.ID()
			if w := app.byView[self]; w != nil {
				w.keyDown(self, ev)
				return
			}
			self.SendSuper(class("NSView"), sel("keyDown:"), ev)
		}},
		onText("insertText:replacementRange:", objc.VoidIDRange, (*Window).insertText),
		onText("insertText:", objc.VoidID, (*Window).insertText),
		onText("setMarkedText:selectedRange:replacementRange:", objc.VoidIDRangeRange, (*Window).setMarked),
		{Name: "doCommandBySelector:", Sig: objc.VoidSEL, Fn: func(self objc.ID, _ *objc.Msg) {
			if w := app.byView[self]; w != nil {
				w.command()
			}
		}},
		{Name: "unmarkText", Sig: objc.Void, Fn: func(self objc.ID, _ *objc.Msg) {
			if w := app.byView[self]; w != nil && w.ime.marked != "" {
				w.insertText(w.ime.marked)
			}
		}},
		{Name: "hasMarkedText", Sig: objc.Bool, Fn: func(self objc.ID, m *objc.Msg) {
			w := app.byView[self]
			m.ReturnBool(w != nil && w.ime.marked != "")
		}},
		{Name: "markedRange", Sig: objc.RangeNone, Fn: func(self objc.ID, m *objc.Msg) {
			r := objc.Range{Location: nsNotFound}
			if w := app.byView[self]; w != nil && w.ime.marked != "" {
				r = objc.Range{Location: 0, Length: utf16Len(w.ime.marked)}
			}
			m.ReturnRange(r)
		}},
		{Name: "selectedRange", Sig: objc.RangeNone, Fn: func(_ objc.ID, m *objc.Msg) {
			m.ReturnRange(objc.Range{})
		}},
		{Name: "validAttributesForMarkedText", Sig: objc.IDNone, Fn: func(_ objc.ID, m *objc.Msg) {
			m.ReturnID(class("NSArray").Send(sel("array")))
		}},
		{Name: "attributedSubstringForProposedRange:actualRange:", Sig: objc.IDRangePointer, Fn: func(_ objc.ID, m *objc.Msg) {
			m.ReturnID(0)
		}},
		{Name: "characterIndexForPoint:", Sig: objc.UintPoint, Fn: func(_ objc.ID, m *objc.Msg) {
			m.ReturnUint(nsNotFound)
		}},
		{Name: "firstRectForCharacterRange:actualRange:", Sig: objc.RectRangePointer, Fn: func(self objc.ID, m *objc.Msg) {
			var r objc.Rect
			if w := app.byView[self]; w != nil {
				r = w.caretScreenRect()
			}
			m.ReturnRect(r)
		}},
	}
}
