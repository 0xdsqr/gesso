package platform

func ClipboardText() string {
	pb := class("NSPasteboard").Send(sel("generalPasteboard"))
	return goString(pb.Send(sel("stringForType:"), pasteboardString))
}

func SetClipboardText(s string) {
	pb := class("NSPasteboard").Send(sel("generalPasteboard"))
	pb.Send(sel("clearContents"))
	pb.Send(sel("setString:forType:"), nsString(s), pasteboardString)
}
