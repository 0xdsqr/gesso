# vellum

vellum is a small, fast UI toolkit for Go. It draws every pixel itself on the CPU, talks to macOS through AppKit without cgo, and keeps a whole app inside one Go binary that opens its first frame in about 130 ms.

![A minimal chat app drawn with vellum: a sidebar of threads, messages, a code block and a composer](docs/vellum.png)

## Features

- [x] **Pure Go, no cgo.** Builds with `CGO_ENABLED=0`; macOS is reached at runtime through [purego](https://github.com/ebitengine/purego).
- [x] **Declarative layout.** Rows, columns and stacks with grow, padding, gaps, alignment, clipping and scroll views, rebuilt each frame from plain Go.
- [x] **Software rendering.** Retina-aware canvas with rounded rectangles, strokes, paths (lines, quadratic and cubic curves, arcs), linear gradients, clipping and image blending.
- [x] **Text.** The system font (SF on macOS) with Go fonts as fallback, a glyph cache, kerning, bold, and word or preformatted wrapping.
- [x] **Input.** Mouse, scroll and keyboard with modifiers; hover and press tracking, clicks and double clicks, cursors, and window dragging.
- [x] **Text fields.** Single and multi-line editing, word movement, clipboard, and masked entry for secrets.
- [x] **Animation.** Eased values that ask for frames only while they move, so an idle window draws nothing.
- [x] **macOS platform.** Windows with a tall title bar, menu commands, frames from the display link, light and dark appearance, clipboard, keychain and the app icon.
- [x] **Measured.** Benchmarks for every package and a launch benchmark gated at 500 ms in CI, all through Nix.
- [ ] **Widgets.** Buttons, checkboxes, switches, sliders, segmented controls, dropdowns, tabs and progress indicators as ready-made components.
- [ ] **Menus and overlays.** Popovers, context menus, tooltips, modal dialogs and sheets.
- [ ] **Virtualized lists.** Build and lay out only the rows on screen, so long lists cost the same as short ones.
- [ ] **Retained layout.** Reuse nodes between frames and repaint only what changed, with no allocations per frame.
- [ ] **Keyboard focus.** Focus rings, Tab and Shift-Tab navigation, and shortcuts scoped to the focused view.
- [ ] **Text editing.** Selection with mouse and keyboard, undo and redo, and input methods for composed scripts.
- [ ] **Text shaping.** Font fallback chains, emoji and colour glyphs, ligatures, and right-to-left scripts.
- [ ] **Images.** Load and scale PNG and JPEG, and draw SVG icons.
- [ ] **Theming.** Light and dark tokens, spacing and type scales as one theme API.
- [ ] **Accessibility.** VoiceOver support through the macOS accessibility APIs.
- [ ] **Native dialogs.** File open and save panels, alerts and the colour picker.
- [ ] **Drag and drop.** Within a window and to and from other apps, including files.
- [ ] **Trackpad.** Momentum scrolling, pinch and swipe gestures.
- [ ] **Menu bar and notifications.** Status bar items and system notifications.
- [ ] **App packaging.** Build a signed and notarized `.app` with its icon from Nix.
- [ ] **Linux.** Wayland and X11 windows, input and clipboard.
- [ ] **Windows.** Win32 windows, input and clipboard.
- [ ] **GPU rendering.** An optional Metal backend for large or animated windows.
- [ ] **Documentation and tests.** Doc comments on every exported name, unit tests, and a gallery of examples.
- [ ] **A first release.** A stable `v0.1` API with semantic versioning.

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
