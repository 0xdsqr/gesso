package platform

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/perf"
)

func init() {
	runtime.LockOSThread()
}

var app struct {
	opts     Options
	nsApp    objc.ID
	delegate objc.ID
	running  bool
	byView   map[objc.ID]*Window
	byWindow map[objc.ID]*Window
}

// Window is a native window. Its methods must be called on the main
// goroutine, except [Window.InvalidateAfter]. Once the window has closed they
// do nothing, except that [Window.OpenFile] and [Window.SaveFile] then run
// their panels on their own and [Window.Alert] answers -1.
type Window struct {
	opts      WindowOptions
	ns, view  objc.ID
	link      objc.ID
	canvas    *gfx.Canvas
	cursor    input.Cursor
	event     objc.ID
	open      bool
	firstDone bool
	wantFrame bool
	ime       imeState
}

// Run starts the application and blocks until [Quit] is called. Open windows
// from Options.Ready. It must be called from the main goroutine, and only
// once.
func Run(opts Options) error {
	if app.running {
		return errors.New("platform: Run called twice")
	}
	if err := loadFrameworks(); err != nil {
		return err
	}
	if err := registerClasses(); err != nil {
		return err
	}
	perf.Record("platform:frameworks")
	app.opts, app.running = opts, true
	app.byView, app.byWindow = map[objc.ID]*Window{}, map[objc.ID]*Window{}

	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	app.nsApp = class("NSApplication").Send(sel("sharedApplication"))
	app.nsApp.Send(sel("setActivationPolicy:"), nsActivationPolicyRegular)
	app.delegate = class("STAppDelegate").Send(sel("alloc")).Send(sel("init"))
	app.nsApp.Send(sel("setDelegate:"), app.delegate)
	app.nsApp.Send(sel("setMainMenu:"), buildMenu(opts))
	startPosting(app.delegate)
	class("NSDistributedNotificationCenter").Send(sel("defaultCenter")).Send(sel("addObserver:selector:name:object:"),
		app.delegate, sel("stAppearance:"), nsString("AppleInterfaceThemeChangedNotification"), objc.ID(0))
	pool.Send(sel("drain"))

	app.nsApp.Send(sel("run"))
	app.running = false
	return nil
}

// Quit stops the application, making [Run] return.
func Quit() {
	if !app.running {
		return
	}
	app.nsApp.Send(sel("stop:"), objc.ID(0))

	ev := class("NSEvent").Send(
		sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(nsEventTypeApplicationDefine), nsPoint{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0)
	app.nsApp.Send(sel("postEvent:atStart:"), ev, true)
}

// quitEventPending reports whether the Apple event being handled is a
// request to quit.
func quitEventPending() bool {
	ev := class("NSAppleEventManager").Send(sel("sharedAppleEventManager")).Send(sel("currentAppleEvent"))
	return ev != 0 && objc.Send[uint32](ev, sel("eventClass")) == fourCC("aevt") &&
		objc.Send[uint32](ev, sel("eventID")) == fourCC("quit")
}

// fourCC returns the four-character code s, as Apple events use.
func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

// OpenWindow opens a window, centres it on screen, and brings it to the front.
func OpenWindow(o WindowOptions) *Window {
	if o.Width <= 0 || o.Height <= 0 {
		o.Width, o.Height = 1024, 700
	}
	w := &Window{opts: o, canvas: gfx.NewCanvas(1, 1, 1), open: true}

	style := uint(nsStyleTitled | nsStyleClosable | nsStyleMiniaturizable | nsStyleFullSizeView)
	if !o.FixedSize {
		style |= nsStyleResizable
	}
	ns := class("NSWindow").Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		nsRect{Size: nsSize{W: float64(o.Width), H: float64(o.Height)}},
		style, uint(nsBackingStoreBuffered), false)
	ns.Send(sel("setReleasedWhenClosed:"), false)
	ns.Send(sel("setTitle:"), nsString(o.Title))
	ns.Send(sel("setTitlebarAppearsTransparent:"), true)
	ns.Send(sel("setTitleVisibility:"), nsWindowTitleHidden)
	ns.Send(sel("setAppearance:"), appearance(!o.Light))
	if o.TallTitleBar {

		tb := class("NSToolbar").Send(sel("alloc")).Send(sel("initWithIdentifier:"), nsString("gesso"))
		ns.Send(sel("setToolbar:"), tb)
		tb.Send(sel("release"))
		ns.Send(sel("setToolbarStyle:"), nsToolbarStyleUnified)
		ns.Send(sel("setTitlebarSeparatorStyle:"), nsTitlebarSeparatorNone)
	}
	if o.MinWidth > 0 || o.MinHeight > 0 {
		ns.Send(sel("setContentMinSize:"), nsSize{W: float64(o.MinWidth), H: float64(o.MinHeight)})
	}
	ns.Send(sel("setBackgroundColor:"), nsColor(o.Background))
	ns.Send(sel("setDelegate:"), app.delegate)

	v := class("STView").Send(sel("alloc")).Send(sel("init"))
	v.Send(sel("setWantsLayer:"), true)
	v.Send(sel("setLayerContentsRedrawPolicy:"), nsRedrawDuringViewResize)
	ns.Send(sel("setContentView:"), v)
	v.Send(sel("release"))
	ns.Send(sel("makeFirstResponder:"), v)
	area := class("NSTrackingArea").Send(sel("alloc")).Send(
		sel("initWithRect:options:owner:userInfo:"), nsRect{},
		uint(nsTrackingMouseEnteredAndExited|nsTrackingMouseMoved|nsTrackingCursorUpdate|
			nsTrackingActiveInKeyWindow|nsTrackingInVisibleRect),
		v, objc.ID(0))
	v.Send(sel("addTrackingArea:"), area)
	area.Send(sel("release"))
	types := class("NSMutableArray").Send(sel("array"))
	types.Send(sel("addObject:"), pasteboardFileURL)
	types.Send(sel("addObject:"), pasteboardString)
	v.Send(sel("registerForDraggedTypes:"), types)

	w.ns, w.view = ns, v
	first := len(app.byWindow) == 0
	app.byView[v], app.byWindow[ns] = w, w
	ns.Send(sel("center"))
	w.Focus()
	if first {
		perf.Record("platform:window")
	}
	return w
}

// Invalidate asks for the window to be redrawn soon.
func (w *Window) Invalidate() {
	if w.open {
		w.view.Send(sel("setNeedsDisplay:"), true)
	}
}

// InvalidateAfter calls [Window.Invalidate] after d, as for a blinking caret.
// It may be called from any goroutine.
func (w *Window) InvalidateAfter(d time.Duration) {
	time.AfterFunc(d, func() { Post(w.Invalidate) })
}

// RequestFrame asks for a redraw on the next display refresh. Animations call
// it every frame they move.
func (w *Window) RequestFrame() {
	if !w.open || w.wantFrame {
		return
	}
	w.wantFrame = true
	if w.link == 0 && objc.Send[bool](w.view, sel("respondsToSelector:"), sel("displayLinkWithTarget:selector:")) {

		w.link = w.view.Send(sel("displayLinkWithTarget:selector:"), w.view, sel("stTick:"))
		w.link.Send(sel("retain"))
		w.link.Send(sel("addToRunLoop:forMode:"), class("NSRunLoop").Send(sel("mainRunLoop")), runLoopCommonModes)
	}
	if w.link != 0 {
		w.link.Send(sel("setPaused:"), false)
		return
	}
	w.view.Send(sel("performSelector:withObject:afterDelay:"), sel("stTick:"), objc.ID(0), 1.0/60)
}

// SetCursor changes the pointer shape over the window.
func (w *Window) SetCursor(c input.Cursor) {
	if !w.open || c == w.cursor {
		return
	}
	w.cursor = c
	nsCursor(c).Send(sel("set"))
}

// StartDrag moves the window with the pointer, as when dragging a title bar.
// Call it while handling a left MouseDown; at any other time it returns false
// and does nothing.
func (w *Window) StartDrag() bool {
	if !w.open || w.event == 0 || objc.Send[uint](w.event, sel("type")) != nsEventTypeLeftMouseDown {
		return false
	}
	w.ns.Send(sel("performWindowDragWithEvent:"), w.event)
	return true
}

// TitleBarDoubleClick does what the user's settings say a double click on a
// title bar should: zoom, minimise, or nothing.
func (w *Window) TitleBarDoubleClick() {
	if !w.open {
		return
	}
	defaults := class("NSUserDefaults").Send(sel("standardUserDefaults"))
	switch goString(defaults.Send(sel("stringForKey:"), nsString("AppleActionOnDoubleClick"))) {
	case "None":
	case "Minimize":
		w.ns.Send(sel("performMiniaturize:"), objc.ID(0))
	default:
		w.ns.Send(sel("performZoom:"), objc.ID(0))
	}
}

// SetAppearance switches the window between light and dark and sets the
// colour shown behind frames.
func (w *Window) SetAppearance(dark bool, bg gfx.Color) {
	if !w.open {
		return
	}
	w.ns.Send(sel("setAppearance:"), appearance(dark))
	w.ns.Send(sel("setBackgroundColor:"), nsColor(bg))
	w.Invalidate()
}

// SystemDark reports whether the system is in dark mode.
func SystemDark() bool {
	v := class("NSUserDefaults").Send(sel("standardUserDefaults")).Send(sel("stringForKey:"), nsString("AppleInterfaceStyle"))
	return v != 0 && goString(v) == "Dark"
}

func appearance(dark bool) objc.ID {
	name := aquaName
	if dark {
		name = darkAquaName
	}
	return class("NSAppearance").Send(sel("appearanceNamed:"), name)
}

// nsColor returns c as an opaque NSColor, for window backgrounds.
func nsColor(c gfx.Color) objc.ID {
	c.A = 255
	return nsColorAlpha(c)
}

// nsColorAlpha returns c as an NSColor, keeping its alpha.
func nsColorAlpha(c gfx.Color) objc.ID {
	return class("NSColor").Send(sel("colorWithSRGBRed:green:blue:alpha:"),
		float64(c.R)/255, float64(c.G)/255, float64(c.B)/255, float64(c.A)/255)
}

// Focus brings the window to the front and makes it receive keys.
func (w *Window) Focus() {
	if !w.open {
		return
	}
	w.ns.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	app.nsApp.Send(sel("activateIgnoringOtherApps:"), true)
}

// Close closes the window, as if the user clicked its close button.
func (w *Window) Close() {
	if w.open {
		w.ns.Send(sel("close"))
	}
}

// IsOpen reports whether the window is still open.
func (w *Window) IsOpen() bool { return w.open }

func (w *Window) closed() {
	w.open = false
	if w.link != 0 {
		w.link.Send(sel("invalidate"))
		w.link.Send(sel("release"))
		w.link = 0
	}
	delete(app.byView, w.view)
	delete(app.byWindow, w.ns)
	w.ns.Send(sel("autorelease"))
	if w.opts.Closed != nil {
		w.opts.Closed()
	}
}

func (w *Window) tick() {
	if w.wantFrame {
		w.wantFrame = false
		w.view.Send(sel("setNeedsDisplay:"), true)
		return
	}
	if w.link != 0 {
		w.link.Send(sel("setPaused:"), true)
	}
}

func (w *Window) present() {
	bounds := objc.Send[nsRect](w.view, sel("bounds"))
	scale := objc.Send[float64](w.ns, sel("backingScaleFactor"))
	pw := int(math.Round(bounds.Size.W * scale))
	ph := int(math.Round(bounds.Size.H * scale))
	if pw <= 0 || ph <= 0 || w.opts.Draw == nil {
		return
	}
	c := w.canvas
	c.Resize(pw, ph, float32(scale))
	c.Damage = geom.Rect{W: float32(bounds.Size.W), H: float32(bounds.Size.H)}
	w.opts.Draw(c)
	if c.Damage.Empty() && w.firstDone {
		return
	}

	img := cgImage(c.Pix, c.Width, c.Height, c.Stride)
	layer := w.view.Send(sel("layer"))
	layer.Send(sel("setContentsScale:"), scale)
	layer.Send(sel("setContents:"), objc.ID(img))
	cgImageRelease(img)

	if !w.firstDone {
		w.firstDone = true

		w.view.Send(sel("performSelector:withObject:afterDelay:"), sel("stFirstFrame"), objc.ID(0), 0.0)
	}
}

const nsDragOperationCopy = 1

func dragOp(view, info objc.ID, kind input.Kind) uint {
	w := app.byView[view]
	if w == nil {
		return 0
	}
	if w.dispatch(0, dragEvent(view, info, kind)) {
		return nsDragOperationCopy
	}
	return 0
}

func onView(fn func(w *Window, ev objc.ID)) func(objc.ID, objc.SEL, objc.ID) {
	return func(self objc.ID, _ objc.SEL, ev objc.ID) {
		if w := app.byView[self]; w != nil {
			fn(w, ev)
		}
	}
}

func registerClasses() error {
	_, err := objc.RegisterClass("STAppDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("applicationDidFinishLaunching:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			perf.Record("platform:launched")
			if app.opts.Ready != nil {
				app.opts.Ready()
			}
		}},
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint {
			Quit()
			// A quit Apple event, which the Dock, scripts and logging out
			// or restarting send, waits for an answer, and cancelling would
			// cancel the logout. Agreeing is safe: AppKit finishes quitting
			// only on a later turn of the run loop, which Quit has stopped,
			// so Run still returns. Quitting from the menu has nobody
			// waiting, and agreeing there would exit at once.
			if quitEventPending() {
				return nsTerminateNow
			}
			return nsTerminateCancel
		}},
		{Cmd: sel("windowWillClose:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
			if w := app.byWindow[note.Send(sel("object"))]; w != nil {
				w.closed()
			}
		}},
		{Cmd: sel("stDrain"), Fn: func(objc.ID, objc.SEL) { drainPosted() }},
		{Cmd: sel("stColor:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) { colorFromPanel(sender) }},
		{Cmd: sel("stAppearance:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			if app.opts.AppearanceChanged != nil {
				app.opts.AppearanceChanged()
			}
		}},
		{Cmd: sel("stCommand:"), Fn: func(_ objc.ID, _ objc.SEL, item objc.ID) {
			i := objc.Send[int](item, sel("tag"))
			if i >= 0 && i < len(app.opts.Commands) && app.opts.Commands[i].Run != nil {
				app.opts.Commands[i].Run()
			}
		}},
	})
	if err != nil {
		return fmt.Errorf("platform: register app delegate: %w", err)
	}
	_, err = objc.RegisterClass("STView", objc.GetClass("NSView"), []*objc.Protocol{objc.GetProtocol("NSTextInputClient"), objc.GetProtocol("NSDraggingSource")}, nil, append([]objc.MethodDef{
		{Cmd: sel("wantsUpdateLayer"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("isOpaque"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("updateLayer"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := app.byView[self]; w != nil {
				w.present()
			}
		}},
		{Cmd: sel("viewDidChangeBackingProperties"), Fn: func(self objc.ID, _ objc.SEL) {
			self.Send(sel("setNeedsDisplay:"), true)
		}},
		{Cmd: sel("stTick:"), Fn: onView(func(w *Window, _ objc.ID) { w.tick() })},
		{Cmd: sel("stFirstFrame"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := app.byView[self]; w != nil && w.opts.FirstFrame != nil {
				w.opts.FirstFrame()
			}
		}},
		{Cmd: sel("mouseDown:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.commitMarked()
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseDown, input.ButtonLeft))
		})},
		{Cmd: sel("mouseUp:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseUp, input.ButtonLeft))
		})},
		{Cmd: sel("rightMouseDown:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.commitMarked()
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseDown, input.ButtonRight))
		})},
		{Cmd: sel("rightMouseUp:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseUp, input.ButtonRight))
		})},
		{Cmd: sel("mouseMoved:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseMove, input.ButtonLeft))
		})},
		{Cmd: sel("mouseDragged:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, mouseEvent(w.view, ev, input.MouseMove, input.ButtonLeft))
		})},
		{Cmd: sel("mouseExited:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, input.Event{Kind: input.MouseLeave})
		})},
		{Cmd: sel("scrollWheel:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, scrollEvent(w.view, ev))
		})},
		{Cmd: sel("magnifyWithEvent:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, gestureEvent(w.view, ev, input.Magnify))
		})},
		{Cmd: sel("rotateWithEvent:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, gestureEvent(w.view, ev, input.Rotate))
		})},
		{Cmd: sel("swipeWithEvent:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, gestureEvent(w.view, ev, input.Swipe))
		})},
		{Cmd: sel("smartMagnifyWithEvent:"), Fn: onView(func(w *Window, ev objc.ID) {
			w.dispatch(ev, gestureEvent(w.view, ev, input.SmartMagnify))
		})},
		{Cmd: sel("draggingEntered:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) uint {
			return dragOp(self, info, input.DragEnter)
		}},
		{Cmd: sel("draggingUpdated:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) uint {
			return dragOp(self, info, input.DragMove)
		}},
		{Cmd: sel("draggingExited:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) {
			dragOp(self, info, input.DragLeave)
		}},
		{Cmd: sel("prepareForDragOperation:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("performDragOperation:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) bool {
			return dragOp(self, info, input.DragDrop) != 0
		}},
		{Cmd: sel("cursorUpdate:"), Fn: onView(func(w *Window, _ objc.ID) {
			nsCursor(w.cursor).Send(sel("set"))
		})},
	}, append(imeMethods(), dragSourceMethods()...)...))
	if err != nil {
		return fmt.Errorf("platform: register view: %w", err)
	}
	return nil
}

func buildMenu(opts Options) objc.ID {
	menu := func(title string) objc.ID {
		m := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title))
		return m.Send(sel("autorelease"))
	}
	item := func(label, action, key string) objc.ID {
		var act objc.SEL
		if action != "" {
			act = sel(action)
		}
		it := class("NSMenuItem").Send(sel("alloc")).Send(
			sel("initWithTitle:action:keyEquivalent:"), nsString(label), act, nsString(key))
		return it.Send(sel("autorelease"))
	}
	separator := func() objc.ID { return class("NSMenuItem").Send(sel("separatorItem")) }
	commands := func(m objc.ID, which Menu) int {
		n := 0
		for i, c := range opts.Commands {
			if c.Menu != which {
				continue
			}
			key := ""
			if c.Key != 0 && c.Key < 0x110000 {
				key = string(rune(c.Key))
			}
			it := item(c.Title, "stCommand:", key)
			it.Send(sel("setTarget:"), app.delegate)
			it.Send(sel("setTag:"), i)
			if key != "" {
				it.Send(sel("setKeyEquivalentModifierMask:"), nsModifierMask(c.Mods))
			}
			m.Send(sel("addItem:"), it)
			n++
		}
		return n
	}
	submenu := func(bar objc.ID, m objc.ID) {
		holder := item("", "", "")
		holder.Send(sel("setSubmenu:"), m)
		bar.Send(sel("addItem:"), holder)
	}

	bar := menu("")
	appMenu := menu(opts.Name)
	if commands(appMenu, MenuApp) > 0 {
		appMenu.Send(sel("addItem:"), separator())
	}
	appMenu.Send(sel("addItem:"), item("Hide "+opts.Name, "hide:", "h"))
	appMenu.Send(sel("addItem:"), separator())
	appMenu.Send(sel("addItem:"), item("Quit "+opts.Name, "terminate:", "q"))
	submenu(bar, appMenu)

	viewMenu := menu("View")
	if commands(viewMenu, MenuView) > 0 {
		submenu(bar, viewMenu)
	}

	winMenu := menu("Window")
	winMenu.Send(sel("addItem:"), item("Minimize", "performMiniaturize:", "m"))
	winMenu.Send(sel("addItem:"), item("Close", "performClose:", "w"))
	submenu(bar, winMenu)
	app.nsApp.Send(sel("setWindowsMenu:"), winMenu)
	return bar
}
