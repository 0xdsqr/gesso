package bundle

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// iconSizes are the pictures of an icon file, by the code that names each
// one: https://en.wikipedia.org/wiki/Apple_Icon_Image_format. The codes for 16
// and 32 pixels on a display that is not Retina need an older format and are
// left out; the system scales the others.
var iconSizes = []struct {
	code string
	size int
}{
	{"ic12", 64}, // 32 points at 2x
	{"ic07", 128},
	{"ic13", 256}, // 128 points at 2x
	{"ic08", 256},
	{"ic14", 512}, // 256 points at 2x
	{"ic09", 512},
	{"ic10", 1024}, // 512 points at 2x
	{"ic11", 32},   // 16 points at 2x
}

// icns returns an icon file with the picture at every size, or at those up to
// its own if it is small.
func icns(img *gfx.Image) ([]byte, error) {
	w, h := img.Size()
	if w != h || w < 128 {
		return nil, fmt.Errorf("bundle: the icon is %d by %d pixels; it should be square, and 1024 pixels wide to look sharp", w, h)
	}
	pictures := map[int][]byte{}
	out := make([]byte, 8)
	for _, s := range iconSizes {
		if s.size > w && s.size > 128 {
			continue
		}
		data := pictures[s.size]
		if data == nil {
			c := gfx.NewCanvas(s.size, s.size, 1)
			c.DrawImage(img, geom.Rect{W: float32(s.size), H: float32(s.size)}, 0)
			var b bytes.Buffer
			if err := png.Encode(&b, c.Image()); err != nil {
				return nil, fmt.Errorf("bundle: icon: %w", err)
			}
			data = b.Bytes()
			pictures[s.size] = data
		}
		out = append(out, s.code...)
		out = binary.BigEndian.AppendUint32(out, uint32(8+len(data)))
		out = append(out, data...)
	}
	copy(out, "icns")
	binary.BigEndian.PutUint32(out[4:], uint32(len(out)))
	return out, nil
}
