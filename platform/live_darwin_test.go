package platform

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/internal/objc"
)

// With GESSO_LIVE=1 the tests first open a real window and have AppKit
// deliver events to it, which needs a logged-in desktop and the main thread,
// so it runs here rather than in a test function.
func TestMain(m *testing.M) {
	if os.Getenv("GESSO_LIVE") != "" {
		if err := live(); err != nil {
			fmt.Fprintln(os.Stderr, "live:", err)
			os.Exit(1)
		}
		fmt.Println("live: ok")
	}
	os.Exit(m.Run())
}

func live() error {
	var (
		w      *Window
		got    []input.Event
		draws  int
		shown  bool
		failed error
	)
	fail := func(f string, a ...any) {
		if failed == nil {
			failed = fmt.Errorf(f, a...)
		}
	}
	check := func(what string, ok bool) {
		if !ok {
			fail("%s; events so far: %+v", what, got)
		}
	}
	// last reports the latest event of a kind.
	last := func(k input.Kind) input.Event {
		for _, e := range slices.Backward(got) {
			if e.Kind == k {
				return e
			}
		}
		return input.Event{}
	}
	// Mouse events go straight to the view: the window would swallow a click
	// while another app is active.
	mouse := func(method string, kind uint, x, y float64, clicks int) {
		ev := class("NSEvent").Send(
			sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
			kind, objc.Point{X: x, Y: y}, uint(nsModShift), 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), 0, clicks, float32(1))
		w.view.Send(sel(method), ev)
	}
	key := func(code uint16, chars string, mods uint) {
		ev := class("NSEvent").Send(
			sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
			uint(10), objc.Point{}, mods, 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), nsString(chars), nsString(chars), false, code)
		w.ns.Send(sel("sendEvent:"), ev)
	}
	text := false
	steps := func() {
		v := w.view
		mouse("mouseDown:", 1, 100, 180, 1)
		e := last(input.MouseDown)
		check("mouse down", e.Pos == geom.Point{X: 100, Y: 220} && e.Clicks == 1 && e.Mods == input.Shift && e.Button == input.ButtonLeft)
		mouse("mouseUp:", 2, 101, 179, 1)
		check("mouse up", last(input.MouseUp).Pos == geom.Point{X: 101, Y: 221})
		key(0, "a", 0)
		check("key", last(input.KeyDown).Text == "a" && last(input.KeyDown).Key == 'a')
		key(126, "", 0)
		check("arrow key", last(input.KeyDown).Key == input.KeyArrowUp)

		text = true
		key(1, "s", 0)
		check("key through the input method", last(input.KeyDown).Text == "s")
		v.Send(sel("setMarkedText:selectedRange:replacementRange:"), nsString("か👋"), objc.Range{}, objc.Range{Location: nsNotFound})
		check("composition", last(input.Compose).Text == "か👋" && v.Bool(sel("hasMarkedText")))
		r := v.Rect(sel("firstRectForCharacterRange:actualRange:"), objc.Range{}, uintptr(0))
		check(fmt.Sprintf("caret rectangle %v", r), r.W == 2 && r.H == 18 && r.X > 0)
		check("character index", v.Uint(sel("characterIndexForPoint:"), objc.Point{}) == nsNotFound)
		v.Send(sel("insertText:replacementRange:"), nsString("家"), objc.Range{Location: nsNotFound})
		check("committed text", last(input.KeyDown).Text == "家" && !v.Bool(sel("hasMarkedText")))
		text = false

		old := ClipboardText()
		SetClipboardText("gesso ✓")
		check("clipboard", ClipboardText() == "gesso ✓")
		SetClipboardText(old)

		w.SetCursor(input.CursorText)
		w.SetAppearance(true, gfx.Color{R: 20, G: 20, B: 24, A: 255})
		w.Alert(AlertOptions{Message: "Testing", Buttons: []string{"Yes", "No"}}, func(b int) {
			check(fmt.Sprintf("alert button %d", b), b == 1)
			before := draws
			w.RequestFrame()
			time.AfterFunc(300*time.Millisecond, func() {
				Post(func() {
					// The system stops display links for windows nobody can see.
					const visible = 1 << 1
					if w.ns.Uint(sel("occlusionState"))&visible != 0 {
						check("display link drew a frame", draws > before)
					} else {
						fmt.Println("live: the window is hidden, so animation was not tested")
					}
					w.Close()
					check("closed", !w.IsOpen())
					Quit()
				})
			})
		})
		time.AfterFunc(600*time.Millisecond, func() {
			Post(func() { w.ns.Send(sel("endSheet:returnCode:"), w.ns.Send(sel("attachedSheet")), nsAlertFirstButton+1) })
		})
	}
	err := Run(Options{
		Name:     "Gesso test",
		Commands: []Command{{Title: "Do it", Key: 'd', Mods: input.Command, Menu: MenuView, Run: func() {}}},
		Ready: func() {
			w = OpenWindow(WindowOptions{
				Title: "Gesso test", Width: 600, Height: 400, MinWidth: 100, MinHeight: 100, TallTitleBar: true,
				Draw: func(c *gfx.Canvas) {
					draws++
					c.Clear(gfx.Color{R: 250, G: 250, B: 250, A: 255})
				},
				Event:     func(e input.Event) bool { got = append(got, e); return true },
				TextInput: func() (bool, geom.Rect) { return text, geom.Rect{X: 10, Y: 10, W: 2, H: 18} },
				FirstFrame: func() {
					shown = true
					Post(steps)
				},
			})
			time.AfterFunc(10*time.Second, func() { Post(func() { fail("timed out"); Quit() }) })
		},
	})
	if err != nil {
		return err
	}
	check("first frame", shown)
	return failed
}
