package platform

import (
	"bytes"
	"fmt"
	"testing"
)

func TestToBGRA(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 15, 16, 17, 33, 100} {
		src, want := make([]byte, 4*n), make([]byte, 4*n+4)
		for i := range n {
			r, g, b := byte(7*i+1), byte(5*i+2), byte(3*i+3)
			copy(src[4*i:], []byte{r, g, b, byte(i)})
			copy(want[4*i:], []byte{b, g, r, 255})
		}
		for name, fn := range map[string]func(dst, src []byte){"toBGRA": toBGRA, "bgraWords": bgraWords} {
			got := make([]byte, 4*n+4) // what is past the end stays as it was
			if fn(got[:4*n], src); !bytes.Equal(got, want) {
				t.Errorf("%s of %d pixels = %v, want %v", name, n, got, want)
			}
		}
	}
}

func BenchmarkToBGRA(b *testing.B) {
	for _, px := range []int{100, 1960 * 1640} {
		src, dst := make([]byte, 4*px), make([]byte, 4*px)
		b.Run(fmt.Sprint(px), func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			for b.Loop() {
				toBGRA(dst, src)
			}
		})
	}
}
