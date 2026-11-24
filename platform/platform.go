package platform

import (
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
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
}

const (
	TallTitleBarCentre      = 26
	TallTitleBarControlsEnd = 73
)
