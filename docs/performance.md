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
  -bench='Virtual|Hover|Typing|TextArea|Slider|Animate|Progress|Resize|Unchanged|Form|Menu|Dialog|Nodes' ./ui ./widget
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
| Hand over a small change (400×12 pixels) | 1.2 µs | 0 |
| Hand over a whole frame | 473 µs | 0 |
| Of which reordering RGBA to BGRA, with NEON | 338 µs (38 GB/s) | 0 |

These are `platform` BenchmarkPresent and BenchmarkToBGRA. They cover gesso's side; what Core Animation then spends on a commit is in the idle table.

Calls to macOS go through gesso's own bridge, `internal/objc`, and allocate nothing:

| Call | Time |
| --- | ---: |
| A C function | 31 ns |
| An Objective-C message returning a float | 38 ns |
| An Objective-C message returning a rectangle | 55 ns |
| Objective-C calling a Go function | 82 ns |

## Interaction frames

Each row is one frame: handle the input, rebuild the tree, lay it out, find what changed, and paint it. The canvas is 2400×1600 at 2x (a 1200×800 pt Retina window) unless noted. These are headless Go benchmarks, so presentation (above) is not included.

| Interaction | Benchmark | Time/frame | 120 Hz | 60 Hz | Repainted | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scroll a 100,000-row virtual list | `ui` VirtualScroll100000 | 923 µs | 11.1% | 5.5% | 73% | 215 | 15 |
| Hover move in the 100,000-row list | `ui` HoverRedrawVirtual100000 | 191 µs | 2.3% | 1.1% | 11% | 126 | 15 |
| Hover move in a 1,000-row plain list | `ui` HoverRedrawList1000 | 540 µs | 6.5% | 3.2% | 11% | 16,026 | 1,900 |
| Hover move in a 120-widget form | `widget` FormHover | 58.2 µs | 0.70% | 0.35% | 0.41% | 13,264 | 483 |
| Type a key in a form's text field | `widget` Typing | 85.4 µs | 1.0% | 0.51% | 2.4% | 13,291 | 487 |
| Type a key in a 19,000-character text area | `widget` TextAreaType | 2.12 ms | 25.5% | 12.7% | 47% | 41,236 | 8 |
| Drag a slider (20 sliders share the value) | `widget` SliderDrag | 440 µs | 5.3% | 2.6% | 14% | 13,335 | 483 |
| Animation frame (a bar easing in the list header) | `ui` AnimateFrame100000 | 15.8 µs | 0.19% | 0.095% | 0.19% | 121 | 16 |
| Indeterminate progress, 10 bars (1600×1200 canvas) | `widget` ProgressFrame | 448 µs | 5.4% | 2.7% | 53% | 847 | 30 |
| Window resize, 100,000-row list | `ui` ResizeVirtual100000 | 1.08 ms | 12.9% | 6.5% | 100% | 229 | 15 |
| Window resize, 120-widget form | `widget` FormResize | 2.68 ms | 32.1% | 16.1% | 100% | 13,744 | 483 |
| Nothing changed, 100,000-row list | `ui` UnchangedFrame100000 | 5.65 µs | 0.068% | 0.034% | 0% | 104 | 15 |
| Nothing changed, 120-widget form | `widget` FormIdle | 33.7 µs | 0.40% | 0.20% | 0% | 13,259 | 483 |
| Full repaint, 100,000-row list | `ui` VirtualFrame100000 | 1.08 ms | 13.0% | 6.5% | 100% | 230 | 15 |
| Full repaint, 1,000-row plain list | `ui` FrameList1000 | 1.38 ms | 16.5% | 8.3% | 100% | 17,361 | 1,900 |
| Full repaint, 120-widget form | `widget` FormFrame | 2.69 ms | 32.2% | 16.1% | 100% | 13,749 | 483 |
| Full repaint, form with an open menu | `widget` MenuOpenFrame | 3.02 ms | 36.2% | 18.1% | 100% | 14,254 | 493 |
| Full repaint, form under a modal dialog | `widget` DialogFrame | 6.95 ms | 83.4% | 41.7% | 100% | 14,771 | 486 |
| Full repaint, 40 wrapped paragraphs | `ui` FrameWrappedText | 2.32 ms | 27.9% | 13.9% | 100% | 194 | 0 |
| Full repaint, a 19,000-character text area | `widget` TextAreaFrame | 1.99 ms | 23.9% | 12.0% | 100% | 208 | 4 |

### What partial repaint saves

The same scenes, repainting everything, only what changed, and nothing:

| Scene | Full repaint | Partial repaint | Saving | Nothing changed |
| --- | ---: | ---: | ---: | ---: |
| 100,000-row list, hover moves one row to the next | 1.08 ms, 100% | 191 µs, 11% | 5.7× | 5.7 µs, 0% |
| 100,000-row list, header animation | 1.08 ms, 100% | 15.8 µs, 0.19% | 68× | 5.7 µs, 0% |
| 120-widget form, hover moves between buttons | 2.69 ms, 100% | 58.2 µs, 0.41% | 46× | 33.7 µs, 0% |
| 120-widget form, typing in its text field | 2.69 ms, 100% | 85.4 µs, 2.4% | 31× | 33.7 µs, 0% |

The *nothing changed* column is the floor a frame costs: rebuilding, laying out and fingerprinting the tree. It is what remains of a partial repaint once the damaged area is small.

## Raster throughput

Single core, 2x scale, into a 2400×1600 canvas. Throughput counts device pixels covered (glyphs for text).

| Operation | Benchmark | Pixels/op | Time/op | Throughput |
| --- | --- | ---: | ---: | ---: |
| Clear the window | `gfx` ClearRetinaWindow | 3,840,000 | 320 µs | 12,012 Mpx/s |
| Opaque rectangle, whole window | `gfx` FillRectOpaqueRetinaWindow | 3,840,000 | 414 µs | 9,282 Mpx/s |
| Opaque rounded panel, 1944×1568 | `gfx` FillRoundRectPanel | 3,048,192 | 432 µs | 7,068 Mpx/s |
| Opaque row, 760×104 | `gfx` FillRectRow | 79,040 | 19.0 µs | 4,168 Mpx/s |
| Rounded button, 240×64 | `gfx` FillRoundRectButton | 15,360 | 6.93 µs | 2,216 Mpx/s |
| Translucent scrim, whole window (40% black) | `gfx` FillScrimRetinaWindow | 3,840,000 | 3.38 ms | 1,135 Mpx/s |
| Soft shadow, 24 pt blur | `gfx` FillShadowMenu | 296,704 | 923 µs | 322 Mpx/s |
| Soft shadow around an opaque panel | `gfx` FillShadowMenuHole | 48,768 | 402 µs | 121 Mpx/s |
| Glyph mask blend, one glyph | `gfx` BlendMaskGlyph | 468 | 834 ns | 561 Mpx/s |
| Glyph mask blend, a line of 60 | `gfx` BlendMaskLine | 28,080 | 50.0 µs | 1.20 Mglyphs/s (561 Mpx/s) |
| Text, warm cache, one short line | `text` DrawShortWarm | 35 glyphs | 9.53 µs | 3.67 Mglyphs/s |
| Text, warm cache, 14 list rows | `text` DrawListWarm | 812 glyphs | 193 µs | 4.21 Mglyphs/s |
| Text, warm cache, a wrapped paragraph | `text` DrawParagraphWarm | ~337 glyphs | 91.8 µs | 3.64 Mglyphs/s |
| Image blit, 192×192 premultiplied | `gfx` BlendImageIcon | 36,864 | 133 µs | 278 Mpx/s |
| Photo scaled 2400×1600 to 1200×800 (cached) | `gfx` DrawImagePhoto | 960,000 | 121 µs | 7,960 Mpx/s |
| Rounded avatar image, 96×96 | `gfx` DrawImageRounded | 9,216 | 10.2 µs | 904 Mpx/s |
| Bitmap 5120×2880 halved to 2560×1440 | `gfx` BitmapHalveFull | 3,686,400 | 2.1 ms | 1,750 Mpx/s |
| Bitmap 5120×2880 shrunk to 3000×1688 | `gfx` BitmapShrinkFull | 5,064,000 | 7.7 ms | 660 Mpx/s |
| 160×40 change to that bitmap | `gfx` BitmapShrinkSmall | 2,350 | 20 µs | 118 Mpx/s |
| Synthetic list frame (clear, panel, 13 rows of text) | `gfx` FrameList | 3,840,000 | 1.15 ms | 3,345 Mpx/s |

Opaque fills run near memory bandwidth. Anything that blends is 10–40 times slower per pixel: translucent fills, shadows, image blits, and glyph masks. A modal scrim over the whole window alone takes 41% of a 120 Hz frame, which is most of why `DialogFrame` is the slowest full frame.

## Memory

| What | Bytes | Allocs | Benchmark or source |
| --- | ---: | ---: | --- |
| Framebuffer, per device pixel | 4 | | premultiplied RGBA |
| Framebuffer, 2400×1600 window | 15.4 MB | | |
| Framebuffer, `gallery`'s 980×820 pt window at 2x | 12.9 MB | | |
| Per frame, 100,000-row virtual list | 230 | 15 | `ui` VirtualFrame100000 |
| Per frame, 1,000-row plain list | 17,361 | 1,900 | `ui` FrameList1000 (key strings and closures the view builds) |
| Per frame, 120-widget form | 13,749 | 483 | `widget` FormFrame (widget closures and labels) |
| Building the 1,000-row list outside a frame, without the arena | 1,755,432 | 10,918 | `ui` BuildList1000 |
| Per node per frame, nothing changed | 0.09 | 0 | `ui` Nodes10000Unchanged (877 B/op over 10,001 nodes) |
| Per node, retained heap | 298 | | `ui` Nodes10000Unchanged (two arena generations plus fingerprints) |
| Per node, CPU when nothing changed | 32 ns | | `ui` Nodes10000Unchanged |
| Per node, CPU when repainted (small filled box) | 663 ns | | `ui` Nodes10000Repaint |
| Retained heap of a root over a 100,000-row list | 138,968 | | `ui` UnchangedFrame100000 (the row data itself not included) |
| Go heap at first frame | 5.4 / 11.0 / 14.8 MB | | `hello` / `rows` / `gallery`, from `launchbench` |

Comparing `BuildList1000` with `FrameList1000` shows what the node arena saves: the same 1,000-row tree costs 1.76 MB and 10,918 allocations when its nodes come from the heap, and 17.4 KB inside a frame. The allocations left in a frame belong to the view (`"row:"+strconv.Itoa(i)` keys, `OnClick` closures), not to gesso.

## Package micro-benchmarks

| Benchmark | Time/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `ui` BuildList1000 (build 1,000 rows, no arena) | 369 µs | 1,755,432 | 10,918 |
| `ui` LayoutList1000 (build and lay out) | 523 µs | 1,755,432 | 10,918 |
| `ui` ScrollList1000 (plain list, scroll and redraw) | 1.23 ms | 17,143 | 1,900 |
| `ui` FrameList100 | 1.11 ms | 1,016 | 100 |
| `ui` FocusTab1000 (Tab through 1,000 rows) | 40.0 µs | 1 | 0 |
| `ui` HoverList1000 (hit-test only, no redraw) | 19.7 µs | 0 | 0 |
| `ui` TextFieldType (editing model only) | 137 ns | 16 | 2 |
| `ui` Shortcut | 9.91 ns | 0 | 0 |
| `text` DrawShortCold (parse a font, then draw) | 107 µs | 41,984 | 95 |
| `text` ParseFont | 155 ns | 448 | 3 |
| `text` LoadClose (system font file) | 20.8 µs | 2,328 | 18 |
| `text` MeasureUncached (paragraph) | 2.10 µs | 0 | 0 |
| `text` MeasureShort (cached) | 7.77 ns | 0 | 0 |
| `text` WrapParagraph | 1.42 µs | 944 | 26 |
| `text` WrapPreLog (40-line log) | 41.7 µs | 4,464 | 8 |
| `text` WrapCached | 25.1 ns | 0 | 0 |
| `text` Truncate | 40.1 ns | 0 | 0 |
| `text` SystemUI (shared font) | 28.4 ns | 0 | 0 |
| `gfx` FillRoundRectRetinaWindow (clear and panel) | 687 µs | 0 | 0 |
| `gfx` StrokeRoundRectCard | 69.9 µs | 0 | 0 |
| `gfx` StrokePathIcon | 5.71 µs | 0 | 0 |
| `gfx` FillPathLinear (gradient icon) | 9.66 µs | 0 | 0 |
| `gfx` FillPathCircle | 1.75 µs | 0 | 0 |
| `gfx` ClippedFill | 135 µs | 0 | 0 |
| `gfx` ResamplePhoto (2400×1600 to 1200×800) | 3.25 ms | 3,842,049 | 1 |
| `gfx` ResampleIcon (256×256 to 96×96) | 269 µs | 122,336 | 18 |
| `svg` Parse | 6.68 µs | 6,640 | 82 |
| `svg` Rasterize | 10.1 µs | 18,264 | 57 |
| `svg` DrawCached | 1.12 µs | 0 | 0 |
| `svg` DrawToolbar | 45.0 µs | 0 | 0 |
| `geom` HitTest1000 | 943 ns | 0 | 0 |
| `geom` RectIntersect | 2.02 ns | 0 | 0 |
| `theme` For (build a theme) | 228 ns | 448 | 2 |
| `theme` WithAccent | 45.2 ns | 224 | 1 |
| `anim` ValueGetMoving | 13.1 ns | 0 | 0 |
| `anim` ValueSet | 20.7 ns | 0 | 0 |

## Machine

| | |
| --- | --- |
| CPU | Apple M1 Pro, 10 cores, 16 GB |
| OS | macOS 27.2.1 |
| Go | 1.27.3, `CGO_ENABLED=0` |
| Canvas | 2400×1600 at 2x unless noted |
| Load | Quiet (load average 1–3) for the benchmarks. Lightly used (2–5), on battery, for the launch and idle tables. |
| Commands | `go test -run='^$' -bench=. -benchmem -count=6 ./...` (what `nix run .#bench` runs), `launchbench` and `launchbench -idle 10s` on `-s -w` builds |

CPU time (launch CPU, idle CPU, ns/op) is less affected by load than wall time, but it still rises when cores and caches are shared. Under load, run old and new code alternately and compare the pairs.

## What the numbers mean

- **Per-frame CPU is gesso's own work.** A partial-repaint frame of a hover, a keystroke or an animation costs 15–200 µs, which is 0.2–2.5% of a 120 Hz frame. Full repaints of a busy Retina window cost 1–3 ms (15–35%), and only modal overlays with large blended areas get close to the budget.
- **Getting a frame to the screen is cheap too.** Handing over a partial frame takes about a microsecond, and a whole Retina window half a millisecond.
- **Idle means zero.** An untouched window draws nothing and uses about 3 ms of CPU in 10 s. Anything that animates (an indeterminate progress bar, a spinner) costs a partial frame per refresh for as long as it is on screen.
- **Blending is the expensive pixel.** Opaque fills reach about 9–11 Gpx/s. Translucent fills, shadows and image blits reach 0.1–1 Gpx/s, so the area they cover sets the cost of full repaints.
