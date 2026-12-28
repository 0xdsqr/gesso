package platform

import (
	"slices"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/objc"
)

const (
	nsModalResponseOK  = 1
	nsAlertFirstButton = 1000
)

var (
	utLoaded     bool
	colorChanged func(gfx.Color)
)

// OpenFile shows an open panel as a sheet on the window and calls done with
// the chosen paths, or nil if the user cancelled. If the window has closed,
// the panel runs on its own instead.
func (w *Window) OpenFile(o OpenOptions, done func(paths []string)) {
	p := class("NSOpenPanel").Send(sel("openPanel")).Send(sel("retain"))
	p.Send(sel("setCanChooseFiles:"), !o.Folders)
	p.Send(sel("setCanChooseDirectories:"), o.Folders)
	p.Send(sel("setAllowsMultipleSelection:"), o.Multiple)
	p.Send(sel("setCanCreateDirectories:"), o.Folders)
	configurePanel(p, o.Title, o.Message, o.Prompt, o.Directory, o.Extensions)
	w.panel(p, func(ok bool) {
		if !ok {
			done(nil)
			return
		}
		urls := p.Send(sel("URLs"))
		n := urls.Uint(sel("count"))
		paths := make([]string, 0, n)
		for i := range n {
			paths = append(paths, goString(urls.Send(sel("objectAtIndex:"), i).Send(sel("path"))))
		}
		done(paths)
	})
}

// SaveFile shows a save panel as a sheet on the window and calls done with
// the chosen path, or "" if the user cancelled. The system has already asked
// about replacing an existing file. If the window has closed, the panel runs
// on its own instead.
func (w *Window) SaveFile(o SaveOptions, done func(path string)) {
	p := class("NSSavePanel").Send(sel("savePanel")).Send(sel("retain"))
	p.Send(sel("setCanCreateDirectories:"), true)
	if o.Name != "" {
		p.Send(sel("setNameFieldStringValue:"), nsString(o.Name))
	}
	configurePanel(p, o.Title, o.Message, o.Prompt, o.Directory, o.Extensions)
	w.panel(p, func(ok bool) {
		if !ok {
			done("")
			return
		}
		done(goString(p.Send(sel("URL")).Send(sel("path"))))
	})
}

func configurePanel(p objc.ID, title, message, prompt, dir string, exts []string) {
	if title != "" {
		p.Send(sel("setTitle:"), nsString(title))
	}
	if message != "" {
		p.Send(sel("setMessage:"), nsString(message))
	}
	if prompt != "" {
		p.Send(sel("setPrompt:"), nsString(prompt))
	}
	if dir != "" {
		p.Send(sel("setDirectoryURL:"), class("NSURL").Send(sel("fileURLWithPath:isDirectory:"), nsString(dir), true))
	}
	if types := contentTypes(exts); types != 0 {
		p.Send(sel("setAllowedContentTypes:"), types)
	}
}

func contentTypes(exts []string) objc.ID {
	if len(exts) == 0 {
		return 0
	}
	if !utLoaded {
		if _, err := objc.Load("/System/Library/Frameworks/UniformTypeIdentifiers.framework/UniformTypeIdentifiers"); err != nil {
			return 0
		}
		utLoaded = true
	}
	arr := class("NSMutableArray").Send(sel("array"))
	for _, e := range exts {
		if t := class("UTType").Send(sel("typeWithFilenameExtension:"), nsString(e)); t != 0 {
			arr.Send(sel("addObject:"), t)
		}
	}
	return arr
}

// sheet is a panel or alert shown on a window, waiting for its answer.
type sheet struct {
	panel  objc.ID // released when it is over
	block  *objc.Block
	answer func(result int)
	over   bool
}

// finish passes on the answer, once.
func (s *sheet) finish(result int) {
	if !s.over {
		s.over = true
		s.answer(result)
	}
}

// sheetNoAnswer is the result of a sheet that ended without a button.
const sheetNoAnswer = 0

// showSheet shows p, which it releases afterwards, as a sheet on the window and
// calls answer with its result.
func (w *Window) showSheet(p objc.ID, answer func(result int)) {
	s := &sheet{panel: p, answer: answer}
	s.block = objc.NewBlock(func(m *objc.Msg) {
		w.sheets = slices.DeleteFunc(w.sheets, func(o *sheet) bool { return o == s })
		s.finish(m.Int())
		Post(func() {
			p.Send(sel("release"))
			freeLater(s.block) // something may still hold the panel
		})
	})
	w.sheets = append(w.sheets, s)
	p.Send(sel("beginSheetModalForWindow:completionHandler:"), w.ns, s.block)
}

// endSheets ends the sheets of a window that is closing without an answer.
func (w *Window) endSheets() {
	open := slices.Clone(w.sheets)
	for range open {
		if at := w.ns.Send(sel("attachedSheet")); at != 0 {
			w.ns.Send(sel("endSheet:returnCode:"), at, sheetNoAnswer)
		}
	}
	for _, s := range open {
		// The system may leave out telling us, and may still do it later, so
		// the block stays.
		s.finish(sheetNoAnswer)
	}
	w.sheets = nil
}

// panel runs the open or save panel p, which it releases afterwards, as a
// sheet on the window or, if the window has closed, on its own, and calls done
// with whether the user chose something.
func (w *Window) panel(p objc.ID, done func(ok bool)) {
	if w.ns != 0 && w.open {
		w.showSheet(p, func(result int) { done(result == nsModalResponseOK) })
		return
	}
	panels = append(panels, func() {
		done(p.Int(sel("runModal")) == nsModalResponseOK)
		p.Send(sel("release"))
	})
	// Not with Post: functions posted while the panel is open would have to
	// wait for it.
	app.delegate.Send(sel("performSelector:withObject:afterDelay:"), sel("gessoPanel"), objc.ID(0), 0.0)
}

// panels are those waiting to run on their own.
var panels []func()

func runPanels() {
	for len(panels) > 0 && !app.quitting {
		run := panels[0]
		panels = panels[1:]
		run()
	}
	if app.quitting {
		Quit() // asked for while a panel was open, that only closed the panel
	}
}

// Alert shows an alert as a sheet on the window and calls done, if not nil,
// with the index in o.Buttons of the button pressed, or -1 if the window has
// closed or the alert ended without a button.
func (w *Window) Alert(o AlertOptions, done func(button int)) {
	if !w.open {
		if done != nil {
			done(-1)
		}
		return
	}
	a := class("NSAlert").Send(sel("alloc")).Send(sel("init"))
	a.Send(sel("setAlertStyle:"), [...]uint{1, 0, 2}[min(o.Style, AlertCritical)])
	a.Send(sel("setMessageText:"), nsString(o.Message))
	if o.Detail != "" {
		a.Send(sel("setInformativeText:"), nsString(o.Detail))
	}
	buttons := o.Buttons
	if len(buttons) == 0 {
		buttons = []string{"OK"}
	}
	for _, b := range buttons {
		a.Send(sel("addButtonWithTitle:"), nsString(b))
	}
	w.showSheet(a, func(result int) {
		if done != nil {
			done(alertButton(result, len(buttons)))
		}
	})
}

// alertButton returns the index of the button an alert's result names, or
// -1 if it names none, as when the sheet was ended some other way.
func alertButton(result, buttons int) int {
	if i := result - nsAlertFirstButton; i >= 0 && i < buttons {
		return i
	}
	return -1
}

// PickColor shows the system colour panel starting at initial, and calls
// changed each time the user picks a colour, until PickColor is called
// again.
func (w *Window) PickColor(initial gfx.Color, changed func(gfx.Color)) {
	p := class("NSColorPanel").Send(sel("sharedColorPanel"))
	colorChanged = nil
	p.Send(sel("setShowsAlpha:"), true)
	p.Send(sel("setColor:"), nsColorAlpha(initial))
	colorChanged = changed
	p.Send(sel("setTarget:"), app.delegate)
	p.Send(sel("setAction:"), sel("gessoColor:"))
	p.Send(sel("setContinuous:"), true)
	p.Send(sel("orderFront:"), objc.ID(0))
}

func colorFromPanel(sender objc.ID) {
	if colorChanged == nil {
		return
	}
	c := sender.Send(sel("color")).Send(sel("colorUsingColorSpace:"), class("NSColorSpace").Send(sel("sRGBColorSpace")))
	if c == 0 {
		return
	}
	comp := func(name string) uint8 {
		v := c.Float(sel(name))
		return uint8(min(max(v, 0), 1)*255 + 0.5)
	}
	colorChanged(gfx.Color{R: comp("redComponent"), G: comp("greenComponent"), B: comp("blueComponent"), A: comp("alphaComponent")})
}
