# Performance

Every package has benchmarks, and launch time is measured from process start to the first drawn frame. CI fails if launch takes longer than 500 ms.

## Running them

```sh
nix run .#bench             # all package benchmarks
nix run .#bench -- --save   # record a new bench/baseline.txt
nix run .#launchbench       # launch to first frame
```

Compare a change against the recorded baseline with `benchstat bench/baseline.txt new.txt`. `nix build .#benchstat` provides it.

## Results

| Benchmark | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Launch: `hello` to first frame | 117 ms | | |
| Launch: `rows` (1,000 rows) to first frame | 117 ms | | |
| Launch: `gallery` to first frame | 130 ms | | |
| `ui` VirtualFrame100000 (100,000-row list, full frame) | 946 µs | 22,584 | 142 |
| `ui` VirtualScroll100000 (scroll + redraw) | 928 µs | 23,272 | 158 |
| `ui` ScrollList1000 (plain list, scroll + redraw) | 1.42 ms | 1,514,176 | 9,920 |
| `ui` FrameList1000 | 1.45 ms | 1,514,176 | 9,920 |
| `ui` FrameWrappedText (40 paragraphs) | 3.60 ms | 11,104 | 50 |
| `ui` LayoutList1000 | 615 µs | 1,514,182 | 9,920 |
| `ui` BuildList1000 | 438 µs | 1,514,178 | 9,920 |
| `ui` FocusTab1000 (Tab through 1,000 rows) | 34.9 µs | 1 | 0 |
| `ui` HoverList1000 | 21.1 µs | 0 | 0 |
| `widget` FormFrame (120 widgets, full frame) | 2.78 ms | 113,944 | 1,177 |
| `widget` MenuOpenFrame (form + open menu) | 3.18 ms | 117,248 | 1,208 |
| `widget` DialogFrame (form + modal dialog) | 7.39 ms | 116,528 | 1,197 |
| `widget` Typing (key + redraw) | 2.95 ms | 113,953 | 1,178 |
| `text` DrawListWarm (28 lines) | 423 µs | 0 | 0 |
| `text` WrapPreLog (40-line log) | 23.0 µs | 4,464 | 8 |
| `text` MeasureUncached (paragraph) | 1.79 µs | 0 | 0 |
| `text` MeasureShort (cached) | 8 ns | 0 | 0 |
| `text` SystemUI (shared font) | 30 ns | 0 | 0 |
| `gfx` FillScrimRetinaWindow | 3.65 ms | 0 | 0 |
| `gfx` FrameList (list frame, Retina) | 1.63 ms | 5 | 0 |
| `gfx` FillShadowMenuHole | 422 µs | 0 | 0 |
| `gfx` ClearRetinaWindow | 321 µs | 0 | 0 |
| `gfx` StrokeRoundRectCard | 70.7 µs | 0 | 0 |
| `gfx` StrokePathIcon | 54 µs | 0 | 0 |
| `gfx` FillRoundRectButton | 7.0 µs | 0 | 0 |
| `geom` HitTest1000 | 946 ns | 0 | 0 |
| `theme` For (build a theme) | 240 ns | 448 | 2 |
| `anim` ValueGetMoving | 13 ns | 0 | 0 |
| Machine | Apple M1 Pro, Go 1.27.3, 2400×1600 @2x, `nix run .#bench`, `nix run .#launchbench` | | |

These numbers come from a quiet machine. Under heavy load, run old and new code alternately and compare the pairs.
