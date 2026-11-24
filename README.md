# vellum

## Benchmarks

| Benchmark | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Launch: `hello` to first frame | 134 ms | | |
| Launch: `rows` (1,000 rows) to first frame | 135 ms | | |
| `ui` ScrollList1000 (scroll + redraw) | 9.88 ms | 1,534,474 | 10,924 |
| `ui` FrameList1000 | 5.41 ms | 1,534,280 | 10,924 |
| `ui` FrameWrappedText | 4.09 ms | 94,152 | 612 |
| `ui` FrameList100 | 3.08 ms | 154,456 | 1,021 |
| `ui` LayoutList1000 | 2.82 ms | 1,534,281 | 10,923 |
| `ui` BuildList1000 | 492 µs | 1,514,180 | 9,920 |
| `ui` HoverList1000 | 21.5 µs | 0 | 0 |
| `text` WrapPreLog (40-line log) | 1.94 ms | 4,464 | 8 |
| `text` DrawListWarm (28 lines) | 434 µs | 0 | 0 |
| `text` DrawShortCold | 72.8 µs | 46,052 | 121 |
| `text` DrawShortWarm | 21.3 µs | 0 | 0 |
| `text` WrapParagraph | 6.6 µs | 1,840 | 27 |
| `text` MeasureShort | 551 ns | 0 | 0 |
| `gfx` FrameList (list frame, Retina) | 3.11 ms | 54,288 | 156 |
| `gfx` FillRoundRectRetinaWindow | 1.92 ms | 0 | 0 |
| `gfx` StrokeRoundRectCard | 573 µs | 0 | 0 |
| `gfx` ClearRetinaWindow | 345 µs | 0 | 0 |
| `gfx` ClippedFill | 143 µs | 0 | 0 |
| `gfx` BlendImageIcon | 140 µs | 0 | 0 |
| `gfx` BlendMaskLine (60 glyphs) | 109 µs | 0 | 0 |
| `gfx` StrokePathIcon | 82.7 µs | 38,576 | 339 |
| `gfx` FillRoundRectButton | 82.1 µs | 0 | 0 |
| `gfx` FillRectRow | 24 µs | 0 | 0 |
| `gfx` FillPathLinear | 13.3 µs | 10,896 | 15 |
| `gfx` FillPathCircle | 2.3 µs | 2,872 | 11 |
| `gfx` BlendMaskGlyph | 1.7 µs | 0 | 0 |
| `geom` HitTest1000 | 983 ns | 0 | 0 |
| `anim` ValueGetMoving | 14 ns | 0 | 0 |
| Machine | Apple M1 Pro, Go 1.27.3, 2400×1600 @2x, `nix run .#bench`, `nix run .#launchbench` | | |
