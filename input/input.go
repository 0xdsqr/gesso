package input

import "github.com/0xdsqr/gesso/geom"

type Kind uint8

const (
	MouseMove Kind = iota + 1
	MouseDown
	MouseUp
	MouseLeave
	Scroll
	KeyDown
	Magnify
	Rotate
	Swipe
	SmartMagnify
	DragEnter
	DragMove
	DragLeave
	DragDrop
	Compose
)

type Phase uint8

const (
	PhaseNone Phase = iota
	PhaseBegan
	PhaseChanged
	PhaseEnded
)

type Button uint8

const (
	ButtonLeft Button = iota
	ButtonRight
	ButtonMiddle
)

type Modifiers uint8

const (
	Shift Modifiers = 1 << iota
	Control
	Option
	Command
)

type Key rune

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
)

type Event struct {
	Kind   Kind
	Pos    geom.Point
	Button Button
	Clicks int

	Delta    geom.Point
	Phase    Phase
	Momentum bool
	Precise  bool

	Key    Key
	Mods   Modifiers
	Repeat bool

	Text  string
	Paths []string
}

type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorPointer
	CursorText
)
