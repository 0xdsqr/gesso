package platform

// ClipboardText returns the text on the system clipboard, or "" if it holds
// none.
func ClipboardText() string {
	pb := class("NSPasteboard").Send(sel("generalPasteboard"))
	return goString(pb.Send(sel("stringForType:"), pasteboardString))
}

// SetClipboardText replaces the clipboard's contents with s.
func SetClipboardText(s string) {
	pb := class("NSPasteboard").Send(sel("generalPasteboard"))
	pb.Send(sel("clearContents"))
	pb.Send(sel("setString:forType:"), nsString(s), pasteboardString)
}
