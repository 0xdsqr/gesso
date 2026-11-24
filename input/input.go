package input

import "github.com/0xdsqr/vellum/geom"

type Kind uint8

const (
	MouseMove Kind = iota + 1
	MouseDown
	MouseUp
	MouseLeave
	Scroll
	KeyDown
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

	Delta geom.Point

	Key    Key
	Mods   Modifiers
	Repeat bool

	Text string
}

type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorPointer
	CursorText
)
