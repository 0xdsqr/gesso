package platform

import (
	"image"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/objc"
)

// pixel returns the pixel at (x, y) of a surface as RGBA.
func (f *surface) pixel(x, y int) [4]byte {
	f.id.Send(sel("lockWithOptions:seed:"), uint(1), uintptr(0))
	defer f.id.Send(sel("unlockWithOptions:seed:"), uint(1), uintptr(0))
	base := f.id.Send(sel("baseAddress"))
	p := *(*unsafe.Pointer)(unsafe.Pointer(&base))
	b := unsafe.Slice((*byte)(unsafe.Add(p, y*f.stride+4*x)), 4)
	return [4]byte{b[2], b[1], b[0], b[3]}
}

func cocoa(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()
	if err := loadFrameworks(); err != nil {
		t.Fatal(err)
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	t.Cleanup(func() {
		pool.Send(sel("drain"))
		runtime.UnlockOSThread()
	})
}

func TestSurfacesKeepUp(t *testing.T) {
	cocoa(t)
	var s surfaces
	defer s.release()
	c := gfx.NewCanvas(100, 60, 2)
	colour := func(i int) gfx.Color { return gfx.Color{R: byte(i), G: byte(2 * i), B: byte(3 * i), A: 255} }
	c.Clear(colour(1))
	last := objc.ID(0)
	for i := range 20 {
		// Each frame paints another small square, and must come out with all
		// the earlier ones, whichever surface it gets.
		r := geom.Rect{X: float32(2 * i), Y: float32(i % 20), W: 2, H: 2}
		c.FillRect(r, colour(i+10))
		changed := image.Rect(0, 0, 100, 60)
		if i > 0 {
			c.Damage = r
			changed = damaged(c)
			if want := image.Rect(4*i, 2*(i%20), 4*i+4, 2*(i%20)+4); changed != want {
				t.Fatalf("damaged = %v, want %v", changed, want)
			}
		}
		id := s.next(c, changed)
		if id == 0 || id == last {
			t.Fatalf("frame %d was given surface %#x after %#x", i, id, last)
		}
		last = id
		f := s.all[len(s.all)-1]
		if f.id != id {
			t.Fatal("the last surface is not the one on screen")
		}
		for j := range i + 1 {
			w := colour(j + 10)
			if got := f.pixel(4*j+1, 2*(j%20)+1); got != [4]byte{w.R, w.G, w.B, 255} {
				t.Fatalf("frame %d, square %d is %v, want %v", i, j, got, w)
			}
		}
		if got := f.pixel(99, 59); got != [4]byte{1, 2, 3, 255} {
			t.Fatalf("frame %d has a background of %v", i, got)
		}
	}
	if len(s.all) > maxSurfaces {
		t.Errorf("made %d surfaces", len(s.all))
	}
	// Another size starts over.
	c.Resize(40, 40, 2)
	c.Clear(colour(5))
	if s.next(c, image.Rectangle{}) == 0 || len(s.all) != 1 || s.all[0].pixel(39, 39) != [4]byte{5, 10, 15, 255} {
		t.Error("the surface after a resize is wrong")
	}
}

// TestSurfaceOnLayer has Core Animation draw a layer, as the window server
// does, showing a frame as a surface and as a plain image. Both must come out
// the same, in colours and the right way up.
func TestSurfaceOnLayer(t *testing.T) {
	cocoa(t)
	draw := newLayerRenderer(t, 64)
	colours := []gfx.Color{{R: 250, G: 20, B: 30, A: 255}, {R: 10, G: 200, B: 40, A: 255}, {R: 5, G: 60, B: 240, A: 255}, {R: 128, G: 128, B: 128, A: 255}}
	c := gfx.NewCanvas(64, 64, 1)
	for i, col := range colours {
		c.FillRect(geom.Rect{X: float32(i%2) * 32, Y: float32(i/2) * 32, W: 32, H: 32}, col)
	}
	var s surfaces
	defer s.release()
	img := cgImage(c.Pix, c.Width, c.Height, c.Stride)
	defer cgImageRelease.Call(img)
	asImage, asSurface := draw(objc.ID(img)), draw(s.next(c, image.Rect(0, 0, 64, 64)))
	for i := range asImage {
		for k := range 3 {
			if a, b := int(asImage[i][k]), int(asSurface[i][k]); a-b > 2 || b-a > 2 {
				t.Fatalf("the corners are %v as an image and %v as a surface", asImage, asSurface)
			}
		}
	}
	if asSurface[0] == asSurface[1] || asSurface[0] == asSurface[2] {
		t.Errorf("the corners are %v, want %v in some order", asSurface, colours)
	}
}

// newLayerRenderer returns a function that has Core Animation draw a layer
// with the contents given on the GPU, and returns the middle of each quarter.
func newLayerRenderer(t *testing.T, size int) func(contents objc.ID) [4][4]byte {
	metal, err := objc.Load("/System/Library/Frameworks/Metal.framework/Metal")
	if err != nil {
		t.Skip(err)
	}
	quartz, err := objc.Load("/System/Library/Frameworks/QuartzCore.framework/QuartzCore")
	if err != nil {
		t.Fatal(err)
	}
	create, err := metal.Symbol("MTLCreateSystemDefaultDevice")
	if err != nil {
		t.Fatal(err)
	}
	spaceKey, err := quartz.Constant("kCARendererColorSpace")
	if err != nil {
		t.Fatal(err)
	}
	device := objc.ID(create.Call())
	if device == 0 {
		t.Skip("no GPU")
	}
	return func(contents objc.ID) (got [4][4]byte) {
		bounds := objc.Rect{W: float64(size), H: float64(size)}
		layer := class("CALayer").Send(sel("layer"))
		layer.Send(sel("setFrame:"), bounds)
		layer.Send(sel("setContents:"), contents)

		target := newSurface(size, size)
		if target == nil {
			t.Fatal("no surface to draw to")
		}
		defer target.id.Send(sel("release"))
		const bgra8Unorm, shaderRead, renderTarget = 80, 1, 4
		desc := class("MTLTextureDescriptor").Send(sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"),
			uint(bgra8Unorm), uint(size), uint(size), false)
		desc.Send(sel("setUsage:"), uint(shaderRead|renderTarget))
		texture := device.Send(sel("newTextureWithDescriptor:iosurface:plane:"), desc, target.id, uint(0))
		defer texture.Send(sel("release"))
		options := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"), objc.ID(srgb), spaceKey)
		r := class("CARenderer").Send(sel("rendererWithMTLTexture:options:"), texture, options)
		r.Send(sel("setLayer:"), layer)
		r.Send(sel("setBounds:"), bounds)
		class("CATransaction").Send(sel("flush"))
		r.Send(sel("beginFrameAtTime:timeStamp:"), 0.0, uintptr(0))
		r.Send(sel("addUpdateRect:"), bounds)
		r.Send(sel("render"))
		r.Send(sel("endFrame"))
		for range 200 { // the GPU finishes in its own time
			for i := range got {
				got[i] = target.pixel(size/4+size/2*(i%2), size/4+size/2*(i/2))
			}
			if got[0][3] != 0 && got[3][3] != 0 {
				return got
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("nothing was drawn")
		return got
	}
}

// BenchmarkPresent compares ways to get a frame to Core Animation, up to
// where its own work begins.
func BenchmarkPresent(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := loadFrameworks(); err != nil {
		b.Fatal(err)
	}
	c := gfx.NewCanvas(1960, 1640, 2)
	c.Clear(gfx.Color{R: 1, G: 2, B: 3, A: 255})
	run := func(name string, changed image.Rectangle) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			var s surfaces
			defer s.release()
			for b.Loop() {
				s.next(c, changed)
			}
		})
	}
	run("damage", image.Rect(100, 100, 500, 112))
	run("whole", image.Rect(0, 0, 1960, 1640))
	b.Run("image", func(b *testing.B) {
		for b.Loop() {
			cgImageRelease.Call(cgImage(c.Pix, c.Width, c.Height, c.Stride))
		}
	})
}
