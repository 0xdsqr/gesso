package widget

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
	"github.com/0xdsqr/gesso/ui"
)

func want(t *testing.T, r *ui.Root, s string) {
	t.Helper()
	s = strings.ReplaceAll(strings.TrimLeft(s, "\n"), "\t", "  ")
	if got := r.AccessTree().String(); got != s {
		t.Errorf("got\n%s\nwant\n%s", got, s)
	}
}

func named(t *testing.T, r *ui.Root, label string) access.Element {
	t.Helper()
	for _, e := range r.AccessTree().Elements {
		if e.Label == label || e.Label == "" && e.Value == label {
			return e
		}
	}
	t.Fatalf("no element %q in\n%s", label, r.AccessTree().String())
	return access.Element{}
}

func TestAccessWidgets(t *testing.T) {
	var name, secret, off, area ui.TextField
	name.SetText("Ada 👋")
	secret.SetText("hunter2")
	area.SetText("one two three four five six seven eight\nnine")
	var changed []string
	did := func(s string) { changed = append(changed, s) }
	vol, seg := float32(40), 1
	face := text.Fallback().Face(13)
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			ui.Label("Settings", face, gfx.Color{}).Access(access.Info{Role: access.Heading}),
			ui.Label("", face, gfx.Color{}),
			Button{Label: "Save"}.Node(cx, "save", func() { did("save") }),
			Button{Label: "Delete", Disabled: true}.Node(cx, "delete", func() { did("delete") }),
			Button{Icon: CheckIcon}.Node(cx, "icon", func() {}).Tooltip("Tick"),
			Button{Icon: CheckIcon}.Node(cx, "icon2", func() {}).Tooltip("More").AccessLabel("Done"),
			Checkbox{Label: "Wifi", Checked: true}.Node(cx, "wifi", func(bool) { did("wifi") }),
			Switch{Label: "Bluetooth"}.Node(cx, "bt", nil),
			Slider{Value: vol, Max: 100, Step: 10}.Node(cx, "vol", func(v float32) { vol = v }).AccessLabel("Volume"),
			Segmented{Options: []string{"Day", "Week"}, Selected: seg}.Node(cx, "seg", func(i int) { seg = i }),
			Tabs{Options: []string{"A", "B"}}.Node(cx, "tabs", nil),
			Progress{Value: 0.5}.Node(cx).AccessLabel("Copying"),
			TextInput{Field: &name, Placeholder: "Name", OnChange: func(s string) { did("name " + s) }}.Node(cx, "name"),
			TextInput{Field: &secret, Secret: true}.Node(cx, "secret").AccessLabel("Password"),
			TextInput{Field: &off, Disabled: true}.Node(cx, "off"),
			TextArea{Field: &area}.Node(cx, "area").W(120),
			Select{Options: []string{"Red", "Blue"}, Selected: 1}.Node(cx, "colour", nil).AccessLabel("Colour"),
			ui.Draw(func(*gfx.Canvas, geom.Rect) {}).H(10).Access(access.Info{Role: access.Hidden}),
			ui.Draw(func(*gfx.Canvas, geom.Rect) {}).H(10).AccessLabel("A chart"),
			ui.Row(ui.Label("Card", face, gfx.Color{}), Button{Label: "Pin"}.Node(cx, "pin", func() { did("pin") })).
				Key("card").OnClick(func() { did("card") }),
		)
	})
	c := gfx.NewCanvas(600, 900, 1)
	r.Draw(c)
	r.Focus("seg")
	r.Draw(c)
	want(t, r, `
heading value="Settings"
button "Save"
button "Delete" disabled
button "Tick"
button "Done" help="More"
checkbox "Wifi" checked
switch "Bluetooth"
slider "Volume" now=40 of 0 to 100
radio group
	radio "Day"
	radio "Week" checked active focused
tab list
	tab "A" checked active
	tab "B"
progress "Copying" now=0.5 of 0 to 1
text field text="Ada 👋" placeholder="Name"
text field "Password" text="•••••••"
text field text="" disabled unnamed
text field text="one two three four five six seven eight\nnine" unnamed
pop-up "Colour" value="Blue"
image "A chart"
button "Card"
button "Pin"
`)

	do := func(label string, q access.Request) bool {
		t.Helper()
		ok := r.AccessDo(named(t, r, label).ID, q)
		r.Draw(c)
		return ok
	}
	for _, l := range []string{"Save", "Wifi", "Card", "Pin"} {
		if !do(l, access.Request{Action: access.Press}) {
			t.Errorf("could not press %s", l)
		}
	}
	if do("Delete", access.Request{Action: access.Press}) {
		t.Error("pressed a disabled button")
	}
	do("Volume", access.Request{Action: access.Increment})
	if e := named(t, r, "Volume"); vol != 50 || e.Now != 50 || e.Max != 100 {
		t.Errorf("volume is %v, shown as %v of %v", vol, e.Now, e.Max)
	}
	do("Volume", access.Request{Action: access.Decrement})
	do("Volume", access.Request{Action: access.Decrement})
	if vol != 30 {
		t.Errorf("volume is %v", vol)
	}
	do("Save", access.Request{Action: access.Focus})
	if r.FocusedKey() != "save" {
		t.Errorf("focus is on %q", r.FocusedKey())
	}

	var field, multi access.Element
	for _, e := range r.AccessTree().Elements {
		switch {
		case e.Edit != nil && e.Edit.Placeholder() == "Name":
			field = e
		case e.Edit != nil && e.Edit.Multiline():
			multi = e
		}
	}
	r.AccessDo(field.ID, access.Request{Action: access.Select, From: 4, To: 5})
	r.AccessDo(field.ID, access.Request{Action: access.Insert, Text: "Lovelace"})
	r.AccessDo(field.ID, access.Request{Action: access.Select, From: 0, To: 4})
	r.AccessDo(field.ID, access.Request{Action: access.Insert})
	if exp := []string{"save", "wifi", "card", "pin", "name Ada Lovelace", "name Lovelace"}; !slices.Equal(changed, exp) {
		t.Errorf("did %q, want %q", changed, exp)
	}

	// The lines cover the text, and what is shown for a place is found there.
	ed := multi.Edit
	if ed.Lines() < 3 {
		t.Fatalf("%d lines", ed.Lines())
	}
	at := 0
	for l := range ed.Lines() {
		from, to := ed.Line(l)
		if from != at || to <= from || ed.LineOf(from) != l {
			t.Errorf("line %d is %d to %d, want it to start at %d; its start is on line %d", l, from, to, at, ed.LineOf(from))
		}
		at = to
		b := ed.Bounds(from, from+1)
		if !multi.Frame.Contains(geom.Point{X: b.X, Y: b.Y}) || ed.Index(geom.Point{X: b.X, Y: b.Y + b.H/2}) != from {
			t.Errorf("character %d is at %v, where %d is", from, b, ed.Index(geom.Point{X: b.X, Y: b.Y + b.H/2}))
		}
	}
	if at != len([]rune(ed.String())) {
		t.Errorf("the lines end at %d", at)
	}
}

func TestAccessOverlays(t *testing.T) {
	closed := false
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		if !closed {
			Dialog{Title: "Sure?", Message: "It is final.", Actions: []*ui.Node{
				Button{Label: "OK"}.Node(cx, "ok", func() { closed = true }),
			}}.Show(cx, "dialog", func() { closed = true })
		}
		return ui.Col(Select{Options: []string{"Red", "Blue"}, Selected: 1}.Node(cx, "colour", nil))
	})
	c := gfx.NewCanvas(600, 400, 1)
	r.Draw(c)
	want(t, r, `
dialog "Sure?"
	heading value="Sure?"
	text value="It is final."
	button "OK"
`)
	r.AccessDo(named(t, r, "OK").ID, access.Request{Action: access.Press})
	r.Draw(c)
	want(t, r, "pop-up value=\"Blue\" unnamed\n")
	r.AccessDo(named(t, r, "Blue").ID, access.Request{Action: access.Press})
	r.Draw(c)
	r.Handle(input.Event{Kind: input.KeyDown, Key: input.KeyArrowDown})
	r.Draw(c)
	want(t, r, `
menu
	menu item "Red" active focused
	menu item "Blue" checked
`)
}

// Rows out of view can be moved to, which scrolls them in, and an element
// keeps its identity as it scrolls.
func TestAccessList(t *testing.T) {
	face := text.Fallback().Face(13)
	built := 0
	r := ui.NewRoot(func(*ui.Ctx) *ui.Node {
		return ui.Col(ui.List(1_000_000, 20, func(i int) *ui.Node {
			built++
			return ui.Label(fmt.Sprint("Row ", i), face, gfx.Color{})
		}).Key("list").H(100))
	})
	c := gfx.NewCanvas(200, 200, 1)
	r.Draw(c)
	r.SetScrollOffset("list", 400_000)
	r.Draw(c)
	if n := len(r.AccessTree().Elements); n != 6 {
		t.Errorf("%d elements before anything was listening", n)
	}
	r.RepaintAll()
	built = 0
	r.Draw(c)
	if built != 15 {
		t.Errorf("built %d rows", built)
	}
	built = 0
	var rows []string
	ids := map[string]uint64{}
	for _, e := range r.AccessTree().Elements[1:] {
		rows = append(rows, e.Value)
		ids[e.Value] = e.ID
	}
	if len(rows) != 15 || rows[0] != "Row 19995" || rows[14] != "Row 20009" || built != 0 {
		t.Fatalf("rows %q, having built %d", rows, built)
	}
	far := named(t, r, "Row 20007")
	if !far.Visible.Empty() || far.Frame.Y != 140 {
		t.Errorf("a row out of view is at %v, seen at %v", far.Frame, far.Visible)
	}
	if !r.AccessDo(far.ID, access.Request{Action: access.Reveal}) {
		t.Fatal("cannot be revealed")
	}
	r.AccessDo(far.ID, access.Request{Action: access.Reveal}) // again, before it is drawn
	r.Draw(c)
	if e := named(t, r, "Row 20007"); e.Visible != (geom.Rect{Y: 80, W: 200, H: 20}) || e.ID != far.ID {
		t.Errorf("after scrolling the row is at %v", e.Visible)
	}
	tree := r.AccessTree()
	if i := tree.At(geom.Point{X: 5, Y: 85}); i < 0 || tree.Elements[i].Value != "Row 20007" {
		t.Errorf("found element %d there", i)
	}
	if i := tree.At(geom.Point{X: 5, Y: 185}); i >= 0 {
		t.Errorf("found element %d under the list", i)
	}
}

// The rows of a list are not built again to answer a question, since what they
// show may have changed.
func TestAccessStale(t *testing.T) {
	face := text.Fallback().Face(13)
	items := make([]string, 30)
	var r *ui.Root
	r = ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			Button{Label: "Clear"}.Node(cx, "clear", func() { items = nil; r.Focus("other") }),
			Button{Label: "Other"}.Node(cx, "other", func() {}),
			ui.List(len(items), 20, func(i int) *ui.Node {
				if i == 1 {
					return nil
				}
				return ui.Row(Button{Label: fmt.Sprint("B", i, items[i])}.Node(cx, fmt.Sprint("b", i), func() {}), ui.Label(fmt.Sprint("R", i), face, gfx.Color{}))
			}).Key("list").H(100),
		)
	})
	c := gfx.NewCanvas(200, 300, 1)
	r.Draw(c)
	r.AccessTree()
	r.Draw(c)
	if s := r.AccessTree().String(); strings.Count(s, "\"B4\"") != 1 || strings.Count(s, "\"B9\"") != 1 {
		t.Errorf("rows are missing or there twice:\n%s", s)
	}
	id := named(t, r, "R4").ID
	r.SetScrollOffset("list", 35)
	r.Draw(c)
	if named(t, r, "R4").ID != id {
		t.Error("a row after a missing one changed its identity as the list scrolled")
	}
	r.SetScrollOffset("list", 0)
	r.Draw(c)
	r.AccessDo(named(t, r, "B8").ID, access.Request{Action: access.Focus})
	r.Draw(c)
	if e := named(t, r, "B8"); r.FocusedKey() != "b8" || e.Visible.Empty() {
		t.Errorf("focus is on %q, and the row is at %v", r.FocusedKey(), e.Visible)
	}
	r.AccessDo(named(t, r, "Clear").ID, access.Request{Action: access.Press})
	tree := r.AccessTree()
	if tree.Focus < 0 || tree.Elements[tree.Focus].Label != "Other" {
		t.Errorf("focus is on element %d", tree.Focus)
	}
	r.Draw(c)
	if n := len(r.AccessTree().Elements); n != 3 {
		t.Errorf("%d elements are left", n)
	}
}

func TestAccessNesting(t *testing.T) {
	face := text.Fallback().Face(13)
	var off, search, secret ui.TextField
	secret.SetText("hunter2")
	menus := 0
	style := ui.TextFieldStyle{Face: face}
	masked := style
	masked.Mask = '•'
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			ui.Col(ui.Label("Pane", face, gfx.Color{}), Button{Label: "Save"}.Node(cx, "save", func() {}),
				TextInput{Field: &off, Disabled: true}.Node(cx, "off"), Tabs{Options: []string{"A"}}.Node(cx, "tabs", nil),
			).Key("pane").Focusable(),
			ui.Row(search.Node(style, "Search", false).Grow(1), Button{Label: "Clear"}.Node(cx, "clear", func() {})).
				Key("search").Focusable(),
			ui.Row(ui.Label("Download", face, gfx.Color{}), Progress{Value: 0.5}.Node(cx).AccessLabel("Done").W(50)).
				Key("card").OnClick(func() {}).OnContextMenu(func(geom.Point) { menus++ }),
			ui.List(20, 20, func(int) *ui.Node { return secret.AreaNode(masked, "", false, 0, 20, 1) }).Key("list").H(40),
		)
	})
	c := gfx.NewCanvas(300, 400, 1)
	r.Draw(c)
	r.AccessTree()
	r.Focus("pane")
	r.Draw(c)
	tree := r.AccessTree().String()
	head, _, _ := strings.Cut(tree, "\nlist\n")
	if exp := strings.ReplaceAll(`group focused
	text value="Pane"
	button "Save"
	text field text="" disabled unnamed
	tab list
		tab "A" checked active
text field text="" placeholder="Search"
button "Clear"
button "Download"
progress "Done" now=0.5 of 0 to 1
`, "\t", "  "); head+"\n" != exp {
		t.Errorf("got\n%s\nwant\n%s", head, exp)
	}
	if strings.Contains(tree, "hunter2") {
		t.Error("shows a hidden text")
	}
	if !r.AccessDo(named(t, r, "Done").ID, access.Request{Action: access.ShowMenu}) || menus != 1 {
		t.Error("no context menu inside something that has one")
	}
}

// BenchmarkAccessTree is BenchmarkFormIdle while something is listening.
func BenchmarkAccessTree(b *testing.B) {
	r, c := newRoot()
	r.AccessTree()
	for b.Loop() {
		r.Draw(c)
		r.AccessTree()
	}
}
