package text

import (
	"fmt"
	"os"
	"sync"

	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/internal/plainfont"
)

// Font is a parsed TrueType or OpenType font. A Font may be shared between
// goroutines.
type Font struct {
	ot       *opentype.Font
	name     string
	data     []byte
	shared   bool
	fallback bool
	color    *sbixTable
	mu       sync.Mutex
	faces    map[faceKey]*Face
	shaping
}

var shared struct {
	sync.Mutex
	fonts map[string]*Font
}

type faceKey struct {
	size float32
	bold bool
}

// Parse reads a font from TrueType, OpenType or collection data. Of a
// collection it uses the first font with Latin letters, or the first there is
// if none has them. name is used in error messages and returned by
// [Font.Name]. data must not be changed afterwards.
func Parse(data []byte, name string) (*Font, error) {
	var found *opentype.Font
	var failed error
	for i := range opentype.Count(data) {
		f, err := opentype.Parse(data, i)
		if err != nil {
			failed = err
			continue
		}
		latin := f.Glyph('a') != 0
		if found == nil || latin {
			found = f
		}
		if latin {
			break
		}
	}
	switch {
	case found != nil:
		return &Font{ot: found, name: name, faces: map[faceKey]*Face{}}, nil
	case failed != nil:
		return nil, fmt.Errorf("text: parse %s: %w", name, failed)
	}
	return nil, fmt.Errorf("text: %s: no fonts in the file", name)
}

// Load memory-maps and parses the font file at path. [Font.Close] unmaps it.
func Load(path string) (*Font, error) {
	data, err := mapFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(data, path)
	if err != nil {
		_ = unmapFile(data)
		return nil, err
	}
	f.data = data
	return f, nil
}

// Close releases a font returned by [Load]. Faces from it must not be used
// afterwards. Closing a shared system or fallback font does nothing.
func (f *Font) Close() error {
	if f.shared || f.data == nil {
		return nil
	}
	data := f.data
	f.mu.Lock()
	f.data, f.ot = nil, nil
	clear(f.faces)
	f.mu.Unlock()
	return unmapFile(data)
}

// Fallback returns gesso's own plain font, shared by every caller. It is part
// of the program, so it is there whatever the system has, and looks the same
// everywhere. It has Latin letters, punctuation and a few symbols.
func Fallback() *Font {
	return sharedFont("plain", func() *Font { return mustParse(plainfont.Regular(), "gesso plain") })
}

// FallbackMono returns the monospaced version of the [Fallback] font, shared
// by every caller.
func FallbackMono() *Font {
	return sharedFont("plain mono", func() *Font { return mustParse(plainfont.Mono(), "gesso plain mono") })
}

// SystemUI returns the platform's interface font, SF on macOS, shared by
// every caller. The GESSO_FONT environment variable names a font file to use
// instead. When neither is found it returns the [Fallback] font.
func SystemUI() *Font {
	override := os.Getenv("GESSO_FONT")
	if f := sharedFont("ui:"+override, func() *Font { return first(override, systemUIPaths) }); f != nil {
		return f
	}
	return Fallback()
}

// SystemMono returns the platform's monospaced font, SF Mono on macOS, shared
// by every caller. The GESSO_MONO_FONT environment variable names a font file
// to use instead. When neither is found it returns the [FallbackMono] font.
func SystemMono() *Font {
	override := os.Getenv("GESSO_MONO_FONT")
	if f := sharedFont("mono:"+override, func() *Font { return first(override, systemMonoPaths) }); f != nil {
		return f
	}
	return FallbackMono()
}

// sharedFont returns the font load returns the first time, which may be nil.
func sharedFont(key string, load func() *Font) *Font {
	shared.Lock()
	defer shared.Unlock()
	if f, ok := shared.fonts[key]; ok {
		return f
	}
	f := load()
	if f != nil {
		f.shared = true
	}
	if shared.fonts == nil {
		shared.fonts = map[string]*Font{}
	}
	shared.fonts[key] = f
	return f
}

func mustParse(data []byte, name string) *Font {
	f, err := Parse(data, name)
	if err != nil {
		panic(err)
	}
	return f
}

func first(override string, paths []string) *Font {
	if override != "" {
		paths = append([]string{override}, paths...)
	}
	for _, p := range paths {
		if f, err := Load(p); err == nil {
			return f
		}
	}
	return nil
}

// regular returns the font in the same file whose weight is nearest to
// regular, the first if there are several.
func regular(f *Font) *opentype.Font {
	best, off := f.ot, 1<<16
	for i := range opentype.Count(f.data) {
		ot, err := opentype.Parse(f.data, i)
		if err != nil {
			continue
		}
		d := off
		if os2 := ot.Table("OS/2"); len(os2) >= 6 {
			d = int(os2[4])<<8 | int(os2[5]) - 400
		}
		if d = max(d, -d); d < off {
			best, off = ot, d
		}
	}
	return best
}

var fallbacks struct {
	sync.Mutex
	fonts []*Font
	tried []bool
}

func fallbackFont(i int) *Font {
	fallbacks.Lock()
	defer fallbacks.Unlock()
	if fallbacks.tried == nil {
		fallbacks.fonts = make([]*Font, len(fallbackPaths))
		fallbacks.tried = make([]bool, len(fallbackPaths))
	}
	if !fallbacks.tried[i] {
		fallbacks.tried[i] = true
		if f, err := Load(fallbackPaths[i]); err == nil {
			f.ot = regular(f)
			f.shared, f.fallback = true, true
			f.color = parseSbix(f.ot.Table("sbix"), f.ot.NumGlyphs)
			fallbacks.fonts[i] = f
		}
	}
	return fallbacks.fonts[i]
}

// Name returns the name or path the font was loaded with.
func (f *Font) Name() string { return f.name }

// Face returns the font at size points.
func (f *Font) Face(size float32) *Face { return f.face(faceKey{size, false}) }

// Bold returns the font at size points, emboldened by thickening its glyphs.
func (f *Font) Bold(size float32) *Face { return f.face(faceKey{size, true}) }

func (f *Font) face(k faceKey) *Face {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc, ok := f.faces[k]; ok {
		return fc
	}
	fc := newFace(f, k.size, k.bold)
	f.faces[k] = fc
	return fc
}
