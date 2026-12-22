// Package input defines the platform-neutral events a window delivers to
// the UI: mouse, scroll, keyboard, trackpad gestures, drag and drop, and
// input method composition.
package input

import "github.com/0xdsqr/gesso/geom"

// Kind says what an [Event] describes and which of its fields are set.
type Kind uint8

const (
	// MouseMove is the pointer moving, with or without a button held.
	MouseMove Kind = iota + 1
	// MouseDown is a button press. Clicks counts presses in quick succession.
	MouseDown
	// MouseUp is a button release.
	MouseUp
	// MouseLeave is the pointer leaving the window.
	MouseLeave
	// Scroll is a wheel or trackpad scroll by Delta, with Phase, Momentum
	// and Precise describing where it came from.
	Scroll
	// KeyDown is a key press. Key names the key and Text holds any
	// characters it types.
	KeyDown
	// Magnify is a pinch, with the change in scale in Delta.X.
	Magnify
	// Rotate is a two-finger rotation, in degrees counter-clockwise, in
	// Delta.X.
	Rotate
	// Swipe is a trackpad swipe, with its direction in Delta.
	Swipe
	// SmartMagnify is a two-finger double tap asking to zoom in or out.
	SmartMagnify
	// DragEnter is a drag from another app, or one the window handed to the
	// system, entering the window. Paths or Text holds what is being dragged.
	DragEnter
	// DragMove is a drag moving over the window.
	DragMove
	// DragLeave is a drag leaving the window or being cancelled.
	DragLeave
	// DragDrop is a drag being dropped on the window.
	DragDrop
	// Compose carries input method text that is still being composed.
	// Text is the marked text; an empty Text ends composition.
	Compose
	// DragEnd is a drag the window handed to the system finishing, whether
	// it was dropped in another app, back on the window, or cancelled.
	DragEnd
	// KeyUp is a key being let go. Key and Code name it.
	KeyUp
	// ModifierKey is Shift, Control, Option, Command, Caps Lock or Fn being
	// pressed or let go: Code says which, Down whether it was pressed, and
	// Mods what is held now.
	ModifierKey
	// Activate is the window starting to receive keys.
	Activate
	// Deactivate is the window no longer receiving keys. Keys held at that
	// moment are let go without a KeyUp for them.
	Deactivate
)

// Phase is the stage of a continuous gesture or trackpad scroll.
type Phase uint8

const (
	// PhaseNone means the event is not part of a phased gesture, such as a
	// notched mouse wheel.
	PhaseNone Phase = iota
	// PhaseBegan is the first event of a gesture.
	PhaseBegan
	// PhaseChanged is a gesture continuing.
	PhaseChanged
	// PhaseEnded is a gesture finishing or being cancelled.
	PhaseEnded
)

// Button identifies a mouse button.
type Button uint8

const (
	// ButtonLeft is the primary button.
	ButtonLeft Button = iota
	// ButtonRight is the secondary button.
	ButtonRight
	// ButtonMiddle is the middle button or wheel press.
	ButtonMiddle
)

// Modifiers is a set of modifier keys held during an event.
type Modifiers uint8

const (
	// Shift is the Shift key.
	Shift Modifiers = 1 << iota
	// Control is the Control key.
	Control
	// Option is the Option (Alt) key.
	Option
	// Command is the Command key.
	Command
)

// Key identifies a key. Printable keys are their lower-case rune; keys that
// type nothing have the named values below, placed above the Unicode range
// so they never collide with a rune.
type Key rune

// Named keys.
const (
	KeyEnter Key = 0x110000 + iota
	KeyEscape
	KeyTab
	KeyBackspace
	KeyDelete
	KeyArrowUp
	KeyArrowDown
	KeyArrowLeft
	KeyArrowRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeySpace
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// Code is the place of a key on the keyboard, as numbered by the USB
// standard's keyboard page. The key right of Tab is CodeQ on every keyboard,
// also on a French one where it types an A.
type Code uint16

// Codes of the keys of a full keyboard.
const (
	CodeA Code = 0x04 + iota
	CodeB
	CodeC
	CodeD
	CodeE
	CodeF
	CodeG
	CodeH
	CodeI
	CodeJ
	CodeK
	CodeL
	CodeM
	CodeN
	CodeO
	CodeP
	CodeQ
	CodeR
	CodeS
	CodeT
	CodeU
	CodeV
	CodeW
	CodeX
	CodeY
	CodeZ
	Code1
	Code2
	Code3
	Code4
	Code5
	Code6
	Code7
	Code8
	Code9
	Code0
	CodeEnter
	CodeEscape
	CodeBackspace
	CodeTab
	CodeSpace
	CodeMinus
	CodeEqual
	CodeLeftBracket
	CodeRightBracket
	CodeBackslash
	CodeNonUSHash
	CodeSemicolon
	CodeQuote
	CodeBackquote
	CodeComma
	CodePeriod
	CodeSlash
	CodeCapsLock
	CodeF1
	CodeF2
	CodeF3
	CodeF4
	CodeF5
	CodeF6
	CodeF7
	CodeF8
	CodeF9
	CodeF10
	CodeF11
	CodeF12
	CodePrintScreen
	CodeScrollLock
	CodePause
	CodeInsert
	CodeHome
	CodePageUp
	CodeDelete
	CodeEnd
	CodePageDown
	CodeArrowRight
	CodeArrowLeft
	CodeArrowDown
	CodeArrowUp
	CodeNumLock
	CodeKeypadDivide
	CodeKeypadMultiply
	CodeKeypadMinus
	CodeKeypadPlus
	CodeKeypadEnter
	CodeKeypad1
	CodeKeypad2
	CodeKeypad3
	CodeKeypad4
	CodeKeypad5
	CodeKeypad6
	CodeKeypad7
	CodeKeypad8
	CodeKeypad9
	CodeKeypad0
	CodeKeypadPeriod
	CodeNonUSBackslash
	CodeMenu
	CodePower
	CodeKeypadEqual
	CodeF13
	CodeF14
	CodeF15
	CodeF16
	CodeF17
	CodeF18
	CodeF19
	CodeF20
)

// Codes of the keys of Japanese keyboards, the modifier keys, and Fn, which
// the USB standard leaves out and gets a number of its own here.
const (
	CodeKeypadComma  Code = 0x85
	CodeRo           Code = 0x87
	CodeYen          Code = 0x89
	CodeKana         Code = 0x90
	CodeEisu         Code = 0x91
	CodeLeftControl  Code = 0xE0
	CodeLeftShift    Code = 0xE1
	CodeLeftOption   Code = 0xE2
	CodeLeftCommand  Code = 0xE3
	CodeRightControl Code = 0xE4
	CodeRightShift   Code = 0xE5
	CodeRightOption  Code = 0xE6
	CodeRightCommand Code = 0xE7
	CodeFn           Code = 0x100
)

// Event is one input event. Which fields are set depends on Kind.
type Event struct {
	// Kind says what happened.
	Kind Kind
	// Pos is the pointer position in window coordinates.
	Pos geom.Point
	// Button is the mouse button for MouseDown and MouseUp.
	Button Button
	// Clicks counts presses in quick succession: 2 for a double click.
	Clicks int

	// Delta is the scroll distance in points, or the gesture amount for
	// Magnify, Rotate and Swipe.
	Delta geom.Point
	// Phase is the stage of a trackpad scroll or gesture.
	Phase Phase
	// Momentum reports that a scroll is inertia after the fingers lifted.
	Momentum bool
	// Precise reports pixel-precise deltas from a trackpad or Magic Mouse,
	// rather than notched wheel lines.
	Precise bool

	// Key is the key for KeyDown and KeyUp, or 0 for one that has no name here
	// and types nothing.
	Key Key
	// Code is which key of the keyboard it is for KeyDown, KeyUp and
	// ModifierKey, whatever the keyboard layout makes of it.
	Code Code
	// Down reports, for ModifierKey, that the key was pressed.
	Down bool
	// Mods are the modifier keys held.
	Mods Modifiers
	// Repeat reports that a KeyDown comes from the key being held down.
	Repeat bool

	// Text is typed characters for KeyDown, marked text for Compose, or
	// dragged text for drag events.
	Text string
	// Paths are the file paths being dragged for drag events.
	Paths []string
	// Own reports, for drag events, that the drag is one this window handed
	// to the system.
	Own bool
	// Dropped reports, for DragEnd, that something took the drop; it is
	// false when the drag was cancelled or refused.
	Dropped bool
}

// Cursor is the pointer shape a window shows.
type Cursor uint8

const (
	// CursorDefault is the arrow.
	CursorDefault Cursor = iota
	// CursorPointer is the pointing hand used over links and buttons.
	CursorPointer
	// CursorText is the I-beam used over editable text.
	CursorText
	// CursorResizeX is used over what is dragged left and right to resize.
	CursorResizeX
	// CursorResizeY is used over what is dragged up and down to resize.
	CursorResizeY
)
