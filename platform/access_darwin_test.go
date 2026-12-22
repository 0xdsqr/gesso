package platform

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/objc"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

func TestTextUnits(t *testing.T) {
	const s = "a👋é"
	for i, u := range []uint{0, 1, 3, 4} {
		if got := unitAt(s, i); got != u {
			t.Errorf("rune %d starts at unit %d, want %d", i, got, u)
		}
		if got := runeAt(s, u); got != i {
			t.Errorf("unit %d is in rune %d, want %d", u, got, i)
		}
	}
	if got := runeAt(s, 2); got != 1 {
		t.Errorf("the middle of an emoji is in rune %d", got)
	}
	if from, to := goRange(s, objc.Range{Location: 1, Length: math.MaxUint64}); from != 1 || to != 3 {
		t.Errorf("a range past the end is %d to %d", from, to)
	}
	if from, to := goRange(s, objc.Range{Location: nsNotFound}); from != 0 || to != 0 {
		t.Errorf("no range is %d to %d", from, to)
	}
}

// axClient asks about an element the way VoiceOver does, through the system.
type axClient struct {
	createApp, actions, perform, get, set, at objc.Func
}

func newAXClient() (*axClient, error) {
	lib, err := objc.Load("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices")
	if err != nil {
		return nil, err
	}
	c := &axClient{}
	for name, f := range map[string]*objc.Func{
		"AXUIElementCreateApplication": &c.createApp,
		"AXUIElementCopyActionNames":   &c.actions, "AXUIElementPerformAction": &c.perform,
		"AXUIElementCopyAttributeValue": &c.get, "AXUIElementSetAttributeValue": &c.set,
		"AXUIElementCopyElementAtPosition": &c.at,
	} {
		if *f, err = lib.Symbol(name); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// out calls f with args and somewhere to put an object, and returns it.
func (c *axClient) out(f objc.Func, args ...any) (objc.ID, error) {
	v := new(objc.ID)
	e := int32(f.Call(append(args, objc.ToC(unsafe.Pointer(v)))...))
	runtime.KeepAlive(v)
	if e != 0 {
		return 0, fmt.Errorf("error %d", e)
	}
	return *v, nil
}

func (c *axClient) attr(e objc.ID, name string) (objc.ID, error) {
	return c.out(c.get, e, nsString(name))
}

func (c *axClient) str(e objc.ID, name string) string {
	v, _ := c.attr(e, name)
	if v == 0 {
		return ""
	}
	return goString(v.Send(sel("description")))
}

func (c *axClient) each(array objc.ID) []objc.ID {
	var out []objc.ID
	if array != 0 {
		for i := range array.Int(sel("count")) {
			out = append(out, array.Send(sel("objectAtIndex:"), i))
		}
	}
	return out
}

func (c *axClient) kids(e objc.ID) []objc.ID {
	v, _ := c.attr(e, "AXChildren")
	return c.each(v)
}

// liveAccess opens a window of widgets, asks about them and uses them as
// VoiceOver would, and calls done.
func liveAccess(check func(what string, ok bool), done func()) {
	c, err := newAXClient()
	if err != nil {
		check(err.Error(), false)
		done()
		return
	}
	var (
		name, notes ui.TextField
		pressed     int
		ticked      bool
		volume      = float32(40)
		w           *Window
	)
	name.SetText("Ada 👋 L")
	notes.SetText("one\ntwo\nthree")
	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		t := cx.Theme()
		return ui.Col(
			ui.Label("Settings", t.Type.Title, t.Color.Text).Access(access.Info{Role: access.Heading}),
			ui.Label("Some text", t.Type.Body, t.Color.Text),
			widget.Button{Label: "Save"}.Node(cx, "save", func() { pressed++ }),
			widget.Button{Label: "Gone", Disabled: true}.Node(cx, "gone", nil),
			widget.Checkbox{Label: "Wifi", Checked: ticked}.Node(cx, "wifi", func(v bool) { ticked = v }),
			widget.Slider{Value: volume, Max: 100, Step: 10}.Node(cx, "volume", func(v float32) { volume = v }).AccessLabel("Volume"),
			widget.TextInput{Field: &name, Placeholder: "Name"}.Node(cx, "name").AccessLabel("Name"),
			widget.TextArea{Field: &notes}.Node(cx, "notes").AccessLabel("Notes"),
			ui.List(100, 20, func(i int) *ui.Node {
				return ui.Label(fmt.Sprint("Row ", i), t.Type.Body, t.Color.Text)
			}).Key("list").H(100),
		).Pad(geom.All(40)).Gap(8)
	})
	w = OpenWindow(WindowOptions{
		Title: "Gesso access test", Width: 500, Height: 500, Background: root.Theme().Color.Window,
		Draw: root.Draw, Event: func(ev input.Event) bool { return root.Dispatch(ev, w) }, TextInput: root.TextInput, Access: root,
		FirstFrame: func() {
			// The first question brings in the rows out of view, with the next
			// frame.
			w.view.Send(sel("accessibilityChildren"))
			time.AfterFunc(150*time.Millisecond, func() {
				Post(func() {
					c.use(func(what string, ok bool) { check("access: "+what, ok) }, func() {
						check(fmt.Sprintf("access: pressed %d times, ticked %v, volume %v, name %q", pressed, ticked, volume, name.Text()),
							pressed == 1 && ticked && volume == 50 && name.Text() == "Grace 👋 L")
						liveText(check, w)
						w.Announce("Done")
						w.Close()
						check(fmt.Sprintf("access: %d objects left", len(axRefs)), len(axRefs) == 0)
						done()
					})
				})
			})
		},
	})
}

// use looks around the window and tries things, and calls done. In its own
// process the system answers on the thread that asks, which must be the main one,
// and needs no permission.
func (c *axClient) use(check func(what string, ok bool), done func()) {
	appElement := objc.ID(c.createApp.Call(int32(os.Getpid())))
	windows, err := c.attr(appElement, "AXWindows")
	if err != nil {
		check("asking for windows: "+err.Error(), false)
		done()
		return
	}
	var win objc.ID
	for _, e := range c.each(windows) {
		if c.str(e, "AXTitle") == "Gesso access test" {
			win = e
		}
	}
	check("window", win != 0)
	find := map[string]objc.ID{}
	var show func(e objc.ID, depth int)
	verbose := os.Getenv("GESSO_LIVE") == "access"
	show = func(e objc.ID, depth int) {
		for _, k := range c.kids(e) {
			role, title, desc, value := c.str(k, "AXRole"), c.str(k, "AXTitle"), c.str(k, "AXDescription"), c.str(k, "AXValue")
			for _, n := range []string{title, desc} {
				if n != "" {
					find[n] = k
				}
			}
			if role == "AXStaticText" || role == "AXList" {
				find[role+value] = k
			}
			if verbose {
				a, _ := c.out(c.actions, k)
				var acts []string
				for _, x := range c.each(a) {
					acts = append(acts, goString(x))
				}
				fmt.Printf("%*s%s/%s (%s) title=%q desc=%q value=%q enabled=%s %v\n", depth*2, "", role, c.str(k, "AXSubrole"), c.str(k, "AXRoleDescription"), title, desc, value, c.str(k, "AXEnabled"), acts)
			}
			show(k, depth+1)
		}
	}
	show(win, 0)
	expect := func(name, attr, want string) {
		if got := c.str(find[name], attr); got != want {
			check(fmt.Sprintf("%s of %s is %q, want %q", attr, name, got, want), false)
		}
	}
	act := func(name, action string) {
		e := int32(c.perform.Call(find[name], nsString(action)))
		check(fmt.Sprintf("%s on %s: %d", action, name, e), e == 0)
	}
	steps := []func(){
		func() {
			expect("Save", "AXRole", "AXButton")
			expect("Save", "AXRoleDescription", "button")
			expect("Save", "AXEnabled", "1")
			expect("Gone", "AXEnabled", "0")
			expect("Settings", "AXRole", "AXHeading")
			expect("AXStaticTextSome text", "AXValue", "Some text")
			expect("Wifi", "AXValue", "0")
			expect("Volume", "AXValue", "40")
			expect("Volume", "AXMaxValue", "100")
			expect("Name", "AXRole", "AXTextField")
			expect("Name", "AXValue", "Ada 👋 L")
			expect("Name", "AXNumberOfCharacters", "8")
			expect("Notes", "AXRole", "AXTextArea")
			act("Save", "AXPress")
			act("Wifi", "AXPress")
			act("Volume", "AXIncrement")
		},
		func() {
			expect("Wifi", "AXValue", "1")
			expect("Volume", "AXValue", "50")
			if e := c.set.Call(find["Name"], nsString("AXFocused"), class("NSNumber").Send(sel("numberWithBool:"), true)); int32(e) != 0 {
				check(fmt.Sprintf("focusing: %d", int32(e)), false)
			}
		},
		func() {
			expect("Name", "AXFocused", "1")
			if f, err := c.attr(appElement, "AXFocusedUIElement"); err != nil || !f.Bool(sel("isEqual:"), find["Name"]) {
				check(fmt.Sprintf("focused element: %v, %s", err, c.str(f, "AXRole")), false)
			}
			e := int32(c.set.Call(find["Name"], nsString("AXValue"), nsString("Grace 👋 L")))
			check(fmt.Sprintf("setting text: %d", e), e == 0)
		},
		func() {
			expect("Name", "AXValue", "Grace 👋 L")
			act("AXStaticTextRow 7", "AXScrollToVisible")
		},
		func() {
			frame := func(name string) (pos, size string) {
				return c.str(find[name], "AXPosition"), c.str(find[name], "AXSize")
			}
			p, z := frame("AXStaticTextRow 7")
			check("frame of the row", p != "" && z != "")
			var at [2]float64
			if _, err := fmt.Sscanf(p[strings.Index(p, "x:"):], "x:%f y:%f", &at[0], &at[1]); err != nil {
				check("position "+p+": "+err.Error(), false)
			} else {
				hit, err := c.out(c.at, appElement, float32(at[0]+5), float32(at[1]+5))
				check(fmt.Sprintf("element at %v: %v, %q", at, err, c.str(hit, "AXValue")), err == nil && c.str(hit, "AXValue") == "Row 7")
			}
		},
	}
	// Each waits for what the one before changed to be drawn.
	var next func()
	next = func() {
		if len(steps) == 0 {
			done()
			return
		}
		steps[0]()
		steps = steps[1:]
		time.AfterFunc(150*time.Millisecond, func() { Post(next) })
	}
	next()
}

// liveText asks what VoiceOver does to read through a text field.
func liveText(check func(what string, ok bool), w *Window) {
	t := w.opts.Access.AccessTree()
	field := func(label string) objc.ID {
		for i, e := range t.Elements {
			if e.Label == label {
				return w.axObject(t, i)
			}
		}
		return 0
	}
	name, notes := field("Name"), field("Notes")
	is := func(what string, got, want any) {
		check(fmt.Sprintf("access: %s is %v, want %v", what, got, want), got == want)
	}
	rng := func(o objc.ID, method string, args ...any) objc.Range {
		return objc.Send[objc.Range](o, sel(method), args...)
	}
	str := func(o objc.ID, r objc.Range) string { return goString(o.Send(sel("accessibilityStringForRange:"), r)) }
	is("name", str(name, objc.Range{Location: 6, Length: 2}), "👋")
	is("line 1", str(notes, rng(notes, "accessibilityRangeForLine:", 1)), "two\n")
	is("line 2", str(notes, rng(notes, "accessibilityRangeForLine:", 2)), "three")
	is("line 3", rng(notes, "accessibilityRangeForLine:", 3).Location, nsNotFound)
	is("line of place 5", notes.Int(sel("accessibilityLineForIndex:"), 5), 1)
	name.Send(sel("setAccessibilitySelectedTextRange:"), objc.Range{Location: 6, Length: 2})
	is("selection", rng(name, "accessibilitySelectedTextRange"), objc.Range{Location: 6, Length: 2})
	is("selected text", goString(name.Send(sel("accessibilitySelectedText"))), "👋")
	is("caret line", notes.Int(sel("accessibilityInsertionPointLineNumber")), 2)
	whole := notes.Rect(sel("accessibilityFrame"))
	a := notes.Rect(sel("accessibilityFrameForRange:"), objc.Range{Location: 0, Length: 1})
	b := notes.Rect(sel("accessibilityFrameForRange:"), objc.Range{Location: 4, Length: 1})
	check(fmt.Sprintf("access: letters at %v and %v in %v", a, b, whole),
		a.W > 2 && a.X == b.X && a.Y > b.Y && a.X > whole.X && b.Y > whole.Y && a.Y+a.H < whole.Y+whole.H)
	is("place of a letter", rng(notes, "accessibilityRangeForPosition:", objc.Point{X: b.X + 1, Y: b.Y + b.H/2}), objc.Range{Location: 4, Length: 1})
	gone := w.axObject(t, 0)
	delete(axRefs, gone)
	is("role of something gone", gone.Send(sel("accessibilityRole")), objc.ID(0))
	is("frame of something gone", gone.Rect(sel("accessibilityFrame")), objc.Rect{})
}
