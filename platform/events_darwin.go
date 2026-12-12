package platform

import (
	"unicode"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/input"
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
	p := objc.Send[nsPoint](ev, sel("locationInWindow"))
	p = objc.Send[nsPoint](view, sel("convertPoint:fromView:"), p, objc.ID(0))
	b := objc.Send[nsRect](view, sel("bounds"))
	return geom.Point{X: float32(p.X), Y: float32(b.Size.H - p.Y)}
}

func dragEvent(view, info objc.ID, kind input.Kind) input.Event {
	p := objc.Send[nsPoint](info, sel("draggingLocation"))
	p = objc.Send[nsPoint](view, sel("convertPoint:fromView:"), p, objc.ID(0))
	b := objc.Send[nsRect](view, sel("bounds"))
	e := input.Event{Kind: kind, Pos: geom.Point{X: float32(p.X), Y: float32(b.Size.H - p.Y)}}
	e.Own = info.Send(sel("draggingSource")) == view
	if kind == input.DragLeave {
		return e
	}
	pb := info.Send(sel("draggingPasteboard"))
	opts := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
		class("NSNumber").Send(sel("numberWithBool:"), true), fileURLsOnly)
	urls := pb.Send(sel("readObjectsForClasses:options:"),
		class("NSArray").Send(sel("arrayWithObject:"), class("NSURL")), opts)
	if urls != 0 {
		n := objc.Send[uint](urls, sel("count"))
		for i := range n {
			e.Paths = append(e.Paths, goString(urls.Send(sel("objectAtIndex:"), i).Send(sel("path"))))
		}
	}
	if len(e.Paths) == 0 {
		if s := pb.Send(sel("stringForType:"), pasteboardString); s != 0 {
			e.Text = goString(s)
		}
	}
	return e
}

func modifiers(ev objc.ID) input.Modifiers {
	f := objc.Send[uint](ev, sel("modifierFlags"))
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
		e.Clicks = int(objc.Send[int](ev, sel("clickCount")))
	}
	return e
}

func scrollEvent(view, ev objc.ID) input.Event {
	dx := objc.Send[float64](ev, sel("scrollingDeltaX"))
	dy := objc.Send[float64](ev, sel("scrollingDeltaY"))
	precise := objc.Send[bool](ev, sel("hasPreciseScrollingDeltas"))
	if !precise {
		dx, dy = dx*lineScroll, dy*lineScroll
	}
	e := input.Event{
		Kind:    input.Scroll,
		Pos:     viewPoint(view, ev),
		Delta:   geom.Point{X: float32(dx), Y: float32(dy)},
		Mods:    modifiers(ev),
		Precise: precise,
		Phase:   phase(objc.Send[uint](ev, sel("phase"))),
	}
	if m := objc.Send[uint](ev, sel("momentumPhase")); m != 0 {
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
		e.Delta.X = float32(objc.Send[float64](ev, sel("magnification")))
		e.Phase = phase(objc.Send[uint](ev, sel("phase")))
	case input.Rotate:
		e.Delta.X = objc.Send[float32](ev, sel("rotation"))
		e.Phase = phase(objc.Send[uint](ev, sel("phase")))
	case input.Swipe:
		e.Delta = geom.Point{X: float32(objc.Send[float64](ev, sel("deltaX"))), Y: float32(objc.Send[float64](ev, sel("deltaY")))}
	}
	return e
}

func keyEvent(ev objc.ID) input.Event {
	e := input.Event{
		Kind:   input.KeyDown,
		Mods:   modifiers(ev),
		Repeat: objc.Send[bool](ev, sel("isARepeat")),
	}
	if e.Mods&(input.Command|input.Control) == 0 {
		e.Text = printable(goString(ev.Send(sel("characters"))))
	}
	if k, ok := namedKeys[objc.Send[uint16](ev, sel("keyCode"))]; ok {
		e.Key = k
		if k != input.KeySpace {
			e.Text = ""
		}
		return e
	}
	r, _ := utf8.DecodeRuneInString(goString(ev.Send(sel("charactersIgnoringModifiers"))))
	if r == utf8.RuneError || r < 0x20 || (r >= 0xF700 && r <= 0xF8FF) {
		return input.Event{}
	}
	e.Key = input.Key(unicode.ToLower(r))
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
	default:
		return class("NSCursor").Send(sel("arrowCursor"))
	}
}
