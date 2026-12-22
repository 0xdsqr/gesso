# Performance

gesso draws every pixel on the CPU. There is no GPU pipeline to hide work in, so CPU time is the measure that matters: what a frame costs, what an untouched window costs, and what it costs to get to the first frame. The design follows from that:

- **Nothing changes, nothing is drawn.** An idle window does no work, without timers or polling.
- **Repaint only what changed.** The tree is rebuilt every frame, but each node's fingerprint (`ui/damage.go`) is compared with the last frame's, and only the regions that differ are repainted.
- **No allocation in the hot path.** Nodes come from per-frame arenas, and the rasterizer, glyph cache and image cache allocate nothing once warm.
- **Hand over only what changed.** Frames go to the window server in shared memory, and only damaged pixels are copied there.

This page measures all of these. The numbers are single-core CPU time on the machine listed under [Machine](#machine).

## Running them

```sh
nix run .#bench                      # every package benchmark, 6 runs each, compared with bench/baseline.txt
nix run .#bench -- --save            # record a new bench/baseline.txt
nix run .#launchbench                # launch: wall time, CPU time, peak RSS, Go heap and binary size of hello, rows and gallery
nix run .#idlebench                  # idle: CPU an untouched window uses over 10 s
IDLE=30s nix run .#idlebench         # a longer idle window
LAUNCH_BIN=/path/to/app nix run .#launchbench   # one app (it must support -probe-launch and -probe-idle)
```

To run only the per-frame interaction benchmarks:

```sh
nix develop -c go test -run='^$' -benchmem -count=6 \
  -bench='Virtual|Board|Hover|Typing|TextArea|Slider|Animate|Progress|Resize|Unchanged|Form|Menu|Dialog|Nodes' ./ui ./widget
```

Compare a change with the recorded baseline using `benchstat bench/baseline.txt new.txt`. `nix build .#benchstat` provides it. `launchbench -h` lists its options, including `-n` (launches per app), `-budget` (fail if the p90 wall time is over this) and `-idle`.

The example apps accept two flags that `launchbench` uses, and you can also pass them yourself:

| Flag | What the app does |
| --- | --- |
| `-probe-launch` | Prints launch marks, CPU time and memory as one JSON line after the first frame, then quits. |
| `-probe-idle 10s` | Waits 1 s after the first frame for things to settle, leaves the window untouched for the given time, prints the CPU time, draw count and memory as JSON, then quits. |

Your own app can support them through `perf.ProbeFlags` (or a `perf.Probe` filled in from its own flags). See the [perf package](../perf).

## How to read the tables

- **Frame budget.** A 120 Hz display gives one frame 8.33 ms, and a 60 Hz display gives 16.7 ms. The *120 Hz* and *60 Hz* columns show how much of that budget one frame of gesso's own work uses.
- **Repainted.** The share of the 2400×1600 canvas a frame repainted, from `Canvas.Damage`: the bounding box of the regions that changed.
- **Mpx/s.** Millions of device pixels written per second at 2x scale.
- **B/op and allocs/op.** Go heap allocated per operation.

## Launch

Stripped binaries (`-s -w`, as `nix build` makes them). 20 launches per app, median with p90 in brackets. CPU time is user plus system time for the whole process, across all threads. The app reads it with `getrusage` at the first frame, and `launchbench` reads it again from the exited child.

| App | Binary | Wall to first frame | CPU to first frame | CPU, whole run | Peak RSS | Go heap at first frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `hello` | 3.3 MB | 198 ms (204) | 138 ms (140) | 140 ms (143) | 99 MB | 5.4 MB |
| `rows` (1,000 rows) | 3.3 MB | 201 ms (210) | 141 ms (143) | 145 ms (149) | 108 MB | 11.0 MB |
| `gallery` | 3.7 MB | 210 ms (215) | 149 ms (150) | 152 ms (154) | 118 MB (130) | 14.8 MB |

The `hello` launch breaks down like this (median ms from process start):

| Mark | ms | What happened |
| --- | ---: | --- |
| `main` | 5.1 | Go runtime started and `main` ran |
| `font` | 5.2 | System UI font loaded |
| `platform:frameworks` | 9.0 | AppKit and Core Graphics loaded |
| `platform:launched` | 85 | `NSApplication` finished launching. Most of the wall time is spent here, inside AppKit. |
| `platform:window` | 138 | Window created |
| `first-draw` | 144 | gesso finished drawing the first frame (about 6 ms after the window existed) |
| `first-frame` | 198 | Core Animation put the frame on screen |

Peak RSS is mostly AppKit, Core Animation and shared system framework pages (`ru_maxrss` counts those). The Go heap column is the memory gesso and the app hold.

## Idle

The window is left untouched for 10 s after a 1 s settle, and CPU is measured with `getrusage` inside the app, so AppKit's own work is included. Each row is the median of 5 runs.

| App | CPU over 10 s | Share of one core | Draws | Peak RSS | Go heap |
| --- | ---: | ---: | ---: | ---: | ---: |
| `hello` | 3.1 ms | 0.03% | 0 | 117 MB | 14.4 MB |
| `rows` | 3.8 ms | 0.04% | 0 | 124 MB | 16.2 MB |
| `gallery` | 1,430 ms | 14% | 1,200 | 165 MB | 33.5 MB |

`hello` and `rows` do essentially nothing while idle. The `gallery` is not idle: its *Syncing* switch starts on, so an indeterminate progress bar animates on every display refresh, and that is what its row measures. That is 1.2 ms of CPU a frame for everything: drawing, presenting and AppKit. Before frames went through shared memory, Core Animation copied and colour-converted the whole window each time, and the same animation used 99% of a core and still managed only 94 of the 120 frames a second. See [Presenting](#presenting).

## Presenting

A drawn frame still has to reach the screen. Gesso keeps its own canvas and shows frames from up to three `IOSurface` buffers, memory shared with the window server, which reads them on the GPU and matches colours to the display as it does. Each buffer remembers what has changed since it was last on screen, and only that is copied to it.

| Work per frame, 1960×1640 window | Time | Allocs |
| --- | ---: | ---: |
| Hand over a small change (400×12 pixels) | 1.27 µs | 0 |
| Hand over a whole frame | 508 µs | 0 |
| Of which reordering RGBA to BGRA, with NEON | 409 µs (31 GB/s) | 0 |

These are `platform` BenchmarkPresent and BenchmarkToBGRA. They cover gesso's side; what Core Animation then spends on a commit is in the idle table.

Calls to macOS go through gesso's own bridge, `objc`, and allocate nothing:

| Call | Time |
| --- | ---: |
| A C function | 34 ns |
| An Objective-C message returning a float | 41 ns |
| An Objective-C message returning a rectangle | 57 ns |
| A C function taking and returning structs, with `objc.Call` | 77 ns |
| Objective-C calling a Go function | 88 ns |

## Interaction frames

Each row is one frame: handle the input, rebuild the tree, lay it out, find what changed, and paint it. The canvas is 2400×1600 at 2x (a 1200×800 pt Retina window) unless noted. These are headless Go benchmarks, so presentation (above) is not included.

| Interaction | Benchmark | Time/frame | 120 Hz | 60 Hz | Repainted | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scroll a 100,000-row virtual list | `ui` VirtualScroll100000 | 501 µs | 6.0% | 3.0% | 72.9% | 176 | 15 |
| Hover move in the 100,000-row list | `ui` HoverRedrawVirtual100000 | 80.6 µs | 0.97% | 0.48% | 11.0% | 114 | 15 |
| Hover move in a 1,000-row plain list | `ui` HoverRedrawList1000 | 491 µs | 5.9% | 2.9% | 11.0% | 16,042 | 1,900 |
| Hover move in a 120-widget form | `widget` FormHover | 54.0 µs | 0.65% | 0.32% | 0.41% | 13,264 | 483 |
| Type a key in a form's text field | `widget` Typing | 63.3 µs | 0.76% | 0.38% | 2.4% | 13,274 | 485 |
| Type a key in a 19,000-character text area | `widget` TextAreaType | 530 µs | 6.4% | 3.2% | 0.023% | 41,262 | 9 |
| Drag a slider (20 sliders share the value) | `widget` SliderDrag | 341 µs | 4.1% | 2.0% | 14.0% | 13,326 | 483 |
| Animation frame (a bar easing in the list header) | `ui` AnimateFrame100000 | 9.25 µs | 0.11% | 0.056% | 0.19% | 121 | 16 |
| Indeterminate progress, 10 bars (1600×1200 canvas) | `widget` ProgressFrame | 139 µs | 1.7% | 0.83% | 52.6% | 817 | 30 |
| Window resize, 100,000-row list | `ui` ResizeVirtual100000 | 619 µs | 7.4% | 3.7% | 100% | 183 | 15 |
| Window resize, 120-widget form | `widget` FormResize | 1.90 ms | 22.8% | 11.4% | 100% | 13,638 | 483 |
| Pan a board of 24 tiles, each with a 100-row list | `ui` BoardPan | 1.77 ms | 21.2% | 10.6% | 94.7% | 4,858 | 387 |
| Zoom that board | `ui` BoardZoom | 2.28 ms | 27.4% | 13.7% | 86.4% | 26,232 | 652 |
| Nothing changed, 100,000-row list | `ui` UnchangedFrame100000 | 5.87 µs | 0.07% | 0.035% | 0% | 104 | 15 |
| Nothing changed, 120-widget form | `widget` FormIdle | 38.1 µs | 0.46% | 0.23% | 0% | 13,261 | 483 |
| Full repaint, 100,000-row list | `ui` VirtualFrame100000 | 701 µs | 8.4% | 4.2% | 100% | 194 | 15 |
| Full repaint, 1,000-row plain list | `ui` FrameList1000 | 1.06 ms | 12.7% | 6.3% | 100% | 17,148 | 1,900 |
| Full repaint, 120-widget form | `widget` FormFrame | 1.86 ms | 22.3% | 11.2% | 100% | 13,638 | 483 |
| Full repaint, form with an open menu | `widget` MenuOpenFrame | 1.89 ms | 22.7% | 11.3% | 100% | 13,830 | 495 |
| Full repaint, form under a modal dialog | `widget` DialogFrame | 2.72 ms | 32.6% | 16.3% | 100% | 14,061 | 487 |
| Full repaint, 40 wrapped paragraphs | `ui` FrameWrappedText | 1.21 ms | 14.5% | 7.3% | 100% | 110 | 0 |
| Full repaint, a 19,000-character text area | `widget` TextAreaFrame | 1.21 ms | 14.5% | 7.3% | 100% | 275 | 5 |

### What partial repaint saves

The same scenes, repainting everything, only what changed, and nothing:

| Scene | Full repaint | Partial repaint | Saving | Nothing changed |
| --- | ---: | ---: | ---: | ---: |
| 100,000-row list, hover moves one row to the next | 701 µs, 100% | 80.6 µs, 11% | 8.7× | 5.9 µs, 0% |
| 100,000-row list, header animation | 701 µs, 100% | 9.3 µs, 0.19% | 76× | 5.9 µs, 0% |
| 120-widget form, hover moves between buttons | 1.86 ms, 100% | 54.0 µs, 0.41% | 34× | 38.1 µs, 0% |
| 120-widget form, typing in its text field | 1.86 ms, 100% | 63.3 µs, 2.4% | 29× | 38.1 µs, 0% |

The *nothing changed* column is the floor a frame costs: rebuilding, laying out and fingerprinting the tree. It is what remains of a partial repaint once the damaged area is small.

## Raster throughput

Single core, 2x scale, into a 2400×1600 canvas. Throughput counts device pixels covered (glyphs for text).

| Operation | Benchmark | Pixels/op | Time/op | Throughput |
| --- | --- | ---: | ---: | ---: |
| Clear the window | `gfx` ClearRetinaWindow | 3,840,000 | 323 µs | 11,904 Mpx/s |
| Opaque rectangle, whole window | `gfx` FillRectOpaqueRetinaWindow | 3,840,000 | 313 µs | 12,254 Mpx/s |
| Opaque rounded panel, 1944×1568 | `gfx` FillRoundRectPanel | 3,048,192 | 275 µs | 11,088 Mpx/s |
| Opaque row, 760×104 | `gfx` FillRectRow | 79,040 | 8.20 µs | 9,634 Mpx/s |
| Rounded button, 240×64 | `gfx` FillRoundRectButton | 15,360 | 4.54 µs | 3,386 Mpx/s |
| Translucent scrim, whole window (40% black) | `gfx` FillScrimRetinaWindow | 3,840,000 | 667 µs | 5,753 Mpx/s |
| Soft shadow, 24 pt blur | `gfx` FillShadowMenu | 296,704 | 143 µs | 2,070 Mpx/s |
| Soft shadow around an opaque panel | `gfx` FillShadowMenuHole | 48,768 | 58.9 µs | 829 Mpx/s |
| Glyph mask blend, one glyph | `gfx` BlendMaskGlyph | 468 | 390 ns | 1,202 Mpx/s |
| Glyph mask blend, a line of 60 | `gfx` BlendMaskLine | 28,080 | 23.5 µs | 2.55 Mglyphs/s (1,196 Mpx/s) |
| Text, warm cache, one short line | `text` DrawShortWarm | 35 glyphs | 5.72 µs | 6.11 Mglyphs/s |
| Text, warm cache, 14 list rows | `text` DrawListWarm | 812 glyphs | 120 µs | 6.77 Mglyphs/s |
| Text, warm cache, a wrapped paragraph | `text` DrawParagraphWarm | ~337 glyphs | 54.7 µs | 6.11 Mglyphs/s |
| Image blit, 192×192 premultiplied | `gfx` BlendImageIcon | 36,864 | 44.5 µs | 828 Mpx/s |
| Photo scaled 2400×1600 to 1200×800 (cached) | `gfx` DrawImagePhoto | 960,000 | 128 µs | 7,484 Mpx/s |
| Rounded avatar image, 96×96 | `gfx` DrawImageRounded | 9,216 | 10.3 µs | 897 Mpx/s |
| Bitmap 5120×2880 halved to 2560×1440 | `gfx` BitmapHalveFull | 3,686,400 | 1.79 ms | 2,058 Mpx/s |
| Bitmap 5120×2880 shrunk to 3000×1688 | `gfx` BitmapShrinkFull | 5,064,000 | 6.12 ms | 827 Mpx/s |
| 160×40 change to that bitmap | `gfx` BitmapShrinkSmall | 2,350 | 19.3 µs | 122 Mpx/s |
| Synthetic list frame (clear, panel, 13 rows of text) | `gfx` FrameList | 3,840,000 | 859 µs | 4,471 Mpx/s |

Opaque fills run near memory bandwidth. Blending costs more per pixel: a translucent fill about twice as much, and shadows, image blits and glyph masks 6–15 times. A modal scrim over the whole window takes 8% of a 120 Hz frame.

## Memory

| What | Bytes | Allocs | Benchmark or source |
| --- | ---: | ---: | --- |
| Framebuffer, per device pixel | 4 | | premultiplied RGBA |
| Framebuffer, 2400×1600 window | 15.4 MB | | |
| Framebuffer, `gallery`'s 980×820 pt window at 2x | 12.9 MB | | |
| Per frame, 100,000-row virtual list | 194 | 15 | `ui` VirtualFrame100000 |
| Per frame, 1,000-row plain list | 17,148 | 1,900 | `ui` FrameList1000 (key strings and closures the view builds) |
| Per frame, 120-widget form | 13,638 | 483 | `widget` FormFrame (widget closures and labels) |
| Building the 1,000-row list outside a frame, without the arena | 2,091,720 | 10,918 | `ui` BuildList1000 |
| Per node per frame, nothing changed | 0.13 | 0 | `ui` Nodes10000Unchanged (1,331 B/op over 10,001 nodes) |
| Per node, retained heap | 331 | | `ui` Nodes10000Unchanged (two arena generations plus fingerprints) |
| Per node, CPU when nothing changed | 44 ns | | `ui` Nodes10000Unchanged |
| Per node, CPU when repainted (small filled box) | 281 ns | | `ui` Nodes10000Repaint |
| Retained heap of a root over a 100,000-row list | 155,500 | | `ui` UnchangedFrame100000 (the row data itself not included) |
| Go heap at first frame | 5.4 / 11.0 / 14.8 MB | | `hello` / `rows` / `gallery`, from `launchbench` |

Comparing `BuildList1000` with `FrameList1000` shows what the node arena saves: the same 1,000-row tree costs 2.09 MB and 10,918 allocations when its nodes come from the heap, and 17.1 KB inside a frame. The allocations left in a frame belong to the view (`"row:"+strconv.Itoa(i)` keys, `OnClick` closures), not to gesso.

## Package micro-benchmarks

| Benchmark | Time/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `ui` BuildList1000 (build 1,000 rows, no arena) | 392 µs | 2,091,720 | 10,918 |
| `ui` LayoutList1000 (build and lay out) | 579 µs | 2,091,721 | 10,918 |
| `ui` ScrollList1000 (plain list, scroll and redraw) | 837 µs | 16,721 | 1,900 |
| `ui` FrameList100 | 643 µs | 936 | 100 |
| `ui` FocusTab1000 (Tab through 1,000 rows) | 55.2 µs | 1 | 0 |
| `ui` HoverList1000 (hit-test only, no redraw) | 21.1 µs | 0 | 0 |
| `ui` TextFieldType (editing model only) | 146 ns | 16 | 2 |
| `ui` Shortcut | 14.3 ns | 0 | 0 |
| `text` DrawShortCold (parse a font, then draw) | 220 µs | 46,592 | 108 |
| `text` ParseFont | 478 ns | 3,632 | 3 |
| `text` LoadClose (system font file) | 29.4 µs | 5,512 | 18 |
| `text` MeasureUncached (paragraph) | 2.20 µs | 0 | 0 |
| `text` MeasureShort (cached) | 8.15 ns | 0 | 0 |
| `text` WrapParagraph | 1.62 µs | 944 | 26 |
| `text` WrapPreLog (40-line log) | 52.3 µs | 4,464 | 8 |
| `text` WrapCached | 26.5 ns | 0 | 0 |
| `text` Truncate | 42.8 ns | 0 | 0 |
| `text` SystemUI (shared font) | 30.3 ns | 0 | 0 |
| `gfx` FillRoundRectRetinaWindow (clear and panel) | 598 µs | 0 | 0 |
| `gfx` StrokeRoundRectCard | 12.2 µs | 0 | 0 |
| `gfx` StrokePathIcon | 5.50 µs | 0 | 0 |
| `gfx` FillPathLinear (gradient icon) | 11.3 µs | 0 | 0 |
| `gfx` FillPathCircle | 1.69 µs | 0 | 0 |
| `gfx` ClippedFill | 108 µs | 0 | 0 |
| `gfx` ResamplePhoto (2400×1600 to 1200×800) | 3.26 ms | 3,842,050 | 1 |
| `gfx` ResampleIcon (256×256 to 96×96) | 288 µs | 122,336 | 18 |
| `svg` Parse | 8.02 µs | 9,120 | 86 |
| `svg` Rasterize | 10.9 µs | 18,344 | 57 |
| `svg` DrawCached | 499 ns | 0 | 0 |
| `svg` DrawToolbar | 19.8 µs | 0 | 0 |
| `geom` HitTest1000 | 949 ns | 0 | 0 |
| `geom` RectIntersect | 2.06 ns | 0 | 0 |
| `theme` For (build a theme) | 243 ns | 448 | 2 |
| `theme` WithAccent | 50.8 ns | 224 | 1 |
| `anim` ValueGetMoving | 13.6 ns | 0 | 0 |
| `anim` ValueSet | 21.5 ns | 0 | 0 |

## Machine

| | |
| --- | --- |
| CPU | Apple M1 Pro, 10 cores, 16 GB |
| OS | macOS 27.2.1 |
| Go | 1.27.3, `CGO_ENABLED=0` |
| Canvas | 2400×1600 at 2x unless noted |
| Load | In use (load average 7–9 on 10 cores, the runs of each benchmark mostly within 3% of each other) for the benchmarks. Lightly used (2–5), on battery, for the launch and idle tables, which were measured earlier, before text shaping. |
| Commands | `go test -run='^$' -bench=. -benchmem -count=6 ./...` (what `nix run .#bench` runs), `launchbench` and `launchbench -idle 10s` on `-s -w` builds |

CPU time (launch CPU, idle CPU, ns/op) is less affected by load than wall time, but it still rises when cores and caches are shared. Under load, run old and new code alternately and compare the pairs.

## What the numbers mean

- **Per-frame CPU is gesso's own work.** A partial-repaint frame of a hover, a keystroke or an animation costs 10–80 µs, which is 0.1–1% of a 120 Hz frame. Full repaints of a busy Retina window cost 0.7–2.7 ms (8–33%), so even one repainted whole every frame leaves most of the budget to the app.
- **Getting a frame to the screen is cheap too.** Handing over a partial frame takes about a microsecond, and a whole Retina window half a millisecond.
- **Idle means zero.** An untouched window draws nothing and uses about 3 ms of CPU in 10 s. Anything that animates (an indeterminate progress bar, a spinner) costs a partial frame per refresh for as long as it is on screen.
- **Blending is the expensive pixel.** Opaque fills reach about 10–12 Gpx/s and translucent ones 6. Shadows, image blits and text reach 0.8–2 Gpx/s, so the area they cover sets the cost of full repaints.
