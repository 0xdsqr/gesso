package platform

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/objc"
)

const (
	nsModShift   = 1 << 17
	nsModControl = 1 << 18
	nsModOption  = 1 << 19
	nsModCommand = 1 << 20

	lineScroll = 16

	nsPhaseBegan     = 1
	nsPhaseEnded     = 8
	nsPhaseCancelled = 16
)

var namedKeys = map[uint16]input.Key{
	36:  input.KeyEnter,
	76:  input.KeyEnter,
	53:  input.KeyEscape,
	48:  input.KeyTab,
	51:  input.KeyBackspace,
	117: input.KeyDelete,
	126: input.KeyArrowUp,
	125: input.KeyArrowDown,
	123: input.KeyArrowLeft,
	124: input.KeyArrowRight,
	115: input.KeyHome,
	119: input.KeyEnd,
	116: input.KeyPageUp,
	121: input.KeyPageDown,
	49:  input.KeySpace,
	122: input.KeyF1,
	120: input.KeyF2,
	99:  input.KeyF3,
	118: input.KeyF4,
	96:  input.KeyF5,
	97:  input.KeyF6,
	98:  input.KeyF7,
	100: input.KeyF8,
	101: input.KeyF9,
	109: input.KeyF10,
	103: input.KeyF11,
	111: input.KeyF12,
}

func (w *Window) dispatch(native objc.ID, ev input.Event) bool {
	if w.opts.Event == nil || ev.Kind == 0 {
		return false
	}
	prev := w.event
	w.event = native
	defer func() { w.event = prev }()
	return w.opts.Event(ev)
}

func nsModifierMask(m input.Modifiers) uint {
	var f uint
	if m&input.Shift != 0 {
		f |= nsModShift
	}
	if m&input.Control != 0 {
		f |= nsModControl
	}
	if m&input.Option != 0 {
		f |= nsModOption
	}
	if m&input.Command != 0 {
		f |= nsModCommand
	}
	return f
}

func viewPoint(view, ev objc.ID) geom.Point {
	p := ev.Point(sel("locationInWindow"))
	p = view.Point(sel("convertPoint:fromView:"), p, objc.ID(0))
	b := view.Rect(sel("bounds"))
	return geom.Point{X: float32(p.X), Y: float32(b.H - p.Y)}
}

// dragged is what the drag over a window carries. It can be large, and does not
// change on the way, so it is read once.
var dragged struct {
	number int // which drag it is
	paths  []string
	text   string
}

func dragEvent(view, info objc.ID, kind input.Kind) input.Event {
	p := info.Point(sel("draggingLocation"))
	p = view.Point(sel("convertPoint:fromView:"), p, objc.ID(0))
	b := view.Rect(sel("bounds"))
	e := input.Event{Kind: kind, Pos: geom.Point{X: float32(p.X), Y: float32(b.H - p.Y)}}
	e.Own = info.Send(sel("draggingSource")) == view
	if kind != input.DragLeave {
		number := info.Int(sel("draggingSequenceNumber"))
		if kind == input.DragEnter || number != dragged.number {
			dragged.number = number
			dragged.paths, dragged.text = draggedContent(info)
		}
		e.Paths, e.Text = slices.Clone(dragged.paths), dragged.text
	}
	if kind == input.DragLeave || kind == input.DragDrop {
		dragged.number, dragged.paths, dragged.text = 0, nil, ""
	}
	return e
}

// draggedContent returns the files that the drag carries, or else its text.
func draggedContent(info objc.ID) (paths []string, text string) {
	pb := info.Send(sel("draggingPasteboard"))
	opts := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
		class("NSNumber").Send(sel("numberWithBool:"), true), fileURLsOnly)
	urls := pb.Send(sel("readObjectsForClasses:options:"),
		class("NSArray").Send(sel("arrayWithObject:"), class("NSURL")), opts)
	if urls != 0 {
		n := urls.Uint(sel("count"))
		for i := range n {
			paths = append(paths, goString(urls.Send(sel("objectAtIndex:"), i).Send(sel("path"))))
		}
	}
	if len(paths) == 0 {
		if s := pb.Send(sel("stringForType:"), pasteboardString); s != 0 {
			text = goString(s)
		}
	}
	return paths, text
}

func modifiers(ev objc.ID) input.Modifiers {
	f := ev.Uint(sel("modifierFlags"))
	var m input.Modifiers
	if f&nsModShift != 0 {
		m |= input.Shift
	}
	if f&nsModControl != 0 {
		m |= input.Control
	}
	if f&nsModOption != 0 {
		m |= input.Option
	}
	if f&nsModCommand != 0 {
		m |= input.Command
	}
	return m
}

func mouseEvent(view, ev objc.ID, kind input.Kind, b input.Button) input.Event {
	e := input.Event{Kind: kind, Pos: viewPoint(view, ev), Button: b, Mods: modifiers(ev)}
	if kind != input.MouseMove {
		e.Clicks = int(ev.Int(sel("clickCount")))
	}
	return e
}

func scrollEvent(view, ev objc.ID) input.Event {
	dx := ev.Float(sel("scrollingDeltaX"))
	dy := ev.Float(sel("scrollingDeltaY"))
	precise := ev.Bool(sel("hasPreciseScrollingDeltas"))
	if !precise {
		dx, dy = dx*lineScroll, dy*lineScroll
	}
	e := input.Event{
		Kind:    input.Scroll,
		Pos:     viewPoint(view, ev),
		Delta:   geom.Point{X: float32(dx), Y: float32(dy)},
		Mods:    modifiers(ev),
		Precise: precise,
		Phase:   phase(ev.Uint(sel("phase"))),
	}
	if m := ev.Uint(sel("momentumPhase")); m != 0 {
		e.Momentum, e.Phase = true, phase(m)
	}
	return e
}

func phase(p uint) input.Phase {
	switch {
	case p&nsPhaseBegan != 0:
		return input.PhaseBegan
	case p&(nsPhaseEnded|nsPhaseCancelled) != 0:
		return input.PhaseEnded
	case p != 0:
		return input.PhaseChanged
	}
	return input.PhaseNone
}

func gestureEvent(view, ev objc.ID, kind input.Kind) input.Event {
	e := input.Event{Kind: kind, Pos: viewPoint(view, ev), Mods: modifiers(ev), Precise: true}
	switch kind {
	case input.Magnify:
		e.Delta.X = float32(ev.Float(sel("magnification")))
		e.Phase = phase(ev.Uint(sel("phase")))
	case input.Rotate:
		e.Delta.X = ev.Float32(sel("rotation"))
		e.Phase = phase(ev.Uint(sel("phase")))
	case input.Swipe:
		e.Delta = geom.Point{X: float32(ev.Float(sel("deltaX"))), Y: float32(ev.Float(sel("deltaY")))}
	}
	return e
}

func keyEvent(ev objc.ID) input.Event {
	e := input.Event{
		Kind:   input.KeyDown,
		Code:   keyCode(ev),
		Mods:   modifiers(ev),
		Repeat: ev.Bool(sel("isARepeat")),
	}
	if e.Mods&(input.Command|input.Control) == 0 {
		e.Text = printable(goString(ev.Send(sel("characters"))))
	}
	if k, ok := namedKeys[uint16(ev.Uint(sel("keyCode")))]; ok {
		e.Key = k
		if k != input.KeySpace {
			e.Text = ""
		}
		return e
	}
	r, _ := utf8.DecodeRuneInString(goString(ev.Send(sel("charactersIgnoringModifiers"))))
	if r > 0x7E && e.Mods&input.Command != 0 {
		// Keyboards for other scripts type Latin letters with Command, so
		// that shortcuts work, but leave that out here.
		if l, _ := utf8.DecodeRuneInString(goString(ev.Send(sel("characters")))); l > 0x20 && l < 0x7F {
			r = l
		}
	}
	if r == utf8.RuneError || r < 0x20 || (r >= 0xF700 && r <= 0xF8FF) {
		return e // Key stays 0: only Code names it
	}
	e.Key = input.Key(unicode.ToLower(r))
	return e
}

func keyUpEvent(ev objc.ID) input.Event {
	e := keyEvent(ev)
	e.Kind, e.Text, e.Repeat = input.KeyUp, "", false
	return e
}

func printable(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 0x20 && r != 0x7f && (r < 0xF700 || r > 0xF8FF) {
			out = append(out, r)
		}
	}
	return string(out)
}

func nsCursor(c input.Cursor) objc.ID {
	switch c {
	case input.CursorPointer:
		return class("NSCursor").Send(sel("pointingHandCursor"))
	case input.CursorText:
		return class("NSCursor").Send(sel("IBeamCursor"))
	case input.CursorResizeX:
		return class("NSCursor").Send(sel("resizeLeftRightCursor"))
	case input.CursorResizeY:
		return class("NSCursor").Send(sel("resizeUpDownCursor"))
	default:
		return class("NSCursor").Send(sel("arrowCursor"))
	}
}
