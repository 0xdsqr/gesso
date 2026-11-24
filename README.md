# vellum

## Benchmarks

| Benchmark | Time/op | Bytes/op | Allocs/op |
| --- | ---: | ---: | ---: |
| `gfx` FrameList (list frame, Retina) | 3.30 ms | 54,288 | 156 |
| `gfx` FillRoundRectRetinaWindow | 1.97 ms | 0 | 0 |
| `gfx` StrokeRoundRectCard | 460 µs | 0 | 0 |
| `gfx` ClearRetinaWindow | 347 µs | 0 | 0 |
| `gfx` ClippedFill | 222 µs | 0 | 0 |
| `gfx` BlendImageIcon | 190 µs | 0 | 0 |
| `gfx` BlendMaskLine (60 glyphs) | 115 µs | 0 | 0 |
| `gfx` StrokePathIcon | 108 µs | 38,576 | 339 |
| `gfx` FillRoundRectButton | 72 µs | 0 | 0 |
| `gfx` FillRectRow | 22 µs | 0 | 0 |
| `gfx` FillPathLinear | 14.5 µs | 10,896 | 15 |
| `gfx` FillPathCircle | 2.5 µs | 2,872 | 11 |
| `gfx` BlendMaskGlyph | 1.9 µs | 0 | 0 |
| `geom` HitTest1000 | 986 ns | 0 | 0 |
| `anim` ValueGetMoving | 14 ns | 0 | 0 |
| Machine | Apple M1 Pro, Go 1.27.3, 2400×1600 @2x, `nix run .#bench` | | |
