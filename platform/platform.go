package platform

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

type Options struct {
	Name     string
	Commands []Command

	Ready func()

	AppearanceChanged func()
}

type Menu uint8

const (
	MenuApp Menu = iota
	MenuView
)

type Command struct {
	Menu  Menu
	Title string
	Key   input.Key
	Mods  input.Modifiers
	Run   func()
}

type WindowOptions struct {
	Title               string
	Width, Height       float32
	MinWidth, MinHeight float32
	FixedSize           bool
	Background          gfx.Color
	Light               bool

	TallTitleBar bool

	Draw func(c *gfx.Canvas)

	Event func(ev input.Event) bool

	FirstFrame func()

	Closed func()

	TextInput func() (active bool, caret geom.Rect)
}

const (
	TallTitleBarCentre      = 26
	TallTitleBarControlsEnd = 73
)
