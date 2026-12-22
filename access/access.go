// Package access describes an interface to assistive technology, such as
// VoiceOver: what is on screen, what it is called, what state it is in and
// what can be done with it.
//
// Most programs never build any of this. The ui package works it out from the
// tree, and the widgets say what they are, so what is left is naming things
// that show no text and describing custom drawings, with
// [github.com/0xdsqr/gesso/ui.Node.Access] and
// [github.com/0xdsqr/gesso/ui.Node.AccessLabel].
package access

import (
	"fmt"
	"strings"

	"github.com/0xdsqr/gesso/geom"
)

// Role is what something in the interface is.
type Role uint8

const (
	// Auto works the role out from the node: something that takes clicks is a
	// button, a text field a text field, and so on. A container is left out,
	// and only what is in it described, unless it is labelled.
	Auto Role = iota
	// Hidden leaves out the node and everything in it, as for decoration.
	Hidden
	// Group is several things that belong together.
	Group
	// Text is text to be read.
	Text
	// Heading is the title of what follows it.
	Heading
	// Image is a picture. Label it, or make it Hidden if it says nothing.
	Image
	// Button does something when pressed.
	Button
	// Link goes somewhere when pressed.
	Link
	// Checkbox is ticked or not, as [Checked] says.
	Checkbox
	// Switch is on or off, as [Checked] says.
	Switch
	// RadioGroup is a set of options, each a Radio, of which one is chosen.
	RadioGroup
	// Radio is one option of a RadioGroup, chosen if it is [Checked].
	Radio
	// TabList is a row of tabs, each a Tab.
	TabList
	// Tab shows its page when pressed. The one on show is [Checked].
	Tab
	// Slider is a number that can be changed. It is moved by passing the left
	// and right arrow keys to its key handler.
	Slider
	// Progress shows how far something has got.
	Progress
	// TextField is text that can be edited.
	TextField
	// PopUp opens a menu of options and shows the chosen one as its Value.
	PopUp
	// Menu is a list of things to do, each a MenuItem.
	Menu
	// MenuItem is a line of a Menu.
	MenuItem
	// List is a list of rows.
	List
	// Dialog is a panel that wants an answer.
	Dialog
)

// State is what condition something is in, as a set of bits.
type State uint8

const (
	// Disabled things cannot be used for now.
	Disabled State = 1 << iota
	// Checked is ticked, on or chosen.
	Checked
	// Selected is one of the selected things in a list.
	Selected
	// Expanded has its menu or details showing.
	Expanded
	// Active is where the arrow keys are in something that has the keyboard
	// focus as a whole, such as a menu.
	Active
	// Indeterminate is progress on something of unknown length.
	Indeterminate
)

// Info is what a program says about a node.
type Info struct {
	// Role is what the node is.
	Role Role
	// State is the condition it is in.
	State State
	// Label is what the node is called. Without one, the text in the node is
	// used, or else its tooltip.
	Label string
	// Value is what the node holds, for a PopUp the chosen option. A Text or
	// Heading is read as its Label and then its Value.
	Value string
	// Help says more than the label does. Without it the tooltip is used.
	Help string
	// Now, Min and Max are the number a Slider or Progress shows and the range
	// it is in.
	Now, Min, Max float64
}

// Action is something assistive technology can ask for, and as a set of bits,
// what an element allows.
type Action uint16

const (
	// Press does what a click does.
	Press Action = 1 << iota
	// ShowMenu opens the context menu.
	ShowMenu
	// Increment moves a slider up by a step.
	Increment
	// Decrement moves a slider down by a step.
	Decrement
	// Focus moves the keyboard focus to the element.
	Focus
	// Reveal scrolls the element into view.
	Reveal
	// Select changes which characters are selected.
	Select
	// Insert replaces the selected characters.
	Insert
)

// Request asks for an action on an element.
type Request struct {
	// Action is the one thing to do.
	Action Action
	// From and To are the characters to Select.
	From, To int
	// Text is what to Insert.
	Text string
}

// Editable is the text in a text field. Places in it are counted in
// characters, meaning runes. What a password field hides is not given, only
// the dots shown for it.
type Editable interface {
	// String returns the text.
	String() string
	// Version changes when the text shown does.
	Version() uint64
	// Selection returns the selected range, which is empty at the caret when
	// nothing is selected.
	Selection() (from, to int)
	// Placeholder returns what an empty field shows.
	Placeholder() string
	// Secret reports whether it is a password field.
	Secret() bool
	// Multiline reports whether the text can have more than one line.
	Multiline() bool
	// Lines returns how many lines the text is broken over.
	Lines() int
	// Line returns the range of characters on line l.
	Line(l int) (from, to int)
	// LineOf returns the line that place i is on.
	LineOf(i int) int
	// Bounds returns the smallest rectangle around a range of characters, in
	// window coordinates.
	Bounds(from, to int) geom.Rect
	// Index returns the place in the text nearest to p.
	Index(p geom.Point) int
}

// Element is something in an interface as assistive technology sees it.
type Element struct {
	Info
	// ID tells the element apart from others, and stays the same from frame to
	// frame. It is never zero.
	ID uint64
	// Parent is the index of the element this one is in, or -1.
	Parent int32
	// End is the index just past the last element inside this one.
	End int32
	// Frame is where it is, in window coordinates.
	Frame geom.Rect
	// Visible is the part of Frame that is not scrolled or cut off.
	Visible geom.Rect
	// Can is the actions it allows.
	Can Action
	// Edit is the text of a TextField, and nil for anything else.
	Edit Editable
}

// Tree is an interface at one moment.
type Tree struct {
	// Elements are in reading order, each followed by the ones inside it.
	Elements []Element
	// Focus is the index of the element with the keyboard focus, or -1.
	Focus int
	// Version changes whenever the tree may have.
	Version uint64

	index map[uint64]int32
}

// Reset empties the tree for reuse.
func (t *Tree) Reset() {
	clear(t.Elements)
	t.Elements, t.Focus = t.Elements[:0], -1
	clear(t.index)
}

// Add appends an element, changing its ID if another has it already, and
// returns its index. Its End is up to the caller once what is inside it has
// been added.
func (t *Tree) Add(e Element) int {
	if t.index == nil {
		t.index = map[uint64]int32{}
	}
	for {
		if _, taken := t.index[e.ID]; e.ID != 0 && !taken {
			break
		}
		e.ID = e.ID*1099511628211 + 1
	}
	i := len(t.Elements)
	e.End = int32(i + 1)
	t.index[e.ID] = int32(i)
	t.Elements = append(t.Elements, e)
	return i
}

// Find returns the index of the element with an ID, or -1.
func (t *Tree) Find(id uint64) int {
	if i, ok := t.index[id]; ok {
		return int(i)
	}
	return -1
}

// Children calls yield with the index of each element directly inside element
// i, or at the top of the tree for -1, until it returns false.
func (t *Tree) Children(i int) func(yield func(int) bool) {
	return func(yield func(int) bool) {
		c, end := i+1, len(t.Elements)
		if i >= 0 {
			end = int(t.Elements[i].End)
		}
		for c < end {
			next := int(t.Elements[c].End)
			if !yield(c) {
				return
			}
			c = next
		}
	}
}

// At returns the index of the innermost element at p, or -1. Of elements that
// overlap, that is the last.
func (t *Tree) At(p geom.Point) int {
	for i := len(t.Elements) - 1; i >= 0; i-- {
		if t.Elements[i].Visible.Contains(p) {
			return i
		}
	}
	return -1
}

// Source is an interface that can be described.
// [github.com/0xdsqr/gesso/ui.Root] is one.
type Source interface {
	// AccessTree returns the interface as it is now. The tree is good until the
	// next call.
	AccessTree() *Tree
	// AccessDo does something to the element with an ID, and reports whether it
	// could.
	AccessDo(id uint64, r Request) bool
}

var roles = [...]string{
	Auto: "auto", Hidden: "hidden", Group: "group", Text: "text", Heading: "heading", Image: "image", Button: "button",
	Link: "link", Checkbox: "checkbox", Switch: "switch", RadioGroup: "radio group", Radio: "radio", TabList: "tab list",
	Tab: "tab", Slider: "slider", Progress: "progress", TextField: "text field", PopUp: "pop-up", Menu: "menu",
	MenuItem: "menu item", List: "list", Dialog: "dialog",
}

// String returns the role's name.
func (r Role) String() string {
	if int(r) < len(roles) {
		return roles[r]
	}
	return "unknown"
}

var states = [...]string{"disabled", "checked", "selected", "expanded", "active", "indeterminate"}

// String writes the tree out for people and tests, a line for each element,
// indented under the one it is in:
//
//	text field "Name" text="Ada" focused
//
// Things that can be used but have no name, which VoiceOver could only call "button",
// are marked "unnamed".
func (t *Tree) String() string {
	var b strings.Builder
	depth := make([]int, len(t.Elements))
	for i := range t.Elements {
		e := &t.Elements[i]
		if e.Parent >= 0 {
			depth[i] = depth[e.Parent] + 1
		}
		b.WriteString(strings.Repeat("  ", depth[i]))
		b.WriteString(e.Role.String())
		if e.Label != "" {
			fmt.Fprintf(&b, " %q", e.Label)
		}
		if e.Value != "" {
			fmt.Fprintf(&b, " value=%q", e.Value)
		}
		if e.Role == Slider || e.Role == Progress && e.State&Indeterminate == 0 {
			fmt.Fprintf(&b, " now=%g of %g to %g", e.Now, e.Min, e.Max)
		}
		if e.Edit != nil {
			fmt.Fprintf(&b, " text=%q", e.Edit.String())
			if p := e.Edit.Placeholder(); p != "" {
				fmt.Fprintf(&b, " placeholder=%q", p)
			}
		}
		if e.Help != "" {
			fmt.Fprintf(&b, " help=%q", e.Help)
		}
		for s, name := range states {
			if e.State&(1<<s) != 0 {
				b.WriteString(" " + name)
			}
		}
		if i == t.Focus {
			b.WriteString(" focused")
		}
		if e.unnamed() {
			b.WriteString(" unnamed")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (e *Element) unnamed() bool {
	if e.Label != "" {
		return false
	}
	switch e.Role {
	case Button, Link, Checkbox, Switch, Radio, Tab, Slider, Progress, PopUp, MenuItem, Image:
		return true
	case TextField:
		return e.Edit == nil || e.Edit.Placeholder() == ""
	}
	return false
}
