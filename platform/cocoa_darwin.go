package platform

import (
	"fmt"
	"runtime"
	"strings"
	"structs"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type nsPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type nsSize struct {
	_    structs.HostLayout
	W, H float64
}

type nsRect struct {
	_      structs.HostLayout
	Origin nsPoint
	Size   nsSize
}

const (
	nsActivationPolicyRegular    = 0
	nsBackingStoreBuffered       = 2
	nsWindowTitleHidden          = 1
	nsTerminateCancel            = 0
	nsTerminateNow               = 1
	nsEventTypeApplicationDefine = 15
	nsRedrawDuringViewResize     = 2
	nsEventTypeLeftMouseDown     = 1
	nsToolbarStyleUnified        = 3
	nsTitlebarSeparatorNone      = 1

	nsStyleTitled         = 1 << 0
	nsStyleClosable       = 1 << 1
	nsStyleMiniaturizable = 1 << 2
	nsStyleResizable      = 1 << 3
	nsStyleFullSizeView   = 1 << 15

	nsTrackingMouseEnteredAndExited = 0x01
	nsTrackingMouseMoved            = 0x02
	nsTrackingCursorUpdate          = 0x04
	nsTrackingActiveInKeyWindow     = 0x20
	nsTrackingInVisibleRect         = 0x200

	cgImageAlphaNoneSkipLast      = 5
	cgImageAlphaPremultipliedLast = 1
	cgRenderingIntentDefault      = 0
)

var (
	cfDataCreate                   func(alloc uintptr, bytes *byte, length int) uintptr
	cfRelease                      func(ref uintptr)
	cgColorSpaceCreateWithName     func(name uintptr) uintptr
	cgDataProviderCreateWithCFData func(data uintptr) uintptr
	cgDataProviderRelease          func(p uintptr)
	cgImageCreate                  func(w, h, bpc, bpp, bpr int, cs uintptr, info uint32, provider, decode uintptr, interpolate bool, intent int32) uintptr
	cgImageRelease                 func(img uintptr)

	srgb               uintptr
	darkAquaName       objc.ID
	aquaName           objc.ID
	runLoopCommonModes objc.ID
	pasteboardString   objc.ID
	pasteboardFileURL  objc.ID
	fileURLsOnly       objc.ID
	selectorsByKey     = map[string]objc.SEL{}
)

func loadFrameworks() error {
	open := func(path string) (uintptr, error) {
		h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return 0, fmt.Errorf("platform: dlopen %s: %w", path, err)
		}
		return h, nil
	}
	appKit, err := open("/System/Library/Frameworks/AppKit.framework/AppKit")
	if err != nil {
		return err
	}
	if _, err := open("/System/Library/Frameworks/QuartzCore.framework/QuartzCore"); err != nil {
		return err
	}
	cg, err := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
	if err != nil {
		return err
	}
	cf, err := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
	if err != nil {
		return err
	}
	foundation, err := open("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&cfDataCreate, cf, "CFDataCreate")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&cgColorSpaceCreateWithName, cg, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&cgDataProviderCreateWithCFData, cg, "CGDataProviderCreateWithCFData")
	purego.RegisterLibFunc(&cgDataProviderRelease, cg, "CGDataProviderRelease")
	purego.RegisterLibFunc(&cgImageCreate, cg, "CGImageCreate")
	purego.RegisterLibFunc(&cgImageRelease, cg, "CGImageRelease")

	srgbName, err := constant(cg, "kCGColorSpaceSRGB")
	if err != nil {
		return err
	}
	srgb = cgColorSpaceCreateWithName(srgbName)
	dark, err := constant(appKit, "NSAppearanceNameDarkAqua")
	if err != nil {
		return err
	}
	darkAquaName = objc.ID(dark)
	aqua, err := constant(appKit, "NSAppearanceNameAqua")
	if err != nil {
		return err
	}
	aquaName = objc.ID(aqua)
	pbString, err := constant(appKit, "NSPasteboardTypeString")
	if err != nil {
		return err
	}
	pasteboardString = objc.ID(pbString)
	pbFile, err := constant(appKit, "NSPasteboardTypeFileURL")
	if err != nil {
		return err
	}
	pasteboardFileURL = objc.ID(pbFile)
	urlsOnly, err := constant(appKit, "NSPasteboardURLReadingFileURLsOnlyKey")
	if err != nil {
		return err
	}
	fileURLsOnly = objc.ID(urlsOnly)
	modes, err := constant(foundation, "NSRunLoopCommonModes")
	if err != nil {
		return err
	}
	runLoopCommonModes = objc.ID(modes)
	return nil
}

func constant(lib uintptr, name string) (uintptr, error) {
	addr, err := purego.Dlsym(lib, name)
	if err != nil {
		return 0, fmt.Errorf("platform: %s: %w", name, err)
	}
	return **(**uintptr)(unsafe.Pointer(&addr)), nil
}

// sel returns the selector called name, registering it the first time. It
// must be called on the main thread: the cache is not locked.
func sel(name string) objc.SEL {
	s, ok := selectorsByKey[name]
	if !ok {
		s = objc.RegisterName(name)
		selectorsByKey[name] = s
	}
	return s
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

const nsUTF8StringEncoding = 4

// nsString returns an autoreleased NSString holding s. Bytes that are not
// valid UTF-8 become U+FFFD and NUL is kept, where stringWithUTF8String:
// would return nil for the first, which Cocoa throws on, and cut the string
// short at the second.
func nsString(s string) objc.ID {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if strings.IndexByte(s, 0) < 0 {
		return class("NSString").Send(sel("stringWithUTF8String:"), s)
	}
	ns := class("NSString").Send(sel("alloc")).Send(sel("initWithBytes:length:encoding:"),
		unsafe.Pointer(unsafe.StringData(s)), uint(len(s)), uint(nsUTF8StringEncoding))
	runtime.KeepAlive(s)
	return ns.Send(sel("autorelease"))
}

// goString returns the contents of the NSString s, including any NUL.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[*byte](s, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := int(objc.Send[uint](s, sel("lengthOfBytesUsingEncoding:"), uint(nsUTF8StringEncoding)))
	if n == 0 {
		for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
			n++
		}
	}
	return string(unsafe.Slice(p, n))
}

func cgImage(pix []byte, w, h, stride int) uintptr {
	return cgImageWith(pix, w, h, stride, cgImageAlphaNoneSkipLast)
}

func cgImageWith(pix []byte, w, h, stride int, info uint32) uintptr {
	data := cfDataCreate(0, &pix[0], len(pix))
	provider := cgDataProviderCreateWithCFData(data)
	cfRelease(data)
	img := cgImageCreate(w, h, 8, 32, stride, srgb, info,
		provider, 0, false, cgRenderingIntentDefault)
	cgDataProviderRelease(provider)
	return img
}
