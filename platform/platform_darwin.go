package platform

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/objc"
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
	quitting bool
	byView   map[objc.ID]*Window
	byWindow map[objc.ID]*Window

	menuBar, appMenu, viewMenu objc.ID
	commandItems               []objc.ID // and the line under those in the app menu
}

// Window is a native window. Its methods must be called on the main
// goroutine, except [Window.InvalidateAfter]. Once the window has closed they
// do nothing, except that [Window.OpenFile] and [Window.SaveFile] then run
// their panels on their own and [Window.Alert] answers -1.
type Window struct {
	opts                 WindowOptions
	ns, view             objc.ID
	link                 objc.ID
	canvas               *gfx.Canvas
	surfaces             surfaces
	cursor               input.Cursor
	event                objc.ID
	open, opening        bool
	firstDone            bool
	wantFrame            bool
	ime                  imeState
	controlClick         bool // a press with Control stands for the right button
	fullScreen, wantFull bool
	sheets               []*sheet
	ax                   axState
}

// Run starts the application and blocks until [Quit] is called. Open windows
// from Options.Ready. It must be called from the main goroutine, and only
// once.
func Run(opts Options) error {
	if app.running {
		return errors.New("platform: Run called twice")
	}
	if err := needFrameworks(); err != nil {
		return err
	}
	if err := registerClasses(); err != nil {
		return err
	}
	perf.Record("platform:frameworks")
	app.opts, app.running = opts, true
	app.byView, app.byWindow = map[objc.ID]*Window{}, map[objc.ID]*Window{}

	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	app.nsApp = class("GessoApplication").Send(sel("sharedApplication"))
	policy := nsActivationPolicyRegular
	if opts.MenuBarOnly || menuBarBundle() {
		policy = nsActivationPolicyAccessory
	}
	app.nsApp.Send(sel("setActivationPolicy:"), policy)
	app.delegate = class("GessoAppDelegate").Send(sel("alloc")).Send(sel("init"))
	app.nsApp.Send(sel("setDelegate:"), app.delegate)
	app.nsApp.Send(sel("setMainMenu:"), buildMenu(opts))
	startPosting(app.delegate)
	if opts.NotificationClicked != nil {
		// The system hands over a click that started the app as soon as it has
		// launched. Without a bundle there is nothing to hand over.
		_, _ = notificationCenter()
	}
	class("NSDistributedNotificationCenter").Send(sel("defaultCenter")).Send(sel("addObserver:selector:name:object:suspensionBehavior:"),
		app.delegate, sel("gessoAppearance:"), nsString("AppleInterfaceThemeChangedNotification"), objc.ID(0),
		uint(nsDeliverImmediately)) // also while another app is in front
	pool.Send(sel("drain"))

	app.nsApp.Send(sel("run"))
	app.running = false
	return nil
}

// menuBarBundle reports whether the program's bundle says to keep it out of
// the Dock.
func menuBarBundle() bool {
	v := class("NSBundle").Send(sel("mainBundle")).Send(sel("objectForInfoDictionaryKey:"), nsString("LSUIElement"))
	return v != 0 && v.Bool(sel("boolValue"))
}

// Quit stops the application, making [Run] return.
func Quit() {
	if !app.running {
		return
	}
	app.quitting = true
	app.nsApp.Send(sel("stop:"), objc.ID(0)) // or, if a panel runs on its own, just that

	ev := class("NSEvent").Send(
		sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(nsEventTypeApplicationDefine), objc.Point{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0)
	app.nsApp.Send(sel("postEvent:atStart:"), ev, true)
}

// quitEventPending reports whether the Apple event being handled is a
// request to quit.
func quitEventPending() bool {
	ev := class("NSAppleEventManager").Send(sel("sharedAppleEventManager")).Send(sel("currentAppleEvent"))
	return ev != 0 && uint32(ev.Uint(sel("eventClass"))) == fourCC("aevt") &&
		uint32(ev.Uint(sel("eventID"))) == fourCC("quit")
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
		objc.Rect{W: float64(o.Width), H: float64(o.Height)},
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
		ns.Send(sel("setContentMinSize:"), objc.Size{W: float64(o.MinWidth), H: float64(o.MinHeight)})
	}
	if !o.FixedSize {
		ns.Send(sel("setCollectionBehavior:"), uint(nsBehaviorFullScreenPrimary))
	}
	ns.Send(sel("setBackgroundColor:"), nsColor(o.Background))
	ns.Send(sel("setDelegate:"), app.delegate)

	v := class("GessoView").Send(sel("alloc")).Send(sel("init"))
	v.Send(sel("setWantsLayer:"), true)
	v.Send(sel("setLayerContentsRedrawPolicy:"), nsRedrawDuringViewResize)
	ns.Send(sel("setContentView:"), v)
	v.Send(sel("release"))
	ns.Send(sel("makeFirstResponder:"), v)
	area := class("NSTrackingArea").Send(sel("alloc")).Send(
		sel("initWithRect:options:owner:userInfo:"), objc.Rect{},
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
	w.opening = true
	w.Focus()
	w.opening = false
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
	if w.link == 0 && w.view.Bool(sel("respondsToSelector:"), sel("displayLinkWithTarget:selector:")) {

		w.link = w.view.Send(sel("displayLinkWithTarget:selector:"), w.view, sel("gessoTick:"))
		w.link.Send(sel("retain"))
		w.link.Send(sel("addToRunLoop:forMode:"), class("NSRunLoop").Send(sel("mainRunLoop")), runLoopCommonModes)
	}
	if w.link != 0 {
		w.link.Send(sel("setPaused:"), false)
		return
	}
	w.view.Send(sel("performSelector:withObject:afterDelay:"), sel("gessoTick:"), objc.ID(0), 1.0/60)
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
	if !w.open || w.event == 0 || w.event.Uint(sel("type")) != nsEventTypeLeftMouseDown {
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
	// Programs ask before [Run] has loaded this.
	if _, err := objc.Load("/System/Library/Frameworks/Foundation.framework/Foundation"); err != nil {
		return false
	}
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

// SetFullScreen makes the window fill a screen of its own, or stop doing so.
// The change is animated and takes about a second;
// [WindowOptions.FullScreenChanged] tells when it is done. A window with
// FixedSize stays as it is.
func (w *Window) SetFullScreen(on bool) {
	if !w.open || w.opts.FixedSize || w.wantFull == on {
		return
	}
	// Asked to turn back halfway, macOS does nothing, so that waits for the
	// change under way to finish.
	settled := w.wantFull == w.fullScreen
	w.wantFull = on
	if settled {
		w.ns.Send(sel("toggleFullScreen:"), objc.ID(0))
	}
}

// FullScreen reports whether the window fills a screen of its own.
func (w *Window) FullScreen() bool { return w.open && w.fullScreen }

// fullScreenIs notes that a change to or from full screen is done.
func (w *Window) fullScreenIs(on bool) {
	turnBack := w.wantFull != on && w.wantFull == w.fullScreen
	w.fullScreen = on
	if turnBack {
		w.ns.Send(sel("toggleFullScreen:"), objc.ID(0))
	} else {
		w.wantFull = on // the user may have done it, with the green button
	}
	if w.opts.FullScreenChanged != nil {
		w.opts.FullScreenChanged(on)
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
	w.endSheets()
	w.axClose()
	w.surfaces.release()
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
	bounds := w.view.Rect(sel("bounds"))
	scale := w.ns.Float(sel("backingScaleFactor"))
	pw := int(math.Round(bounds.W * scale))
	ph := int(math.Round(bounds.H * scale))
	if pw <= 0 || ph <= 0 || w.opts.Draw == nil {
		return
	}
	c := w.canvas
	c.Resize(pw, ph, float32(scale))
	c.Damage = geom.Rect{W: float32(bounds.W), H: float32(bounds.H)}
	w.opts.Draw(c)
	if w.open {
		w.axChanged()
	}
	if !w.open || c.Damage.Empty() && w.firstDone {
		return
	}

	layer := w.view.Send(sel("layer"))
	layer.Send(sel("setContentsScale:"), scale)
	if s := w.surfaces.next(c, damaged(c)); s != 0 {
		layer.Send(sel("setContents:"), s)
	} else {
		img := cgImage(c.Pix, c.Width, c.Height, c.Stride)
		layer.Send(sel("setContents:"), objc.ID(img))
		cgImageRelease.Call(img)
	}

	if !w.firstDone {
		w.firstDone = true

		w.view.Send(sel("performSelector:withObject:afterDelay:"), sel("gessoFirstFrame"), objc.ID(0), 0.0)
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

// onView returns a method of the view, taking an object, that runs fn with
// the view's window.
func onView(name string, fn func(w *Window, ev objc.ID)) objc.Method {
	return objc.Method{Name: name, Sig: objc.VoidID, Fn: func(self objc.ID, m *objc.Msg) {
		if w := app.byView[self]; w != nil {
			fn(w, m.ID())
		}
	}}
}

// onMouse returns a mouse event method of the view.
func onMouse(name string, kind input.Kind, b input.Button) objc.Method {
	return onView(name, func(w *Window, ev objc.ID) {
		b := b
		if kind == input.MouseDown {
			w.commitMarked()
			if b == input.ButtonLeft {
				w.controlClick = modifiers(ev)&input.Control != 0
			}
		}
		if b == input.ButtonMiddle && ev.Int(sel("buttonNumber")) != 2 {
			return
		}
		if b == input.ButtonLeft && w.controlClick && kind != input.MouseMove {
			b = input.ButtonRight
		}
		w.dispatch(ev, mouseEvent(w.view, ev, kind, b))
	})
}

// onGesture returns a trackpad gesture method of the view.
func onGesture(name string, kind input.Kind) objc.Method {
	return onView(name, func(w *Window, ev objc.ID) {
		w.dispatch(ev, gestureEvent(w.view, ev, kind))
	})
}

// onDrag returns a method of the view that answers a drag over it with the
// operation a drop would do.
func onDrag(name string, kind input.Kind) objc.Method {
	return objc.Method{Name: name, Sig: objc.UintID, Fn: func(self objc.ID, m *objc.Msg) {
		m.ReturnUint(dragOp(self, m.ID(), kind))
	}}
}

// onWindow returns a method of the delegate, taking a notification about a
// window, that runs fn with it.
func onWindow(name string, fn func(w *Window)) objc.Method {
	return objc.Method{Name: name, Sig: objc.VoidID, Fn: func(_ objc.ID, m *objc.Msg) {
		if w := app.byWindow[m.ID().Send(sel("object"))]; w != nil {
			fn(w)
		}
	}}
}

// yes is a method that returns true.
func yes(_ objc.ID, m *objc.Msg) { m.ReturnBool(true) }

func registerClasses() error {
	_, err := objc.NewClass("GessoAppDelegate", class("NSObject"), nil, []objc.Method{
		{Name: "applicationDidFinishLaunching:", Sig: objc.VoidID, Fn: func(objc.ID, *objc.Msg) {
			perf.Record("platform:launched")
			if app.opts.Ready != nil {
				app.opts.Ready()
			}
		}},
		{Name: "applicationShouldTerminate:", Sig: objc.UintID, Fn: func(_ objc.ID, m *objc.Msg) {
			Quit()
			// A quit Apple event, which the Dock, scripts and logging out
			// or restarting send, waits for an answer, and cancelling would
			// cancel the logout. Agreeing is safe: AppKit finishes quitting
			// only on a later turn of the run loop, which Quit has stopped,
			// so Run still returns. Quitting from the menu has nobody
			// waiting, and agreeing there would exit at once.
			answer := uint(nsTerminateCancel)
			if quitEventPending() {
				answer = nsTerminateNow
			}
			m.ReturnUint(answer)
		}},
		onWindow("windowWillClose:", (*Window).closed),
		onWindow("windowDidBecomeKey:", func(w *Window) {
			activate := func() { w.dispatch(0, input.Event{Kind: input.Activate}) }
			if w.opening {
				// The program does not have the window yet.
				Post(activate)
				return
			}
			activate()
		}),
		onWindow("windowDidResignKey:", func(w *Window) { w.dispatch(0, input.Event{Kind: input.Deactivate}) }),
		onWindow("windowDidEnterFullScreen:", func(w *Window) { w.fullScreenIs(true) }),
		onWindow("windowDidExitFullScreen:", func(w *Window) { w.fullScreenIs(false) }),
		onWindow("windowDidFailToEnterFullScreen:", func(w *Window) { w.wantFull = false }),
		onWindow("windowDidFailToExitFullScreen:", func(w *Window) { w.wantFull = true }),
		{Name: "gessoPanel", Sig: objc.Void, Fn: func(objc.ID, *objc.Msg) { runPanels() }},
		{Name: "gessoDrain", Sig: objc.Void, Fn: func(objc.ID, *objc.Msg) { drainPosted() }},
		{Name: "gessoColor:", Sig: objc.VoidID, Fn: func(_ objc.ID, m *objc.Msg) { colorFromPanel(m.ID()) }},
		{Name: "gessoAppearance:", Sig: objc.VoidID, Fn: func(objc.ID, *objc.Msg) {
			if app.opts.AppearanceChanged != nil {
				app.opts.AppearanceChanged()
			}
		}},
		{Name: "gessoCommand:", Sig: objc.VoidID, Fn: func(_ objc.ID, m *objc.Msg) {
			i := m.ID().Int(sel("tag"))
			if i >= 0 && i < len(app.opts.Commands) && !app.opts.Commands[i].Disabled && app.opts.Commands[i].Run != nil {
				app.opts.Commands[i].Run()
			}
		}},
		{Name: "validateMenuItem:", Sig: objc.BoolID, Fn: func(_ objc.ID, m *objc.Msg) {
			it := m.ID()
			i := it.Int(sel("tag"))
			command := objc.SEL(it.Uint(sel("action"))) == sel("gessoCommand:")
			m.ReturnBool(!command || i >= 0 && i < len(app.opts.Commands) && !app.opts.Commands[i].Disabled)
		}},
		{Name: "userNotificationCenter:willPresentNotification:withCompletionHandler:", Sig: objc.VoidIDIDBlock, Fn: showNotification},
		{Name: "userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:", Sig: objc.VoidIDIDBlock, Fn: notificationClicked},
	})
	if err != nil {
		return fmt.Errorf("platform: register app delegate: %w", err)
	}
	if _, err := objc.NewClass("GessoApplication", class("NSApplication"), nil, applicationMethods()); err != nil {
		return fmt.Errorf("platform: register application: %w", err)
	}
	methods := []objc.Method{
		{Name: "wantsUpdateLayer", Sig: objc.Bool, Fn: yes},
		{Name: "isOpaque", Sig: objc.Bool, Fn: yes},
		{Name: "acceptsFirstResponder", Sig: objc.Bool, Fn: yes},
		{Name: "updateLayer", Sig: objc.Void, Fn: func(self objc.ID, _ *objc.Msg) {
			if w := app.byView[self]; w != nil {
				w.present()
			}
		}},
		{Name: "viewDidChangeBackingProperties", Sig: objc.Void, Fn: func(self objc.ID, _ *objc.Msg) {
			self.Send(sel("setNeedsDisplay:"), true)
		}},
		onView("gessoTick:", func(w *Window, _ objc.ID) { w.tick() }),
		{Name: "gessoFirstFrame", Sig: objc.Void, Fn: func(self objc.ID, _ *objc.Msg) {
			if w := app.byView[self]; w != nil && w.opts.FirstFrame != nil {
				w.opts.FirstFrame()
			}
		}},
		onMouse("mouseDown:", input.MouseDown, input.ButtonLeft),
		onMouse("mouseUp:", input.MouseUp, input.ButtonLeft),
		onMouse("rightMouseDown:", input.MouseDown, input.ButtonRight),
		onMouse("rightMouseUp:", input.MouseUp, input.ButtonRight),
		onMouse("otherMouseDown:", input.MouseDown, input.ButtonMiddle),
		onMouse("otherMouseUp:", input.MouseUp, input.ButtonMiddle),
		onMouse("otherMouseDragged:", input.MouseMove, input.ButtonMiddle),
		onMouse("rightMouseDragged:", input.MouseMove, input.ButtonRight),
		onMouse("mouseMoved:", input.MouseMove, input.ButtonLeft),
		onMouse("mouseDragged:", input.MouseMove, input.ButtonLeft),
		onView("keyUp:", func(w *Window, ev objc.ID) { w.dispatch(ev, keyUpEvent(ev)) }),
		onView("flagsChanged:", func(w *Window, ev objc.ID) { w.dispatch(ev, modifierEvent(ev)) }),
		onView("mouseExited:", func(w *Window, ev objc.ID) {
			w.dispatch(ev, input.Event{Kind: input.MouseLeave})
		}),
		onView("scrollWheel:", func(w *Window, ev objc.ID) {
			w.dispatch(ev, scrollEvent(w.view, ev))
		}),
		onGesture("magnifyWithEvent:", input.Magnify),
		onGesture("rotateWithEvent:", input.Rotate),
		onGesture("swipeWithEvent:", input.Swipe),
		onGesture("smartMagnifyWithEvent:", input.SmartMagnify),
		onDrag("draggingEntered:", input.DragEnter),
		onDrag("draggingUpdated:", input.DragMove),
		{Name: "draggingExited:", Sig: objc.VoidID, Fn: func(self objc.ID, m *objc.Msg) {
			dragOp(self, m.ID(), input.DragLeave)
		}},
		{Name: "prepareForDragOperation:", Sig: objc.BoolID, Fn: yes},
		{Name: "performDragOperation:", Sig: objc.BoolID, Fn: func(self objc.ID, m *objc.Msg) {
			m.ReturnBool(dragOp(self, m.ID(), input.DragDrop) != 0)
		}},
		onView("cursorUpdate:", func(w *Window, _ objc.ID) {
			nsCursor(w.cursor).Send(sel("set"))
		}),
	}
	methods = append(methods, imeMethods()...)
	methods = append(methods, dragSourceMethods()...)
	methods = append(methods, axViewMethods()...)
	_, err = objc.NewClass("GessoView", class("NSView"), []string{"NSTextInputClient", "NSDraggingSource"}, methods)
	if err != nil {
		return fmt.Errorf("platform: register view: %w", err)
	}
	return nil
}

func newMenu(title string) objc.ID {
	m := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title))
	return m.Send(sel("autorelease"))
}

// newMenuItem returns an item that sends action, if it names one, and has the
// shortcut key with the Command key, if it is not empty.
func newMenuItem(label, action, key string) objc.ID {
	var act objc.SEL
	if action != "" {
		act = sel(action)
	}
	it := class("NSMenuItem").Send(sel("alloc")).Send(
		sel("initWithTitle:action:keyEquivalent:"), nsString(label), act, nsString(key))
	return it.Send(sel("autorelease"))
}

// newCommandItem returns an item with any shortcut, whose target and tag say
// what to run.
func newCommandItem(label, action string, key input.Key, mods input.Modifiers, target objc.ID, tag int) objc.ID {
	k := ""
	if key != 0 && key < 0x110000 {
		k = string(rune(key))
	}
	it := newMenuItem(label, action, k)
	it.Send(sel("setTarget:"), target)
	it.Send(sel("setTag:"), tag)
	if k != "" {
		it.Send(sel("setKeyEquivalentModifierMask:"), nsModifierMask(mods))
	}
	return it
}

func menuSeparator() objc.ID { return class("NSMenuItem").Send(sel("separatorItem")) }

// SetCommands replaces the commands given in [Options], as when the user
// changes a shortcut. Call it on the main goroutine, from Options.Ready or
// later; a command may call it.
func SetCommands(commands []Command) {
	if !app.running || app.appMenu == 0 {
		return
	}
	for _, it := range app.commandItems {
		it.Send(sel("menu")).Send(sel("removeItem:"), it)
		it.Send(sel("autorelease")) // it may be the one being chosen
	}
	app.commandItems = app.commandItems[:0]
	app.opts.Commands = slices.Clone(commands)
	fillCommands()
}

// fillCommands puts the commands in their menus. The View menu is only in the
// menu bar while it has any.
func fillCommands() {
	add := func(m, it objc.ID, at int) {
		m.Send(sel("insertItem:atIndex:"), it, at)
		app.commandItems = append(app.commandItems, it.Send(sel("retain")))
	}
	inApp, inView := 0, 0
	for i, c := range app.opts.Commands {
		it := newCommandItem(c.Title, "gessoCommand:", c.Key, c.Mods, app.delegate, i)
		switch c.Menu {
		case MenuApp:
			add(app.appMenu, it, inApp)
			inApp++
		case MenuView:
			add(app.viewMenu, it, inView)
			inView++
		}
	}
	if inApp > 0 {
		add(app.appMenu, menuSeparator(), inApp)
	}
	view := app.viewMenu.Send(sel("supermenu")) != 0
	if bar := app.menuBar; inView > 0 && !view {
		holder := newMenuItem("", "", "")
		holder.Send(sel("setSubmenu:"), app.viewMenu)
		bar.Send(sel("insertItem:atIndex:"), holder, 1)
	} else if inView == 0 && view {
		holder := bar.Send(sel("itemAtIndex:"), 1)
		holder.Send(sel("setSubmenu:"), objc.ID(0))
		bar.Send(sel("removeItem:"), holder)
	}
}

func buildMenu(opts Options) objc.ID {
	submenu := func(bar objc.ID, m objc.ID) {
		holder := newMenuItem("", "", "")
		holder.Send(sel("setSubmenu:"), m)
		bar.Send(sel("addItem:"), holder)
	}

	bar := newMenu("")
	appMenu := newMenu(opts.Name)
	appMenu.Send(sel("addItem:"), newMenuItem("Hide "+opts.Name, "hide:", "h"))
	appMenu.Send(sel("addItem:"), menuSeparator())
	appMenu.Send(sel("addItem:"), newMenuItem("Quit "+opts.Name, "terminate:", "q"))
	submenu(bar, appMenu)

	winMenu := newMenu("Window")
	winMenu.Send(sel("addItem:"), newMenuItem("Minimize", "performMiniaturize:", "m"))
	winMenu.Send(sel("addItem:"), newMenuItem("Close", "performClose:", "w"))
	submenu(bar, winMenu)
	app.nsApp.Send(sel("setWindowsMenu:"), winMenu)

	app.menuBar, app.appMenu = bar.Send(sel("retain")), appMenu.Send(sel("retain"))
	app.viewMenu = newMenu("View").Send(sel("retain"))
	app.commandItems = nil
	fillCommands()
	return bar
}
