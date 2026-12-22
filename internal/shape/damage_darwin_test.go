package shape

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/internal/opentype"
)

// A font with damaged tables shapes into something, soon. It depends on the
// machine's fonts, so it only runs with GESSO_LIVE=1.
func TestDamagedFonts(t *testing.T) {
	if os.Getenv("GESSO_LIVE") != "1" {
		t.Skip("set GESSO_LIVE=1 to damage the system's fonts, in memory")
	}
	r := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0))
	for _, name := range []string{"SFArabic.ttf", "SFHebrew.ttf", "Kohinoor.ttc", "NotoSansKannada.ttc", "ThonburiUI.ttc", "SFNS.ttf"} {
		data, err := os.ReadFile("/System/Library/Fonts/" + name)
		if err != nil {
			t.Log(err)
			continue
		}
		var words []string
		for _, s := range samples {
			words = append(words, strings.Fields(s.text)...)
		}
		f, err := opentype.Parse(data, 0)
		if err != nil {
			t.Fatal(err)
		}
		tables := [][]byte{f.Table("GSUB"), f.Table("GPOS"), f.Table("GDEF")}
		saved := make([][]byte, len(tables))
		for i, t := range tables {
			saved[i] = append([]byte(nil), t...)
		}
		slowest := time.Duration(0)
		for range 1500 {
			for i, t := range tables {
				copy(t, saved[i])
				for range r.IntN(40) {
					if len(t) == 0 {
						break
					}
					at := r.IntN(len(t))
					if r.IntN(2) == 0 {
						at = r.IntN(min(len(t), 3000)) // where the structure is
					}
					t[at] = byte(r.Uint32())
				}
			}
			f, err := opentype.Parse(data, 0)
			if err != nil {
				continue
			}
			s := NewShaper(f)
			for range 12 {
				w := []rune(words[r.IntN(len(words))])
				start := time.Now()
				for _, g := range s.Shape(w, 0, len(w), ScriptOf(w[0]), r.IntN(2) == 0) {
					if g.Cluster < 0 || int(g.Cluster) >= len(w) {
						t.Fatalf("%s: a glyph of %q is for character %d", name, string(w), g.Cluster)
					}
				}
				slowest = max(slowest, time.Since(start))
				for i := 1; i < len(w); i++ {
					s.Reacts(ScriptOf(w[0]), f.Glyph(w[i-1]), f.Glyph(w[i]))
				}
				s.Covers(w, ScriptOf(w[0]))
			}
		}
		t.Logf("%s: the slowest word took %v", name, slowest)
		if slowest > time.Second {
			t.Errorf("%s: a word took %v", name, slowest)
		}
	}
}
