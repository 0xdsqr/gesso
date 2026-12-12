# Performance

gesso draws every pixel on the CPU. There is no GPU pipeline to hide work in, so CPU time is the measure that matters: what a frame costs, what an untouched window costs, and what it costs to get to the first frame. The design follows from that:

- **Nothing changes, nothing is drawn.** An idle window does no work, without timers or polling.
- **Repaint only what changed.** The tree is rebuilt every frame, but each node's fingerprint (`ui/damage.go`) is compared with the last frame's, and only the regions that differ are repainted.
- **No allocation in the hot path.** Nodes come from per-frame arenas, and the rasterizer, glyph cache and image cache allocate nothing once warm.

This page measures all three. The numbers are single-core CPU time on the machine listed under [Machine](#machine).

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
- **†** marks a benchmark whose six runs spread more than 20% around the median. These were taken while the machine was busy; see [Machine](#machine).

## Launch

Stripped binaries (`-s -w`, as `nix build` makes them). 20 launches per app, median with p90 in brackets. CPU time is user plus system time for the whole process, across all threads. The app reads it with `getrusage` at the first frame, and `launchbench` reads it again from the exited child.

| App | Binary | Wall to first frame | CPU to first frame | CPU, whole run | Peak RSS | Go heap at first frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `hello` | 4.1 MB | 221 ms (357) † | 151 ms (165) | 155 ms (169) | 108 MB | 5.8 MB |
| `rows` (1,000 rows) | 4.1 MB | 252 ms (293) † | 156 ms (174) | 164 ms (186) | 118 MB | 8.4 MB |
| `gallery` | 4.5 MB | 242 ms (250) † | 172 ms (183) | 176 ms (186) | 144 MB (168) | 15.2 MB |

All three wall times are inflated by load. On a quiet machine the same apps reached their first frame in about 117 ms (`hello`, `rows`) and 130 ms (`gallery`).

The `hello` launch breaks down like this (median ms from process start, loaded machine):

| Mark | ms | What happened |
| --- | ---: | --- |
| `main` | 5.3 | Go runtime started and `main` ran |
| `font` | 5.5 | System UI font loaded |
| `platform:frameworks` | 9.2 | AppKit and Core Graphics loaded with purego |
| `platform:launched` | 111 | `NSApplication` finished launching. Most of the wall time is spent here, inside AppKit. |
| `platform:window` | 167 | Window created |
| `first-draw` | 173 | gesso finished drawing the first frame (about 6 ms after the window existed) |
| `first-frame` | 221 | Core Animation put the frame on screen |

Peak RSS is mostly AppKit, Core Animation and shared system framework pages (`ru_maxrss` counts those). The Go heap column is the memory gesso and the app hold.

## Idle

The window is left untouched for 10 s after a 1 s settle, and CPU is measured with `getrusage` inside the app, so AppKit's own work is included. Each row is the median of 3 runs.

| App | CPU over 10 s | Share of one core | Draws | Peak RSS | Go heap |
| --- | ---: | ---: | ---: | ---: | ---: |
| `hello` | 1.1 ms | 0.01% | 0 | 172 MB | 22.5 MB |
| `rows` | 0.9 ms | 0.01% | 0 | 150 MB | 16.2 MB |
| `gallery` | 9,913 ms | 99% | 886 | 233 MB | 36.1 MB |

`hello` and `rows` do essentially nothing while idle. The `gallery` is not idle: its *Syncing* switch starts on, so an indeterminate progress bar animates on every display refresh. Each presented frame costs about **11.2 ms of CPU**. gesso's part of such a frame is tens of microseconds (see *Animation frame* below). Sampling the process shows about 80% of main-thread time in Core Animation, which copies the whole 1960×1640 frame (`CFDataCreate`) and colour-converts it from sRGB to the display's colour space (`CA::Render::copy_image` → vImage) on every present, whatever the damage. Presentation, not drawing, is the largest per-frame CPU cost in a real window today.

## Interaction frames

Each row is one frame: handle the input, rebuild the tree, lay it out, find what changed, and paint it. The canvas is 2400×1600 at 2x (a 1200×800 pt Retina window) unless noted. These are headless Go benchmarks, so presentation (above) is not included.

| Interaction | Benchmark | Time/frame | 120 Hz | 60 Hz | Repainted | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scroll a 100,000-row virtual list | `ui` VirtualScroll100000 | 980 µs | 11.8% | 5.9% | 72% | 220 | 15 |
| Hover move in the 100,000-row list | `ui` HoverRedrawVirtual100000 | 203 µs | 2.4% | 1.2% | 11% | 127 | 15 |
| Hover move in a 1,000-row plain list | `ui` HoverRedrawList1000 | 577 µs † | 6.9% | 3.5% | 11% | 16,068 | 1,900 |
| Hover move in a 120-widget form | `widget` FormHover | 62.4 µs | 0.75% | 0.37% | 0.42% | 13,264 | 483 |
| Type a key in a form's text field | `widget` Typing | 90.2 µs † | 1.1% | 0.54% | 2.4% | 13,291 | 487 |
| Type a key in a 19,000-character text area | `widget` TextAreaType | 2.97 ms † | 35.6% | 17.8% | 47% | 41,249 | 8 |
| Drag a slider (20 sliders share the value) | `widget` SliderDrag | 483 µs | 5.8% | 2.9% | 14% | 13,344 | 483 |
| Animation frame (a bar easing in the list header) | `ui` AnimateFrame100000 | 18.7 µs † | 0.22% | 0.11% | 0.19% | 122 | 16 |
| Indeterminate progress, 10 bars (1600×1200 canvas) | `widget` ProgressFrame | 472 µs | 5.7% | 2.8% | 53% | 852 | 30 |
| Window resize, 100,000-row list | `ui` ResizeVirtual100000 | 1.17 ms | 14.0% | 7.0% | 100% | 240 | 15 |
| Window resize, 120-widget form | `widget` FormResize | 3.22 ms † | 38.6% | 19.3% | 100% | 13,839 | 483 |
| Nothing changed, 100,000-row list | `ui` UnchangedFrame100000 | 5.8 µs † | 0.07% | 0.03% | 0% | 104 | 15 |
| Nothing changed, 120-widget form | `widget` FormIdle | 37.2 µs | 0.45% | 0.22% | 0% | 13,260 | 483 |
| Full repaint, 100,000-row list | `ui` VirtualFrame100000 | 1.17 ms | 14.1% | 7.0% | 100% | 239 | 15 |
| Full repaint, 1,000-row plain list | `ui` FrameList1000 | 1.46 ms | 17.5% | 8.8% | 100% | 17,498 | 1,900 |
| Full repaint, 120-widget form | `widget` FormFrame | 2.96 ms | 35.5% | 17.8% | 100% | 13,802 | 483 |
| Full repaint, form with an open menu | `widget` MenuOpenFrame | 4.67 ms † | 56.0% | 28.0% | 100% | 14,578 | 493 |
| Full repaint, form under a modal dialog | `widget` DialogFrame | 7.46 ms | 89.6% | 44.8% | 100% | 14,860 | 486 |
| Full repaint, 40 wrapped paragraphs | `ui` FrameWrappedText | 3.11 ms † | 37.4% | 18.7% | 100% | 224 | 0 |
| Full repaint, a 19,000-character text area | `widget` TextAreaFrame | 2.50 ms | 30.1% | 15.0% | 100% | 208 | 4 |

### What partial repaint saves

The same scenes, repainting everything, only what changed, and nothing:

| Scene | Full repaint | Partial repaint | Saving | Nothing changed |
| --- | ---: | ---: | ---: | ---: |
| 100,000-row list, hover moves one row to the next | 1.17 ms, 100% | 203 µs, 11% | 5.8× | 5.8 µs, 0% |
| 100,000-row list, header animation | 1.17 ms, 100% | 18.7 µs, 0.19% | 63× | 5.8 µs, 0% |
| 120-widget form, hover moves between buttons | 2.96 ms, 100% | 62.4 µs, 0.42% | 47× | 37.2 µs, 0% |
| 120-widget form, typing in its text field | 2.96 ms, 100% | 90.2 µs, 2.4% | 33× | 37.2 µs, 0% |

The *nothing changed* column is the floor a frame costs: rebuilding, laying out and fingerprinting the tree. It is what remains of a partial repaint once the damaged area is small.

## Raster throughput

Single core, 2x scale, into a 2400×1600 canvas. Throughput counts device pixels covered (glyphs for text).

| Operation | Benchmark | Pixels/op | Time/op | Throughput |
| --- | --- | ---: | ---: | ---: |
| Clear the window | `gfx` ClearRetinaWindow | 3,840,000 | 339 µs | 11,320 Mpx/s |
| Opaque rectangle, whole window | `gfx` FillRectOpaqueRetinaWindow | 3,840,000 | 422 µs | 9,107 Mpx/s |
| Opaque rounded panel, 1944×1568 | `gfx` FillRoundRectPanel | 3,048,192 | 363 µs | 8,407 Mpx/s |
| Opaque row, 760×104 | `gfx` FillRectRow | 79,040 | 19.2 µs | 4,122 Mpx/s |
| Rounded button, 240×64 | `gfx` FillRoundRectButton | 15,360 | 7.2 µs | 2,125 Mpx/s |
| Translucent scrim, whole window (40% black) | `gfx` FillScrimRetinaWindow | 3,840,000 | 3.59 ms † | 1,071 Mpx/s |
| Soft shadow, 24 pt blur | `gfx` FillShadowMenu | 296,704 | 974 µs | 305 Mpx/s |
| Soft shadow around an opaque panel | `gfx` FillShadowMenuHole | 48,768 | 431 µs | 113 Mpx/s |
| Glyph mask blend, one glyph | `gfx` BlendMaskGlyph | 468 | 870 ns | 538 Mpx/s |
| Glyph mask blend, a line of 60 | `gfx` BlendMaskLine | 28,080 | 52.4 µs | 1.15 Mglyphs/s (536 Mpx/s) |
| Text, warm cache, one short line | `text` DrawShortWarm | 35 glyphs | 12.0 µs † | 2.93 Mglyphs/s |
| Text, warm cache, 14 list rows | `text` DrawListWarm | 812 glyphs | 242 µs † | 3.36 Mglyphs/s |
| Text, warm cache, a wrapped paragraph | `text` DrawParagraphWarm | ~337 glyphs | 116 µs † | 2.87 Mglyphs/s |
| Image blit, 192×192 premultiplied | `gfx` BlendImageIcon | 36,864 | 139 µs | 265 Mpx/s |
| Photo scaled 2400×1600 to 1200×800 (cached) | `gfx` DrawImagePhoto | 960,000 | 348 µs † | 2,776 Mpx/s |
| Rounded avatar image, 96×96 | `gfx` DrawImageRounded | 9,216 | 17.1 µs † | 541 Mpx/s |
| Synthetic list frame (clear, panel, 13 rows of text) | `gfx` FrameList | 3,840,000 | 1.22 ms † | 3,138 Mpx/s |

Opaque fills run near memory bandwidth. Anything that blends is 10–40 times slower per pixel: translucent fills, shadows, image blits, and glyph masks. A modal scrim over the whole window alone takes 43% of a 120 Hz frame, which is most of why `DialogFrame` is the slowest full frame.

## Memory

| What | Bytes | Allocs | Benchmark or source |
| --- | ---: | ---: | --- |
| Framebuffer, per device pixel | 4 | | premultiplied RGBA |
| Framebuffer, 2400×1600 window | 15.4 MB | | |
| Framebuffer, `gallery`'s 980×820 pt window at 2x | 12.9 MB | | |
| Per frame, 100,000-row virtual list | 239 | 15 | `ui` VirtualFrame100000 |
| Per frame, 1,000-row plain list | 17,498 | 1,900 | `ui` FrameList1000 (key strings and closures the view builds) |
| Per frame, 120-widget form | 13,802 | 483 | `widget` FormFrame (widget closures and labels) |
| Building the 1,000-row list outside a frame, without the arena | 1,755,432 | 10,918 | `ui` BuildList1000 |
| Per node per frame, nothing changed | 0.09 | 0 | `ui` Nodes10000Unchanged (902 B/op over 10,001 nodes) |
| Per node, retained heap | 298 | | `ui` Nodes10000Unchanged (two arena generations plus fingerprints) |
| Per node, CPU when nothing changed | 33 ns | | `ui` Nodes10000Unchanged |
| Per node, CPU when repainted (small filled box) | 678 ns † | | `ui` Nodes10000Repaint |
| Retained heap of a root over a 100,000-row list | 138,600 | | `ui` UnchangedFrame100000 (the row data itself not included) |
| Go heap at first frame | 5.8 / 8.4 / 15.2 MB | | `hello` / `rows` / `gallery`, from `launchbench` |

Comparing `BuildList1000` with `FrameList1000` shows what the node arena saves: the same 1,000-row tree costs 1.76 MB and 10,918 allocations when its nodes come from the heap, and 17.5 KB inside a frame. The allocations left in a frame belong to the view (`"row:"+strconv.Itoa(i)` keys, `OnClick` closures), not to gesso.

## Package micro-benchmarks

| Benchmark | Time/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `ui` BuildList1000 (build 1,000 rows, no arena) | 412 µs | 1,755,432 | 10,918 |
| `ui` LayoutList1000 (build and lay out) | 576 µs | 1,755,432 | 10,918 |
| `ui` ScrollList1000 (plain list, scroll and redraw) | 1.31 ms † | 17,268 | 1,900 |
| `ui` FrameList100 | 1.18 ms | 1,037 | 100 |
| `ui` FocusTab1000 (Tab through 1,000 rows) | 41.7 µs | 1 | 0 |
| `ui` HoverList1000 (hit-test only, no redraw) | 22.5 µs † | 0 | 0 |
| `ui` TextFieldType (editing model only) | 144 ns | 16 | 2 |
| `ui` Shortcut | 9.6 ns | 0 | 0 |
| `text` DrawShortCold (parse a font, then draw) | 63.7 µs | 49,668 | 127 |
| `text` ParseFont | 2.3 µs | 6,444 | 10 |
| `text` LoadClose (system font file) | 45.4 µs † | 37,941 | 54 |
| `text` MeasureUncached (paragraph) | 2.3 µs † | 0 | 0 |
| `text` MeasureShort (cached) | 10.2 ns † | 0 | 0 |
| `text` WrapParagraph | 2.1 µs † | 1,840 | 27 |
| `text` WrapPreLog (40-line log) | 52.2 µs | 4,464 | 8 |
| `text` WrapCached | 25.9 ns | 0 | 0 |
| `text` Truncate | 41.8 ns | 0 | 0 |
| `text` SystemUI (shared font) | 30 ns † | 0 | 0 |
| `gfx` FillRoundRectRetinaWindow (clear and panel) | 718 µs | 0 | 0 |
| `gfx` StrokeRoundRectCard | 73.1 µs | 0 | 0 |
| `gfx` StrokePathIcon | 56.5 µs † | 0 | 0 |
| `gfx` FillPathLinear (gradient icon) | 13.6 µs † | 0 | 0 |
| `gfx` FillPathCircle | 2.4 µs † | 0 | 0 |
| `gfx` ClippedFill | 157 µs † | 0 | 0 |
| `gfx` ResamplePhoto (2400×1600 to 1200×800) | 3.52 ms † | 3,842,050 | 1 |
| `gfx` ResampleIcon (256×256 to 96×96) | 524 µs † | 122,336 | 18 |
| `svg` Parse | 7.1 µs † | 6,560 | 82 |
| `svg` Rasterize | 33.0 µs † | 13,280 | 29 |
| `svg` DrawCached | 1.1 µs † | 0 | 0 |
| `svg` DrawToolbar | 45.1 µs † | 0 | 0 |
| `geom` HitTest1000 | 992 ns | 0 | 0 |
| `geom` RectIntersect | 2.2 ns | 0 | 0 |
| `theme` For (build a theme) | 244 ns | 448 | 2 |
| `theme` WithAccent | 50.6 ns | 224 | 1 |
| `anim` ValueGetMoving | 13.7 ns | 0 | 0 |
| `anim` ValueSet | 20.8 ns | 0 | 0 |

## Machine

| | |
| --- | --- |
| CPU | Apple M1 Pro, 10 cores, 16 GB |
| OS | macOS 27.2.1 |
| Go | 1.27.3, `CGO_ENABLED=0` |
| Canvas | 2400×1600 at 2x unless noted |
| Load | **Busy.** Other jobs were running tests: the load average was 10–40 (on 10 cores) during the package benchmarks and 10–22 during launch and idle. |
| Commands | `go test -run='^$' -bench=. -benchmem -count=6 ./...` (what `nix run .#bench` runs), `launchbench` and `launchbench -idle 10s` on `-s -w` builds |

Rows marked † and every launch wall time should be measured again on a quiet machine. CPU time (launch CPU, idle CPU, ns/op) is less affected by load than wall time, but it still rises when cores and caches are shared. Under load, run old and new code alternately and compare the pairs.

## What the numbers mean

- **Per-frame CPU is gesso's own work.** A partial-repaint frame of a hover, a keystroke or an animation costs 20–200 µs, which is 0.2–2.5% of a 120 Hz frame. Full repaints of a busy Retina window cost 1–3 ms (15–35%), and only modal overlays with large blended areas get close to the budget.
- **The cost of a real frame on screen is higher.** Presenting a frame through Core Animation currently copies and colour-converts the whole window, about 11 ms of CPU per frame for the gallery window. That is far more than drawing a partial frame, so it is where the next large saving lies: present only the damaged region, and hand over pixels in the display's colour space.
- **Idle means zero.** An untouched window draws nothing and uses about 1 ms of CPU in 10 s. Anything that animates (an indeterminate progress bar, a spinner) costs a full frame per refresh, presentation included, for as long as it is on screen.
- **Blending is the expensive pixel.** Opaque fills reach about 9–11 Gpx/s. Translucent fills, shadows and image blits reach 0.1–1 Gpx/s, so the area they cover sets the cost of full repaints.
