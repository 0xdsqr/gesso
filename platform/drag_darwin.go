package platform

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

const nsEventTypeLeftMouseDragged = 6

// DragOut hands a drag to the system so it can leave the window and be
// dropped in other apps, carrying the files at paths or, when there are
// none, text. Relative paths are taken from the working directory, and
// paths that are not valid UTF-8 or hold NUL, which name no file, are left
// out; invalid UTF-8 in text becomes U+FFFD. image is what the user sees
// under the pointer; it starts at frame, in window coordinates, and a
// cancelled drag slides back there. When the drag ends, wherever it was
// dropped, the window's Event gets an [input.DragEnd], with Dropped set if
// something took it; if it comes back over the window first, it arrives as
// DragEnter, DragMove and DragDrop, like a drag from another app.
//
// Call it while handling a MouseMove with the left button held, as
// [github.com/0xdsqr/gesso/ui.Root] does when a node with
// [github.com/0xdsqr/gesso/ui.Node.DragOutFiles] is dragged past the
// window's edge. At any other time, or with nothing to carry, it returns
// false and does nothing.
func (w *Window) DragOut(paths []string, text string, image *gfx.Canvas, frame geom.Rect) bool {
	if !w.open || w.event == 0 || objc.Send[uint](w.event, sel("type")) != nsEventTypeLeftMouseDragged {
		return false
	}
	var items []objc.ID
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil && validPath(abs) {
			u := class("NSURL").Send(sel("fileURLWithPath:"), nsString(abs))
			// The file, and its path as text for targets that take only text.
			items = append(items, pasteboardItem(
				pasteboardFileURL, u.Send(sel("absoluteString")),
				pasteboardString, nsString(abs)))
		}
	}
	if len(paths) == 0 && text != "" {
		items = append(items, pasteboardItem(pasteboardString, nsString(text)))
	}
	if len(items) == 0 {
		return false
	}

	b := objc.Send[nsRect](w.view, sel("bounds"))
	at := nsRect{
		Origin: nsPoint{X: float64(frame.X), Y: b.Size.H - float64(frame.Y) - float64(frame.H)},
		Size:   nsSize{W: float64(frame.W), H: float64(frame.H)},
	}
	var img objc.ID
	if image != nil && len(image.Pix) > 0 {
		cg := cgImageWith(image.Pix, image.Width, image.Height, image.Stride, cgImageAlphaPremultipliedLast)
		img = class("NSImage").Send(sel("alloc")).Send(sel("initWithCGImage:size:"), objc.ID(cg), at.Size)
		cgImageRelease(cg)
		img.Send(sel("autorelease"))
	}

	list := class("NSMutableArray").Send(sel("array"))
	for i, pb := range items {
		// Each item shows the image, the later ones stacked a little behind.
		f := at
		f.Origin.X += 3 * float64(min(i, 4))
		f.Origin.Y -= 3 * float64(min(i, 4))
		it := class("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), pb)
		it.Send(sel("setDraggingFrame:contents:"), f, img)
		list.Send(sel("addObject:"), it)
		it.Send(sel("release"))
	}
	s := w.view.Send(sel("beginDraggingSessionWithItems:event:source:"), list, w.event, w.view)
	if s == 0 {
		return false
	}
	s.Send(sel("setAnimatesToStartingPositionsOnCancelOrFail:"), true)
	return true
}

// pasteboardItem returns a new pasteboard item holding each string under
// the type before it.
func pasteboardItem(typesAndValues ...objc.ID) objc.ID {
	it := class("NSPasteboardItem").Send(sel("alloc")).Send(sel("init")).Send(sel("autorelease"))
	for i := 0; i+1 < len(typesAndValues); i += 2 {
		it.Send(sel("setString:forType:"), typesAndValues[i+1], typesAndValues[i])
	}
	return it
}

// validPath reports whether s can be a file path: non-empty, valid UTF-8,
// and free of NUL. [nsString] would carry the others across, mended, but they
// would then name a different file.
func validPath(s string) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// dragSourceMethods make the view the source of the drags [Window.DragOut]
// starts.
func dragSourceMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(objc.ID, objc.SEL, objc.ID, int) uint {
			return nsDragOperationCopy
		}},
		// Offering only copy, modifier keys would leave nothing to drop.
		{Cmd: sel("ignoreModifierKeysForDraggingSession:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("draggingSession:endedAtPoint:operation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ nsPoint, op uint) {
			if w := app.byView[self]; w != nil {
				w.dispatch(0, input.Event{Kind: input.DragEnd, Dropped: op != 0})
			}
		}},
	}
}
