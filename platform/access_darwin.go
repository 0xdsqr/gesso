package platform

import (
	"strings"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/objc"
)

// AppKit asks the view what is in it. The answer is an object for each element
// of the source's tree, made when something first asks for it and kept for as
// long as the element is there. The objects hold nothing but their identity:
// each question looks the element up in the tree as it is then.
//
// Nothing here runs until the first question, which with no assistive
// technology in use never comes.

// axState is what a window has told assistive technology.
type axState struct {
	on      bool // it has asked
	objects map[uint64]objc.ID
	seen    []axSeen
	focus   uint64
	version uint64
}

// axSeen is an element as it was last told.
type axSeen struct {
	id             uint64
	role           access.Role
	state          access.State
	label, value   string
	now            float64
	text           uint64
	selFrom, selTo int
}

// axRef says which element an object stands for.
type axRef struct {
	w  *Window
	id uint64
}

var (
	axRefs  = map[objc.ID]axRef{}
	axClass objc.ID

	axPost, axPostInfo, axRoleDescription, axActionDescription objc.Func
)

const (
	sigInt         objc.Signature = "q@:"
	sigFloat       objc.Signature = "d@:"
	sigRect        objc.Signature = "{CGRect={CGPoint=dd}{CGSize=dd}}@:"
	sigVoidBool    objc.Signature = "v@:B"
	sigBoolSEL     objc.Signature = "B@::"
	sigIDPoint     objc.Signature = "@@:{CGPoint=dd}"
	sigIDID        objc.Signature = "@@:@"
	sigIDRange     objc.Signature = "@@:{_NSRange=QQ}"
	sigVoidRange   objc.Signature = "v@:{_NSRange=QQ}"
	sigIntInt      objc.Signature = "q@:q"
	sigRangeInt    objc.Signature = "{_NSRange=QQ}@:q"
	sigRangePoint  objc.Signature = "{_NSRange=QQ}@:{CGPoint=dd}"
	sigRectOfRange objc.Signature = "{CGRect={CGPoint=dd}{CGSize=dd}}@:{_NSRange=QQ}"
)

// axStart gets ready for the first question.
func (w *Window) axStart() bool {
	if w.opts.Access == nil {
		return false
	}
	if w.ax.on {
		return true
	}
	if !axLoad() {
		return false
	}
	if axClass == 0 {
		var err error
		if axClass, err = objc.NewClass("GessoElement", class("NSAccessibilityElement"), nil, axMethods()); err != nil {
			panic(err) // the name is gesso's own
		}
	}
	w.ax.on, w.ax.objects = true, map[uint64]objc.ID{}
	w.axRemember(w.opts.Access.AccessTree())
	return true
}

// axLoad finds the functions used here, once.
func axLoad() bool {
	if axPost != 0 {
		return true
	}
	lib, err := objc.Load("/System/Library/Frameworks/AppKit.framework/AppKit")
	if err != nil {
		return false
	}
	for name, f := range map[string]*objc.Func{
		"NSAccessibilityPostNotificationWithUserInfo": &axPostInfo,
		"NSAccessibilityRoleDescription":              &axRoleDescription,
		"NSAccessibilityActionDescription":            &axActionDescription,
	} {
		if *f, err = lib.Symbol(name); err != nil {
			return false
		}
	}
	axPost, err = lib.Symbol("NSAccessibilityPostNotification")
	return err == nil
}

// axObject returns the object for element i of t, making it if there is none.
func (w *Window) axObject(t *access.Tree, i int) objc.ID {
	if i < 0 {
		return w.view
	}
	id := t.Elements[i].ID
	o := w.ax.objects[id]
	if o == 0 {
		o = axClass.Send(sel("alloc")).Send(sel("init"))
		w.ax.objects[id], axRefs[o] = o, axRef{w, id}
	}
	return o
}

// axDrop lets go of an object whose element is gone.
func (w *Window) axDrop(id uint64) {
	o := w.ax.objects[id]
	if o == 0 {
		return
	}
	axNotify(o, "AXUIElementDestroyed")
	delete(w.ax.objects, id)
	delete(axRefs, o)
	o.Send(sel("autorelease"))
}

func (w *Window) axClose() {
	for id := range w.ax.objects {
		w.axDrop(id)
	}
	w.ax = axState{}
}

func (w *Window) axChildren(t *access.Tree, i int) objc.ID {
	a := class("NSMutableArray").Send(sel("array"))
	for c := range t.Children(i) {
		a.Send(sel("addObject:"), w.axObject(t, c))
	}
	return a
}

func axNotify(o objc.ID, name string) { axPost.Call(o, nsString(name)) }

func (w *Window) axRemember(t *access.Tree) {
	clear(w.ax.seen)
	w.ax.seen, w.ax.version, w.ax.focus = w.ax.seen[:0], t.Version, 0
	for i := range t.Elements {
		w.ax.seen = append(w.ax.seen, axSee(&t.Elements[i]))
	}
	if t.Focus >= 0 {
		w.ax.focus = t.Elements[t.Focus].ID
	}
}

func axSee(e *access.Element) axSeen {
	s := axSeen{id: e.ID, role: e.Role, state: e.State &^ access.Active, label: e.Label, value: e.Value, now: e.Now}
	if e.Edit != nil {
		s.text = e.Edit.Version()
		s.selFrom, s.selTo = e.Edit.Selection()
	}
	return s
}

// axChanged tells assistive technology what a frame changed.
func (w *Window) axChanged() {
	if !w.ax.on {
		return
	}
	t := w.opts.Access.AccessTree()
	if t.Version == w.ax.version {
		return
	}
	// Most frames keep every element, so the ones before are usually in the
	// same place.
	moved := len(w.ax.seen) != len(t.Elements)
	var dialogs []string
	for i := range t.Elements {
		e := &t.Elements[i]
		if i < len(w.ax.seen) && w.ax.seen[i].id == e.ID {
			w.axCompare(t, &w.ax.seen[i], e)
			continue
		}
		moved = true
	}
	if moved {
		old := make(map[uint64]*axSeen, len(w.ax.seen))
		for i := range w.ax.seen {
			s := &w.ax.seen[i]
			old[s.id] = s
			if t.Find(s.id) < 0 {
				w.axDrop(s.id)
			}
		}
		for i := range t.Elements {
			e := &t.Elements[i]
			s := old[e.ID]
			if s == nil {
				if e.Role == access.Dialog && e.Label != "" {
					dialogs = append(dialogs, e.Label)
				}
				continue
			}
			if i >= len(w.ax.seen) || w.ax.seen[i].id != e.ID {
				w.axCompare(t, s, e)
			}
		}
	}
	focus := w.ax.focus
	w.axRemember(t)
	if moved {
		axNotify(w.ns, "AXLayoutChanged")
	}
	if w.ax.focus != focus {
		o := w.view
		if t.Focus >= 0 {
			o = w.axObject(t, t.Focus)
		}
		axNotify(o, "AXFocusedUIElementChanged")
	}
	for _, d := range dialogs {
		w.Announce(d)
	}
}

// axCompare tells what is different about an element something has asked for.
func (w *Window) axCompare(t *access.Tree, was *axSeen, e *access.Element) {
	o := w.ax.objects[e.ID]
	if o == 0 {
		return
	}
	now := axSee(e)
	if now == *was {
		return
	}
	if now.label != was.label {
		axNotify(o, "AXTitleChanged")
	}
	if now.value != was.value || now.now != was.now || now.text != was.text || (now.state^was.state)&access.Checked != 0 {
		axNotify(o, "AXValueChanged")
	}
	if (now.state^was.state)&access.Expanded != 0 {
		axNotify(o, "AXExpandedChanged")
	}
	if (now.state^was.state)&access.Selected != 0 {
		axNotify(w.axObject(t, int(e.Parent)), "AXSelectedChildrenChanged")
	}
	if now.text != was.text || now.selFrom != was.selFrom || now.selTo != was.selTo {
		axNotify(o, "AXSelectedTextChanged")
	}
}

// Announce has VoiceOver say text, for news that shows where the user is not,
// such as a download that finished. With VoiceOver off nothing happens.
func (w *Window) Announce(text string) {
	if !w.open || !axLoad() {
		return
	}
	const high = 90
	info := class("NSMutableDictionary").Send(sel("dictionary"))
	info.Send(sel("setObject:forKey:"), nsString(text), nsString("AXAnnouncementKey"))
	info.Send(sel("setObject:forKey:"), nsInt(high), nsString("AXPriorityKey"))
	axPostInfo.Call(w.ns, nsString("AXAnnouncementRequested"), info)
}

// axDo does something to an element. Text being composed is finished first, as
// for a click, or the input method would go on with it afterwards.
func (w *Window) axDo(id uint64, r access.Request) bool {
	if r.Action != access.Reveal {
		w.commitMarked()
	}
	return w.open && w.opts.Access.AccessDo(id, r)
}

func nsInt(v int) objc.ID        { return class("NSNumber").Send(sel("numberWithInteger:"), v) }
func nsDouble(v float64) objc.ID { return class("NSNumber").Send(sel("numberWithDouble:"), v) }

// screenRect converts from window coordinates to the screen's.
func (w *Window) screenRect(f geom.Rect) objc.Rect {
	b := w.view.Rect(sel("bounds"))
	r := objc.Rect{X: float64(f.X), Y: b.H - float64(f.Y+f.H), W: float64(f.W), H: float64(f.H)}
	r = w.view.Rect(sel("convertRect:toView:"), r, objc.ID(0))
	return w.ns.Rect(sel("convertRectToScreen:"), r)
}

// windowPoint converts from the screen's coordinates to the window's.
func (w *Window) windowPoint(p objc.Point) geom.Point {
	p = w.ns.Point(sel("convertPointFromScreen:"), p)
	p = w.view.Point(sel("convertPoint:fromView:"), p, objc.ID(0))
	b := w.view.Rect(sel("bounds"))
	return geom.Point{X: float32(p.X), Y: float32(b.H - p.Y)}
}

// axViewMethods are how the view hands over to its elements.
func axViewMethods() []objc.Method {
	ask := func(name string, sig objc.Signature, fn func(w *Window, t *access.Tree, m *objc.Msg)) objc.Method {
		return objc.Method{Name: name, Sig: sig, Fn: func(self objc.ID, m *objc.Msg) {
			if w := app.byView[self]; w != nil && w.axStart() {
				fn(w, w.opts.Access.AccessTree(), m)
				return
			}
			if sig == sigIDPoint {
				m.ReturnID(self.SendSuper(class("NSView"), sel(name), objc.Arg[objc.Point](m)))
				return
			}
			m.ReturnID(self.SendSuper(class("NSView"), sel(name)))
		}}
	}
	return []objc.Method{
		ask("accessibilityChildren", objc.IDNone, func(w *Window, t *access.Tree, m *objc.Msg) {
			m.ReturnID(w.axChildren(t, -1))
		}),
		ask("accessibilityFocusedUIElement", objc.IDNone, func(w *Window, t *access.Tree, m *objc.Msg) {
			m.ReturnID(w.axObject(t, t.Focus))
		}),
		ask("accessibilityHitTest:", sigIDPoint, func(w *Window, t *access.Tree, m *objc.Msg) {
			m.ReturnID(w.axObject(t, t.At(w.windowPoint(objc.Arg[objc.Point](m)))))
		}),
	}
}

// axRoles are the names the system knows roles by.
var axRoles = [...]struct{ role, subrole string }{
	access.Auto:       {"AXGroup", ""},
	access.Hidden:     {"AXGroup", ""},
	access.Group:      {"AXGroup", ""},
	access.Text:       {"AXStaticText", ""},
	access.Heading:    {"AXHeading", ""},
	access.Image:      {"AXImage", ""},
	access.Button:     {"AXButton", ""},
	access.Link:       {"AXLink", ""},
	access.Checkbox:   {"AXCheckBox", ""},
	access.Switch:     {"AXCheckBox", "AXSwitch"},
	access.RadioGroup: {"AXRadioGroup", ""},
	access.Radio:      {"AXRadioButton", ""},
	access.TabList:    {"AXTabGroup", ""},
	access.Tab:        {"AXRadioButton", "AXTabButton"},
	access.Slider:     {"AXSlider", ""},
	access.Progress:   {"AXProgressIndicator", ""},
	access.TextField:  {"AXTextField", ""},
	access.PopUp:      {"AXPopUpButton", ""},
	access.Menu:       {"AXMenu", ""},
	access.MenuItem:   {"AXMenuItem", ""},
	access.List:       {"AXList", ""},
	access.Dialog:     {"AXGroup", "AXApplicationDialog"},
}

func axRole(e *access.Element) (role, subrole string) {
	if int(e.Role) >= len(axRoles) {
		return "AXGroup", ""
	}
	r := axRoles[e.Role]
	switch {
	case e.Edit != nil && e.Edit.Secret():
		return r.role, "AXSecureTextField"
	case e.Edit != nil && e.Edit.Multiline():
		return "AXTextArea", ""
	}
	return r.role, r.subrole
}

// axTitled reports whether the label of an element is a title, which is what
// a name that can be seen is.
func axTitled(r access.Role) bool {
	switch r {
	case access.Heading, access.Button, access.Link, access.Checkbox, access.Switch, access.Radio, access.Tab, access.MenuItem, access.Dialog:
		return true
	}
	return false
}

// axText returns what is read for text.
func axText(e *access.Element) string {
	if e.Label != "" && e.Value != "" {
		return e.Label + ", " + e.Value
	}
	return e.Label + e.Value
}

func axValue(e *access.Element) objc.ID {
	switch e.Role {
	case access.Text:
		return nsString(axText(e))
	case access.Heading:
		return nsInt(1) // how deep it is
	case access.Checkbox, access.Switch, access.Radio, access.Tab:
		if e.State&access.Checked != 0 {
			return nsInt(1)
		}
		return nsInt(0)
	case access.Slider:
		return nsDouble(e.Now)
	case access.Progress:
		if e.State&access.Indeterminate == 0 {
			return nsDouble(e.Now)
		}
	case access.TextField:
		if e.Edit != nil {
			return nsString(e.Edit.String())
		}
	}
	if e.Value != "" {
		return nsString(e.Value)
	}
	return 0
}

// The system counts characters in UTF-16 code units, and access in runes.

// runeAt returns the rune that unit n of s is in.
func runeAt(s string, n uint) int {
	i := 0
	for _, r := range s {
		if n == 0 || r >= 0x10000 && n == 1 {
			break
		}
		n--
		if r >= 0x10000 {
			n--
		}
		i++
	}
	return i
}

// unitAt returns the unit that rune i of s starts at.
func unitAt(s string, i int) uint {
	n := uint(0)
	for _, r := range s {
		if i--; i < 0 {
			break
		}
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

func nsRange(s string, from, to int) objc.Range {
	a := unitAt(s, from)
	return objc.Range{Location: a, Length: unitAt(s, to) - a}
}

func goRange(s string, r objc.Range) (from, to int) {
	if r.Location == nsNotFound {
		return 0, 0
	}
	return runeAt(s, r.Location), runeAt(s, r.Location+min(r.Length, nsNotFound))
}

// runes returns part of a text.
func runes(s string, from, to int) string {
	a := []rune(s)
	from, to = min(max(from, 0), len(a)), min(max(to, 0), len(a))
	return string(a[from:max(from, to)])
}

// axAllowed says whether an element has something to answer to a method that
// only makes sense for some. AppKit works out from it which attributes and
// actions to offer.
func axAllowed(e *access.Element, name string) (ok, known bool) {
	switch name {
	case "accessibilityPerformPress":
		return e.Can&access.Press != 0, true
	case "accessibilityPerformShowMenu":
		return e.Can&access.ShowMenu != 0, true
	case "accessibilityPerformIncrement":
		return e.Can&access.Increment != 0, true
	case "accessibilityPerformDecrement":
		return e.Can&access.Decrement != 0, true
	case "setAccessibilityFocused:":
		return e.Can&access.Focus != 0, true
	case "accessibilityMinValue", "accessibilityMaxValue":
		return e.Role == access.Slider || e.Role == access.Progress && e.State&access.Indeterminate == 0, true
	case "isAccessibilityExpanded":
		return e.Role == access.PopUp, true
	case "isAccessibilitySelected":
		return e.Role == access.Radio || e.Role == access.Tab || e.Role == access.MenuItem || e.State&access.Selected != 0, true
	case "setAccessibilityValue:", "setAccessibilitySelectedText:":
		return e.Edit != nil && e.Can&access.Insert != 0, true
	case "setAccessibilitySelectedTextRange:":
		return e.Edit != nil && e.Can&access.Select != 0, true
	}
	if axEditing[name] {
		return e.Edit != nil, true
	}
	return false, false
}

var axEditing = map[string]bool{
	"accessibilityPlaceholderValue": true, "accessibilityNumberOfCharacters": true, "accessibilitySelectedText": true,
	"accessibilitySelectedTextRange": true, "accessibilityVisibleCharacterRange": true, "accessibilityInsertionPointLineNumber": true,
	"accessibilityStringForRange:": true, "accessibilityAttributedStringForRange:": true, "accessibilityLineForIndex:": true,
	"accessibilityRangeForLine:": true, "accessibilityFrameForRange:": true, "accessibilityRangeForPosition:": true,
	"accessibilityRangeForIndex:": true,
}

var axActions = [...]struct {
	name   string
	action access.Action
}{
	{"AXPress", access.Press},
	{"AXShowMenu", access.ShowMenu},
	{"AXIncrement", access.Increment},
	{"AXDecrement", access.Decrement},
	{"AXScrollToVisible", access.Reveal},
}

// axMethods are the methods of the elements.
func axMethods() []objc.Method {
	var names map[objc.SEL]string
	// on returns a method that runs fn with the element, or returns nothing if
	// it is gone.
	on := func(name string, sig objc.Signature, fn func(w *Window, t *access.Tree, i int, m *objc.Msg)) objc.Method {
		return objc.Method{Name: name, Sig: sig, Fn: func(self objc.ID, m *objc.Msg) {
			if ref, ok := axRefs[self]; ok && ref.w.open {
				t := ref.w.opts.Access.AccessTree()
				if i := t.Find(ref.id); i >= 0 {
					fn(ref.w, t, i, m)
					return
				}
			}
			switch {
			case strings.HasPrefix(string(sig), "{CGRect"):
				m.ReturnRect(objc.Rect{})
			case strings.HasPrefix(string(sig), "{_NSRange"):
				m.ReturnRange(objc.Range{Location: nsNotFound})
			default:
				m.ReturnID(0)
			}
		}}
	}
	get := func(name string, fn func(e *access.Element) objc.ID) objc.Method {
		return on(name, objc.IDNone, func(_ *Window, t *access.Tree, i int, m *objc.Msg) { m.ReturnID(fn(&t.Elements[i])) })
	}
	is := func(name string, fn func(e *access.Element) bool) objc.Method {
		return on(name, objc.Bool, func(_ *Window, t *access.Tree, i int, m *objc.Msg) { m.ReturnBool(fn(&t.Elements[i])) })
	}
	do := func(name string, a access.Action) objc.Method {
		return on(name, objc.Bool, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			m.ReturnBool(w.axDo(t.Elements[i].ID, access.Request{Action: a}))
		})
	}
	// edit is on for the methods only text fields are asked.
	edit := func(name string, sig objc.Signature, fn func(w *Window, e *access.Element, s string, m *objc.Msg)) objc.Method {
		return on(name, sig, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			if e := &t.Elements[i]; e.Edit != nil {
				fn(w, e, e.Edit.String(), m)
				return
			}
			if strings.HasPrefix(string(sig), "{CGRect") {
				m.ReturnRect(objc.Rect{})
				return
			}
			m.ReturnRange(objc.Range{})
		})
	}
	text := func(s string) objc.ID {
		if s == "" {
			return 0
		}
		return nsString(s)
	}
	attributed := func(s string) objc.ID {
		return class("NSAttributedString").Send(sel("alloc")).Send(sel("initWithString:"), nsString(s)).Send(sel("autorelease"))
	}
	methods := []objc.Method{
		{Name: "isAccessibilityElement", Sig: objc.Bool, Fn: yes},
		get("accessibilityRole", func(e *access.Element) objc.ID { r, _ := axRole(e); return nsString(r) }),
		get("accessibilitySubrole", func(e *access.Element) objc.ID { _, s := axRole(e); return text(s) }),
		get("accessibilityRoleDescription", func(e *access.Element) objc.ID {
			r, s := axRole(e)
			return objc.ID(axRoleDescription.Call(nsString(r), text(s)))
		}),
		get("accessibilityTitle", func(e *access.Element) objc.ID {
			switch {
			case e.Role == access.Heading:
				return text(axText(e))
			case axTitled(e.Role):
				return text(e.Label)
			}
			return 0
		}),
		get("accessibilityLabel", func(e *access.Element) objc.ID {
			if axTitled(e.Role) || e.Role == access.Text {
				return 0
			}
			return text(e.Label)
		}),
		get("accessibilityHelp", func(e *access.Element) objc.ID { return text(e.Help) }),
		get("accessibilityValue", axValue),
		get("accessibilityMinValue", func(e *access.Element) objc.ID { return nsDouble(e.Min) }),
		get("accessibilityMaxValue", func(e *access.Element) objc.ID { return nsDouble(e.Max) }),
		on("accessibilityParent", objc.IDNone, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			m.ReturnID(w.axObject(t, int(t.Elements[i].Parent)))
		}),
		on("accessibilityChildren", objc.IDNone, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			m.ReturnID(w.axChildren(t, i))
		}),
		on("accessibilityWindow", objc.IDNone, func(w *Window, _ *access.Tree, _ int, m *objc.Msg) { m.ReturnID(w.ns) }),
		on("accessibilityTopLevelUIElement", objc.IDNone, func(w *Window, _ *access.Tree, _ int, m *objc.Msg) { m.ReturnID(w.ns) }),
		on("accessibilityFrame", sigRect, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			m.ReturnRect(w.screenRect(t.Elements[i].Frame))
		}),
		is("isAccessibilityEnabled", func(e *access.Element) bool { return e.State&access.Disabled == 0 }),
		is("isAccessibilityExpanded", func(e *access.Element) bool { return e.State&access.Expanded != 0 }),
		is("isAccessibilitySelected", func(e *access.Element) bool {
			s := access.Selected | access.Checked
			if e.Role == access.MenuItem {
				s = access.Active
			}
			return e.State&s != 0
		}),
		on("isAccessibilityFocused", objc.Bool, func(_ *Window, t *access.Tree, i int, m *objc.Msg) { m.ReturnBool(i == t.Focus) }),
		on("setAccessibilityFocused:", sigVoidBool, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			if m.Bool() {
				w.axDo(t.Elements[i].ID, access.Request{Action: access.Focus})
			}
		}),
		do("accessibilityPerformPress", access.Press),
		do("accessibilityPerformShowMenu", access.ShowMenu),
		do("accessibilityPerformIncrement", access.Increment),
		do("accessibilityPerformDecrement", access.Decrement),

		edit("accessibilityPlaceholderValue", objc.IDNone, func(_ *Window, e *access.Element, _ string, m *objc.Msg) {
			m.ReturnID(text(e.Edit.Placeholder()))
		}),
		edit("accessibilityNumberOfCharacters", sigInt, func(_ *Window, _ *access.Element, s string, m *objc.Msg) {
			m.ReturnUint(utf16Len(s))
		}),
		edit("accessibilitySelectedText", objc.IDNone, func(_ *Window, e *access.Element, s string, m *objc.Msg) {
			from, to := e.Edit.Selection()
			m.ReturnID(nsString(runes(s, from, to)))
		}),
		edit("accessibilitySelectedTextRange", objc.RangeNone, func(_ *Window, e *access.Element, s string, m *objc.Msg) {
			from, to := e.Edit.Selection()
			m.ReturnRange(nsRange(s, from, to))
		}),
		edit("accessibilityVisibleCharacterRange", objc.RangeNone, func(_ *Window, _ *access.Element, s string, m *objc.Msg) {
			m.ReturnRange(objc.Range{Length: utf16Len(s)})
		}),
		edit("accessibilityInsertionPointLineNumber", sigInt, func(_ *Window, e *access.Element, _ string, m *objc.Msg) {
			_, to := e.Edit.Selection()
			m.ReturnInt(e.Edit.LineOf(to))
		}),
		edit("accessibilityStringForRange:", sigIDRange, func(_ *Window, _ *access.Element, s string, m *objc.Msg) {
			from, to := goRange(s, objc.Arg[objc.Range](m))
			m.ReturnID(nsString(runes(s, from, to)))
		}),
		edit("accessibilityAttributedStringForRange:", sigIDRange, func(_ *Window, _ *access.Element, s string, m *objc.Msg) {
			from, to := goRange(s, objc.Arg[objc.Range](m))
			m.ReturnID(attributed(runes(s, from, to)))
		}),
		edit("accessibilityLineForIndex:", sigIntInt, func(_ *Window, e *access.Element, s string, m *objc.Msg) {
			m.ReturnInt(e.Edit.LineOf(runeAt(s, uint(max(m.Int(), 0)))))
		}),
		edit("accessibilityRangeForLine:", sigRangeInt, func(_ *Window, e *access.Element, s string, m *objc.Msg) {
			l := m.Int()
			if l < 0 || l >= e.Edit.Lines() {
				m.ReturnRange(objc.Range{Location: nsNotFound})
				return
			}
			from, to := e.Edit.Line(l)
			m.ReturnRange(nsRange(s, from, to))
		}),
		edit("accessibilityFrameForRange:", sigRectOfRange, func(w *Window, e *access.Element, s string, m *objc.Msg) {
			from, to := goRange(s, objc.Arg[objc.Range](m))
			m.ReturnRect(w.screenRect(e.Edit.Bounds(from, to)))
		}),
		edit("accessibilityRangeForPosition:", sigRangePoint, func(w *Window, e *access.Element, s string, m *objc.Msg) {
			i := e.Edit.Index(w.windowPoint(objc.Arg[objc.Point](m)))
			m.ReturnRange(nsRange(s, i, i+1))
		}),
		edit("accessibilityRangeForIndex:", sigRangeInt, func(_ *Window, _ *access.Element, s string, m *objc.Msg) {
			i := runeAt(s, uint(max(m.Int(), 0)))
			m.ReturnRange(nsRange(s, i, i+1))
		}),
		edit("setAccessibilitySelectedTextRange:", sigVoidRange, func(w *Window, e *access.Element, s string, m *objc.Msg) {
			from, to := goRange(s, objc.Arg[objc.Range](m))
			w.axDo(e.ID, access.Request{Action: access.Select, From: from, To: to})
		}),
		edit("setAccessibilitySelectedText:", objc.VoidID, func(w *Window, e *access.Element, _ string, m *objc.Msg) {
			w.axDo(e.ID, access.Request{Action: access.Insert, Text: nsText(m.ID())})
		}),
		edit("setAccessibilityValue:", objc.VoidID, func(w *Window, e *access.Element, s string, m *objc.Msg) {
			v := nsText(m.ID())
			if w.axDo(e.ID, access.Request{Action: access.Select, To: len([]rune(s))}) {
				w.axDo(e.ID, access.Request{Action: access.Insert, Text: v})
			}
		}),

		// Scrolling into view is an action only the older methods know, and with
		// those the system asks for every action by name.
		on("accessibilityActionNames", objc.IDNone, func(_ *Window, t *access.Tree, i int, m *objc.Msg) {
			names := class("NSMutableArray").Send(sel("array"))
			for _, a := range axActions {
				if t.Elements[i].Can&a.action != 0 {
					names.Send(sel("addObject:"), nsString(a.name))
				}
			}
			m.ReturnID(names)
		}),
		on("accessibilityActionDescription:", sigIDID, func(_ *Window, _ *access.Tree, _ int, m *objc.Msg) {
			m.ReturnID(objc.ID(axActionDescription.Call(m.ID())))
		}),
		on("accessibilityPerformAction:", objc.VoidID, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			name := goString(m.ID())
			for _, a := range axActions {
				if a.name == name {
					w.axDo(t.Elements[i].ID, access.Request{Action: a.action})
				}
			}
		}),
		on("isAccessibilitySelectorAllowed:", sigBoolSEL, func(w *Window, t *access.Tree, i int, m *objc.Msg) {
			s := objc.SEL(m.Uintptr())
			ok, known := axAllowed(&t.Elements[i], names[s])
			if !known {
				ok = w.axObject(t, i).SendSuper(class("NSAccessibilityElement"), sel("isAccessibilitySelectorAllowed:"), s)&0xff != 0
			}
			m.ReturnBool(ok)
		}),
	}
	names = make(map[objc.SEL]string, len(methods))
	for _, m := range methods {
		names[sel(m.Name)] = m.Name
	}
	return methods
}
