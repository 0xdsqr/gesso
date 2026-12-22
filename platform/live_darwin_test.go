package platform

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/objc"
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
	mouseMods := uint(nsModShift)
	mouse := func(method string, kind uint, x, y float64, clicks int) {
		ev := class("NSEvent").Send(
			sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
			kind, objc.Point{X: x, Y: y}, mouseMods, 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), 0, clicks, float32(1))
		w.view.Send(sel(method), ev)
	}
	key := func(code uint16, chars string, mods uint) {
		ev := class("NSEvent").Send(
			sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
			uint(10), objc.Point{}, mods, 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), nsString(chars), nsString(chars), false, code)
		w.ns.Send(sel("sendEvent:"), ev)
	}
	full := func(bool) {}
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

		mouseMods = nsModControl
		mouse("mouseDown:", 1, 10, 10, 1)
		check("press with Control", last(input.MouseDown).Button == input.ButtonRight)
		mouseMods = 0
		mouse("mouseUp:", 2, 10, 10, 1)
		check("release after it", last(input.MouseUp).Button == input.ButtonRight)
		mouse("mouseDown:", 1, 10, 10, 1)
		check("plain press", last(input.MouseDown).Button == input.ButtonLeft)
		mouse("mouseUp:", 2, 10, 10, 1)
		mouse("rightMouseDragged:", 7, 40, 50, 1)
		check("drag with the right button", last(input.MouseMove).Pos.X == 40)

		// Through the application, which would keep the first to itself.
		send := func(kind, mods uint, chars string, code uint16) {
			ev := class("NSEvent").Send(
				sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
				kind, objc.Point{}, mods, 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), nsString(chars), nsString(chars), false, code)
			app.nsApp.Send(sel("sendEvent:"), ev)
		}
		if app.nsApp.Send(sel("keyWindow")) == w.ns {
			send(nsEventTypeKeyUp, nsModCommand, "c", 8)
			check("key let go with Command held", last(input.KeyUp).Key == 'c' && last(input.KeyUp).Code == input.CodeC)
		} else {
			fmt.Println("live: another app is in front, so key up with Command was not tested")
		}
		const flagsChanged = 12
		send(flagsChanged, nsModShift|1<<2, "", 60)
		e = last(input.ModifierKey)
		check("right Shift pressed", e.Code == input.CodeRightShift && e.Down && e.Mods == input.Shift)
		send(flagsChanged, 0, "", 60)
		check("right Shift let go", last(input.ModifierKey).Code == input.CodeRightShift && !last(input.ModifierKey).Down)
		if app.nsApp.Send(sel("keyWindow")) == w.ns {
			check("window active", last(input.Activate).Kind == input.Activate)
		}

		text = true
		// Return after an accent key: the text it finishes, then the command.
		w.setMarked("´")
		w.ime.key, w.ime.consumed, w.ime.command = keyDownEvent(w, 36, "\r"), false, false
		w.insertText("´")
		w.command()
		w.command()
		w.ime.key = 0
		n := len(got)
		check("Return after composing", got[n-2].Text == "´" && got[n-1].Key == input.KeyEnter && got[n-1].Text == "")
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

		statusItem(check)
		commands(check)

		finish := func() {
			answers := []int{}
			w.Alert(AlertOptions{Message: "Closing"}, func(b int) { answers = append(answers, b) })
			w.Close()
			check(fmt.Sprintf("answers of an alert whose window closed: %v", answers), slices.Equal(answers, []int{-1}))
			check("closed", !w.IsOpen())
			Quit()
		}
		if os.Getenv("GESSO_LIVE") == "full" { // takes over the screen for some seconds
			after := finish
			finish = func() {
				w.SetFullScreen(true)
				w.SetFullScreen(false)
				w.SetFullScreen(true)
				full = func(on bool) {
					check("full screen", on && w.FullScreen())
					w.SetFullScreen(false)
					full = func(on bool) {
						check("back from full screen", !on && !w.FullScreen())
						after()
					}
				}
			}
		}
		end := finish
		finish = func() { liveAccess(check, end) }
		w.SetCursor(input.CursorText)
		w.SetAppearance(true, gfx.Color{R: 20, G: 20, B: 24, A: 255})
		w.Alert(AlertOptions{Message: "Testing", Buttons: []string{"Yes", "No"}}, func(b int) {
			check(fmt.Sprintf("alert button %d", b), b == 1)
			before := draws
			w.RequestFrame()
			asked := time.Now()
			var wait func()
			wait = func() {
				// The system stops display links for windows nobody can see.
				const visible = 1 << 1
				switch {
				case draws > before:
				case w.ns.Uint(sel("occlusionState"))&visible == 0:
					fmt.Println("live: the window is hidden, so animation was not tested")
				case time.Since(asked) < 3*time.Second:
					time.AfterFunc(10*time.Millisecond, func() { Post(wait) })
					return
				default:
					fail("the display link drew no frame")
				}
				finish()
			}
			wait()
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
				Event:             func(e input.Event) bool { got = append(got, e); return true },
				TextInput:         func() (bool, geom.Rect) { return text, geom.Rect{X: 10, Y: 10, W: 2, H: 18} },
				FullScreenChanged: func(on bool) { Post(func() { full(on) }) },
				FirstFrame: func() {
					shown = true
					Post(steps)
				},
			})
			time.AfterFunc(20*time.Second, func() { Post(func() { fail("timed out"); Quit() }) })
		},
	})
	if err != nil {
		return err
	}
	check("first frame", shown)
	check("notifications", notified)
	return failed
}

// keyDownEvent returns a press of a key in the window.
func keyDownEvent(w *Window, code uint16, chars string) objc.ID {
	return class("NSEvent").Send(
		sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
		uint(10), objc.Point{}, uint(0), 0.0, w.ns.Int(sel("windowNumber")), objc.ID(0), nsString(chars), nsString(chars), false, code)
}

// commands changes the commands while the app runs, and uses their shortcuts.
func commands(check func(what string, ok bool)) {
	bar := app.nsApp.Send(sel("mainMenu"))
	titles := func(m objc.ID) (out []string) {
		for i := range m.Int(sel("numberOfItems")) {
			it := m.Send(sel("itemAtIndex:"), i)
			s := goString(it.Send(sel("title")))
			if sub := it.Send(sel("submenu")); sub != 0 {
				s = goString(sub.Send(sel("title")))
			}
			if it.Bool(sel("isSeparatorItem")) {
				s = "-"
			}
			out = append(out, s)
		}
		return out
	}
	is := func(what string, got []string, want ...string) {
		check(fmt.Sprintf("commands: %s is %q, want %q", what, got, want), slices.Equal(got, want))
	}
	appMenu := bar.Send(sel("itemAtIndex:"), 0).Send(sel("submenu"))
	press := func(chars string, mods uint) bool {
		ev := class("NSEvent").Send(
			sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
			uint(10), objc.Point{}, mods, 0.0, 0, objc.ID(0), nsString(chars), nsString(chars), false, uint16(0))
		return bar.Bool(sel("performKeyEquivalent:"), ev)
	}
	is("the menu bar", titles(bar), "Gesso test", "View", "Window")
	var ran []string
	run := func(s string) func() { return func() { ran = append(ran, s) } }
	SetCommands([]Command{
		{Title: "One", Key: 'j', Mods: input.Command, Run: func() {
			run("one")()
			SetCommands([]Command{
				{Title: "Two", Key: 'k', Mods: input.Command | input.Shift, Run: run("two")},
				{Title: "Off", Key: 'u', Mods: input.Command, Disabled: true, Run: run("off")},
				{Title: "Look", Menu: MenuView, Run: run("look")},
			})
		}},
	})
	is("the menu bar without a View menu", titles(bar), "Gesso test", "Window")
	is("the app menu", titles(appMenu), "One", "-", "Hide Gesso test", "-", "Quit Gesso test")
	press("j", nsModCommand)
	is("the menu bar", titles(bar), "Gesso test", "View", "Window")
	is("the app menu", titles(appMenu), "Two", "Off", "-", "Hide Gesso test", "-", "Quit Gesso test")
	press("j", nsModCommand)
	press("u", nsModCommand)
	press("k", nsModCommand|nsModShift)
	appMenu.Send(sel("update"))
	check("commands: greyed out", appMenu.Send(sel("itemAtIndex:"), 0).Bool(sel("isEnabled")) &&
		!appMenu.Send(sel("itemAtIndex:"), 1).Bool(sel("isEnabled")) && appMenu.Send(sel("itemAtIndex:"), 3).Bool(sel("isEnabled")))
	is("what ran", ran, "one", "two")
	SetCommands(nil)
	is("the empty menu bar", titles(bar), "Gesso test", "Window")
	is("the empty app menu", titles(appMenu), "Hide Gesso test", "-", "Quit Gesso test")
}

// statusItem adds an item to the menu bar, opens and uses its menu, and takes
// it away again.
func statusItem(check func(what string, ok bool)) {
	var ran []string
	run := func(name string) func() { return func() { ran = append(ran, name) } }
	var s *StatusItem
	opened := 0
	s = NewStatusItem(StatusItemOptions{
		Title: "gesso", Tooltip: "Testing", Icon: gfx.NewCanvas(36, 36, 2),
		Menu: func() []MenuItem {
			opened++
			return []MenuItem{
				{Title: fmt.Sprint("Opened ", opened), Disabled: true},
				{Separator: true},
				{Title: "More", Items: []MenuItem{{Title: "Inner", Checked: true, Run: run("inner")}}},
				{Title: "Remove", Key: 'r', Mods: input.Command | input.Shift, Run: func() { run("remove")(); s.Remove() }},
			}
		},
	})
	img := s.button().Send(sel("image"))
	size := s.button().Rect(sel("frame"))
	check(fmt.Sprintf("status item %v", size), goString(s.button().Send(sel("title"))) == "gesso" &&
		goString(s.button().Send(sel("toolTip"))) == "Testing" && img.Bool(sel("isTemplate")) && size.W > 18)
	menu := s.ns.Send(sel("menu"))
	open := func() { menu.Send(sel("delegate")).Send(sel("menuNeedsUpdate:"), menu) }
	item := func(m objc.ID, i int) objc.ID { return m.Send(sel("itemAtIndex:"), i) }
	open()
	open()
	check("status menu", menu.Int(sel("numberOfItems")) == 4 &&
		goString(item(menu, 0).Send(sel("title"))) == "Opened 2" && !item(menu, 0).Bool(sel("isEnabled")) &&
		item(menu, 1).Bool(sel("isSeparatorItem")) &&
		goString(item(menu, 3).Send(sel("keyEquivalent"))) == "r" &&
		item(menu, 3).Uint(sel("keyEquivalentModifierMask")) == nsModCommand|nsModShift)
	sub := item(menu, 2).Send(sel("submenu"))
	check("ticked item", item(sub, 0).Int(sel("state")) == 1)
	sub.Send(sel("performActionForItemAtIndex:"), 0)
	menu.Send(sel("performActionForItemAtIndex:"), 3)
	check(fmt.Sprint("status menu ran ", ran), slices.Equal(ran, []string{"inner", "remove"}))
	s.SetTitle("gone")
	s.SetIcon(nil)
	s.SetTooltip("")
	s.Remove()
	check("removed status item", len(statusItems) == 0)

	s = NewStatusItem(StatusItemOptions{Title: "gesso", Click: run("click")})
	s.button().Send(sel("performClick:"), objc.ID(0))
	s.Remove()
	check("status item click", ran[len(ran)-1] == "click")

	Notify(Notification{Title: "gesso"}, func(err error) {
		check(fmt.Sprint("notifying without a bundle: ", err), errors.Is(err, ErrNotBundled))
	})
	RemoveNotifications("none")
	Post(func() { notifications(check) })
}

// notifications sends and clicks a notification with a stand-in for the
// system's notification centre, which only an application bundle has.
func notifications(check func(what string, ok bool)) {
	if _, err := objc.Load("/System/Library/Frameworks/UserNotifications.framework/UserNotifications"); err != nil {
		check(err.Error(), false)
		return
	}
	var (
		allow     bool
		requests  []objc.ID
		category  objc.ID
		kept      bool // buttons from an earlier run
		removed   string
		clicks    []string
		completed int
	)
	// Like the system, the stand-in answers on another thread.
	answer := func(block objc.ID, args ...any) {
		block = block.Send(sel("copy"))
		go func() {
			block.Invoke(args...)
			block.Send(objc.Sel("release"))
		}()
	}
	centre, err := objc.NewClass("GessoTestCentre", class("NSObject"), nil, []objc.Method{
		{Name: "requestAuthorizationWithOptions:completionHandler:", Sig: "v@:Q@?", Fn: func(_ objc.ID, m *objc.Msg) {
			m.Uint()
			e := objc.ID(0)
			if !allow {
				e = class("NSError").Send(sel("errorWithDomain:code:userInfo:"), nsString("UNErrorDomain"), 1, objc.ID(0)).Send(sel("retain"))
			}
			answer(m.ID(), allow, e)
		}},
		{Name: "addNotificationRequest:withCompletionHandler:", Sig: "v@:@@?", Fn: func(_ objc.ID, m *objc.Msg) {
			requests = append(requests, m.ID().Send(sel("retain")))
			answer(m.ID(), objc.ID(0))
		}},
		{Name: "setNotificationCategories:", Sig: objc.VoidID, Fn: func(_ objc.ID, m *objc.Msg) {
			all := m.ID().Send(sel("allObjects"))
			for i := range all.Uint(sel("count")) {
				if c := all.Send(sel("objectAtIndex:"), i); goString(c.Send(sel("identifier"))) == "old" {
					kept = true
				} else {
					category = c.Send(sel("retain"))
				}
			}
		}},
		{Name: "getNotificationCategoriesWithCompletionHandler:", Sig: "v@:@?", Fn: func(_ objc.ID, m *objc.Msg) {
			none := class("NSArray").Send(sel("array"))
			old := class("UNNotificationCategory").Send(sel("categoryWithIdentifier:actions:intentIdentifiers:options:"), nsString("old"), none, none, uint(0))
			answer(m.ID(), class("NSSet").Send(sel("setWithObject:"), old).Send(sel("retain")))
		}},
		{Name: "removeDeliveredNotificationsWithIdentifiers:", Sig: objc.VoidID, Fn: func(_ objc.ID, m *objc.Msg) {
			removed = goString(m.ID().Send(sel("componentsJoinedByString:"), nsString(" ")))
		}},
	})
	if err != nil {
		check(err.Error(), false)
		return
	}
	self := func(self objc.ID, m *objc.Msg) { m.ReturnID(self) }
	text := func(s string) func(objc.ID, *objc.Msg) {
		return func(_ objc.ID, m *objc.Msg) { m.ReturnID(nsString(s)) }
	}
	response, err := objc.NewClass("GessoTestResponse", class("NSObject"), nil, []objc.Method{
		{Name: "notification", Sig: objc.IDNone, Fn: self},
		{Name: "request", Sig: objc.IDNone, Fn: self},
		{Name: "identifier", Sig: objc.IDNone, Fn: text("news")},
		{Name: "actionIdentifier", Sig: objc.IDNone, Fn: text("gesso.button.1")},
	})
	if err != nil {
		check(err.Error(), false)
		return
	}
	notes.center = centre.Send(sel("alloc")).Send(sel("init"))
	app.opts.NotificationClicked = func(id string, b int) { clicks = append(clicks, fmt.Sprint(id, " ", b)) }

	// Each step runs after the one before has been answered.
	Notify(Notification{Title: "no"}, func(err error) {
		check(fmt.Sprint("notifying when turned off: ", err), errors.Is(err, ErrNotificationsOff) && len(requests) == 0)
		allow = true
		n := Notification{ID: "news", Title: "T", Subtitle: "S", Body: "B", Sound: true, Buttons: []string{"Yes", "No"}}
		Notify(n, func(err error) {
			check(fmt.Sprint("notifying: ", err), err == nil && len(requests) == 1)
			r := requests[0]
			c := r.Send(sel("content"))
			get := func(o objc.ID, name string) string { return goString(o.Send(sel(name))) }
			check("notification", get(r, "identifier") == "news" && get(c, "title") == "T" && get(c, "subtitle") == "S" &&
				get(c, "body") == "B" && c.Send(sel("sound")) != 0)
			actions := category.Send(sel("actions"))
			check("notification buttons", kept && get(c, "categoryIdentifier") == get(category, "identifier") &&
				actions.Uint(sel("count")) == 2 && get(actions.Send(sel("objectAtIndex:"), uint(1)), "title") == "No")
			RemoveNotifications("a", "b")
			check("removed notifications", removed == "a b")

			handled := objc.NewBlock(func(*objc.Msg) { completed++ })
			shown := objc.NewBlock(func(m *objc.Msg) { check("shown in front", m.Uint() == unPresentBanner|unPresentList|unPresentSound) })
			app.delegate.Send(sel("userNotificationCenter:willPresentNotification:withCompletionHandler:"), notes.center, objc.ID(0), shown)
			app.delegate.Send(sel("userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:"),
				notes.center, response.Send(sel("alloc")).Send(sel("init")), handled)
			Post(func() {
				check(fmt.Sprint("notification clicks ", clicks), slices.Equal(clicks, []string{"news 1"}) && completed == 1)
				notified = true
			})
		})
	})
}

// notified is whether notifications ran to its end.
var notified bool
