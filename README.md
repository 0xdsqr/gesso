# vellum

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
- [x] **Widgets.** Buttons, checkboxes, switches, sliders, segmented controls, selects, tabs, progress bars and text inputs, drawn from the theme.
- [x] **Menus and overlays.** Popovers, menus with keyboard navigation, context menus, tooltips and modal dialogs, with soft shadows.
- [x] **Virtualized lists.** Build and lay out only the rows on screen, so long lists cost the same as short ones.
- [x] **Keyboard focus.** Focus rings, Tab and Shift-Tab navigation, and shortcuts scoped to the focused view.
- [x] **Theming.** Light and dark tokens, spacing and type scales as one theme API.
- [ ] **Retained layout.** Reuse nodes between frames and repaint only what changed, with no allocations per frame.
- [ ] **Text editing.** Selection with mouse and keyboard, undo and redo, and input methods for composed scripts.
- [ ] **Text shaping.** Font fallback chains, emoji and colour glyphs, ligatures, and right-to-left scripts.
- [ ] **Images.** Load and scale PNG and JPEG, and draw SVG icons.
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
