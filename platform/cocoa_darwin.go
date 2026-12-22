package platform

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/objc"
)

const (
	nsActivationPolicyRegular    = 0
	nsActivationPolicyAccessory  = 1
	nsBackingStoreBuffered       = 2
	nsWindowTitleHidden          = 1
	nsTerminateCancel            = 0
	nsTerminateNow               = 1
	nsEventTypeApplicationDefine = 15
	nsRedrawDuringViewResize     = 2
	nsEventTypeLeftMouseDown     = 1
	nsToolbarStyleUnified        = 3
	nsTitlebarSeparatorNone      = 1

	nsDeliverImmediately        = 4
	nsBehaviorFullScreenPrimary = 1 << 7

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
	cfDataCreate, cfRelease                               objc.Func
	cgColorSpaceCreateWithName                            objc.Func
	cgColorSpaceCopyPropertyList                          objc.Func
	cgDataProviderCreateWithCFData, cgDataProviderRelease objc.Func
	cgImageCreate, cgImageRelease                         objc.Func

	srgb                                uintptr
	srgbProperties                      objc.ID // srgb as an object, for a surface
	darkAquaName, aquaName              objc.ID
	runLoopCommonModes                  objc.ID
	pasteboardString, pasteboardFileURL objc.ID
	fileURLsOnly                        objc.ID

	selectors = map[string]objc.SEL{}
	classes   = map[string]objc.ID{}
)

// needFrameworks loads what the package needs from the system, once.
var needFrameworks = sync.OnceValue(loadFrameworks)

func loadFrameworks() error {
	var srgbName objc.ID
	for _, f := range []struct {
		name      string
		funcs     map[string]*objc.Func
		constants map[string]*objc.ID
	}{
		{name: "AppKit", constants: map[string]*objc.ID{
			"NSAppearanceNameDarkAqua":              &darkAquaName,
			"NSAppearanceNameAqua":                  &aquaName,
			"NSPasteboardTypeString":                &pasteboardString,
			"NSPasteboardTypeFileURL":               &pasteboardFileURL,
			"NSPasteboardURLReadingFileURLsOnlyKey": &fileURLsOnly,
		}},
		{name: "QuartzCore"},
		{name: "IOSurface"},
		{name: "Foundation", constants: map[string]*objc.ID{
			"NSRunLoopCommonModes": &runLoopCommonModes,
		}},
		{name: "CoreFoundation", funcs: map[string]*objc.Func{
			"CFDataCreate": &cfDataCreate,
			"CFRelease":    &cfRelease,
		}},
		{name: "CoreGraphics", funcs: map[string]*objc.Func{
			"CGColorSpaceCreateWithName":     &cgColorSpaceCreateWithName,
			"CGColorSpaceCopyPropertyList":   &cgColorSpaceCopyPropertyList,
			"CGDataProviderCreateWithCFData": &cgDataProviderCreateWithCFData,
			"CGDataProviderRelease":          &cgDataProviderRelease,
			"CGImageCreate":                  &cgImageCreate,
			"CGImageRelease":                 &cgImageRelease,
		}, constants: map[string]*objc.ID{
			"kCGColorSpaceSRGB": &srgbName,
		}},
	} {
		lib, err := objc.Load("/System/Library/Frameworks/" + f.name + ".framework/" + f.name)
		if err != nil {
			return fmt.Errorf("platform: %w", err)
		}
		for name, p := range f.funcs {
			if *p, err = lib.Symbol(name); err != nil {
				return fmt.Errorf("platform: %w", err)
			}
		}
		for name, p := range f.constants {
			if *p, err = lib.Constant(name); err != nil {
				return fmt.Errorf("platform: %w", err)
			}
		}
	}
	srgb = cgColorSpaceCreateWithName.Call(srgbName)
	srgbProperties = objc.ID(cgColorSpaceCopyPropertyList.Call(srgb))
	return nil
}

// sel returns the selector called name, registering it the first time. It
// must be called on the main thread: the cache is not locked.
func sel(name string) objc.SEL {
	s, ok := selectors[name]
	if !ok {
		s = objc.Sel(name)
		selectors[name] = s
	}
	return s
}

// class returns the class called name, or 0 if there is none. Like [sel], it
// must be called on the main thread.
func class(name string) objc.ID {
	c, ok := classes[name]
	if !ok {
		if c = objc.Class(name); c != 0 {
			classes[name] = c
		}
	}
	return c
}

const nsUTF8StringEncoding = 4

// nsString returns an autoreleased NSString holding s. Bytes that are not
// valid UTF-8 become U+FFFD, where NSString would refuse the whole string and
// the nil it returned would make Cocoa throw.
func nsString(s string) objc.ID {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	ns := class("NSString").Send(sel("alloc")).Send(sel("initWithBytes:length:encoding:"),
		objc.ToC(unsafe.Pointer(unsafe.StringData(s))), len(s), nsUTF8StringEncoding)
	runtime.KeepAlive(s)
	return ns.Send(sel("autorelease"))
}

// goString returns the contents of the NSString s, including any NUL.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	u := s.Send(sel("UTF8String"))
	if u == 0 {
		return ""
	}
	p := *(**byte)(unsafe.Pointer(&u))
	n := int(s.Uint(sel("lengthOfBytesUsingEncoding:"), nsUTF8StringEncoding))
	if n == 0 {
		for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
			n++
		}
	}
	return string(unsafe.Slice(p, n))
}

// nsImage returns an autoreleased NSImage of the canvas, w by h points.
func nsImage(c *gfx.Canvas, w, h float64) objc.ID {
	img := cgImageWith(c.Pix, c.Width, c.Height, c.Stride, cgImageAlphaPremultipliedLast)
	defer cgImageRelease.Call(img)
	return class("NSImage").Send(sel("alloc")).Send(sel("initWithCGImage:size:"),
		objc.ID(img), objc.Size{W: w, H: h}).Send(sel("autorelease"))
}

func cgImage(pix []byte, w, h, stride int) uintptr {
	return cgImageWith(pix, w, h, stride, cgImageAlphaNoneSkipLast)
}

func cgImageWith(pix []byte, w, h, stride int, info uint32) uintptr {
	data := cfDataCreate.Call(0, objc.ToC(unsafe.Pointer(&pix[0])), len(pix))
	provider := cgDataProviderCreateWithCFData.Call(data)
	cfRelease.Call(data)
	img := cgImageCreate.Call(w, h, 8, 32, stride, srgb, info,
		provider, 0, false, int32(cgRenderingIntentDefault))
	cgDataProviderRelease.Call(provider)
	return img
}
