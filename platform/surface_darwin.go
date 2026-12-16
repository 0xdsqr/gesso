package platform

import (
	"image"
	"math"
	"unsafe"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/objc"
)

// surfaces are the buffers a window's frames are shown from.
//
// An IOSurface is memory shared with the window server, which draws straight
// from it on the GPU, matching colours to the display as it goes. Handing
// Core Animation an image instead makes it copy and convert every pixel on
// the CPU for every frame, some 11 ms for a Retina window, however little
// changed.
//
// The window server may still be reading a surface after the next frame is
// out, so there are a few taking turns. Each remembers what has been drawn
// since it was last filled, and only that is copied to it.
type surfaces struct {
	w, h int
	all  []*surface
}

type surface struct {
	id     objc.ID
	stride int
	stale  image.Rectangle // where the canvas is ahead of it
}

// maxSurfaces is how many a window has at most: one on screen, one on its way
// there, and one to draw to.
const maxSurfaces = 3

// next copies the canvas, of which changed is new, to a surface that is not
// being shown, and returns it, or 0 if there is no memory for one.
func (s *surfaces) next(c *gfx.Canvas, changed image.Rectangle) objc.ID {
	whole := image.Rect(0, 0, c.Width, c.Height)
	if s.w != c.Width || s.h != c.Height {
		s.release()
		s.w, s.h = c.Width, c.Height
	}
	for _, f := range s.all {
		f.stale = f.stale.Union(changed)
	}
	// The first is the one waiting longest. The last is on screen, and Core
	// Animation would not notice being given that again.
	pick := -1
	for i := 0; i < len(s.all)-1 && pick < 0; i++ {
		if !s.all[i].id.Bool(sel("isInUse")) {
			pick = i
		}
	}
	if pick < 0 && len(s.all) < maxSurfaces {
		if f := newSurface(c.Width, c.Height); f != nil {
			f.stale = whole
			s.all = append(s.all, f)
			pick = len(s.all) - 1
		}
	}
	if pick < 0 {
		if len(s.all) == 0 {
			return 0
		}
		pick = 0 // all busy: a torn frame beats none
	}
	f := s.all[pick]
	if !f.fill(c, f.stale.Intersect(whole)) {
		return 0
	}
	f.stale = image.Rectangle{}
	s.all = append(append(s.all[:pick], s.all[pick+1:]...), f)
	return f.id
}

func (s *surfaces) release() {
	for _, f := range s.all {
		f.id.Send(sel("release"))
	}
	*s = surfaces{}
}

func newSurface(w, h int) *surface {
	props := class("NSMutableDictionary").Send(sel("dictionary"))
	set := func(key string, v uint) {
		props.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithUnsignedInteger:"), v), nsString(key))
	}
	set("IOSurfaceWidth", uint(w))
	set("IOSurfaceHeight", uint(h))
	set("IOSurfaceBytesPerElement", 4)
	set("IOSurfacePixelFormat", uint(fourCC("BGRA")))
	id := class("IOSurface").Send(sel("alloc")).Send(sel("initWithProperties:"), props)
	if id == 0 {
		return nil
	}
	if srgbProperties != 0 {
		id.Send(sel("setAttachment:forKey:"), srgbProperties, nsString("IOSurfaceColorSpace"))
	}
	return &surface{id: id, stride: id.Int(sel("bytesPerRow"))}
}

// fill copies r of the canvas to the surface, and reports whether it could.
func (f *surface) fill(c *gfx.Canvas, r image.Rectangle) bool {
	if r.Empty() {
		return true
	}
	if f.id.Int(sel("lockWithOptions:seed:"), uint(0), uintptr(0)) != 0 {
		return false
	}
	base := f.id.Send(sel("baseAddress"))
	p := *(*unsafe.Pointer)(unsafe.Pointer(&base))
	dst := unsafe.Slice((*byte)(p), f.stride*c.Height)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		toBGRA(dst[y*f.stride+4*r.Min.X:][:4*r.Dx()], c.Pix[y*c.Stride+4*r.Min.X:][:4*r.Dx()])
	}
	return f.id.Int(sel("unlockWithOptions:seed:"), uint(0), uintptr(0)) == 0
}

// damaged returns the pixels of the canvas its last frame changed.
func damaged(c *gfx.Canvas) image.Rectangle {
	d, s := c.Damage, float64(c.Scale)
	lo := func(v float32) int { return int(math.Floor(float64(v) * s)) }
	hi := func(v float32) int { return int(math.Ceil(float64(v) * s)) }
	return image.Rect(lo(d.X), lo(d.Y), hi(d.MaxX()), hi(d.MaxY())).Intersect(image.Rect(0, 0, c.Width, c.Height))
}
