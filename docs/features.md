# Features

What gesso does today, and what is planned next. Ticked items are done.

- [x] **Pure Go, zero dependencies.** Builds with `CGO_ENABLED=0` and nothing but the standard library. Gesso has its own bridge to C and Objective-C ([internal/objc](../internal/objc)), rasterizer ([internal/raster](../internal/raster)) and font reader ([internal/opentype](../internal/opentype)), and CI fails if `go.mod` requires anything.
- [x] **Declarative layout.** Rows, columns and stacks with grow, padding, gaps, alignment, clipping and scroll views, rebuilt each frame from plain Go.
- [x] **Software rendering.** Retina-aware canvas with rounded rectangles, strokes, paths (lines, quadratic and cubic curves, arcs), linear gradients, clipping and image blending.
- [x] **Text.** The system font (SF on macOS) with a plain built-in font as fallback, a glyph cache, kerning, bold, and word or preformatted wrapping.
- [x] **Input.** Mouse, scroll and keyboard with modifiers; hover and press tracking, clicks and double clicks, cursors, and window dragging.
- [x] **Text fields.** Single and multi-line editing, word movement, clipboard, and masked entry for secrets.
- [x] **Animation.** Eased values that ask for frames only while they move, so an idle window draws nothing.
- [x] **macOS platform.** Windows with a tall title bar, menu commands, frames from the display link, light and dark appearance, clipboard, keychain and the app icon.
- [x] **Measured.** Benchmarks for every package, plus launch, idle and CPU measurements, all run through Nix.
- [x] **Widgets.** Buttons, checkboxes, switches, sliders, segmented controls, selects, tabs, progress bars and text inputs, drawn from the theme.
- [x] **Menus and overlays.** Popovers, menus with keyboard navigation, context menus, tooltips and modal dialogs, with soft shadows.
- [x] **Virtualized lists.** Build and lay out only the rows on screen, so long lists cost the same as short ones.
- [x] **Keyboard focus.** Focus rings, Tab and Shift-Tab navigation, and shortcuts scoped to the focused view.
- [x] **Theming.** Light and dark tokens, spacing and type scales as one theme API.
- [x] **Text editing.** Selection with mouse and keyboard, word and line selection, undo and redo, and multi-line text areas.
- [x] **Images and icons.** PNG and JPEG with high-quality cached scaling, cover and contain fitting and rounded corners; SVG icons that take the text colour, with linear and radial gradients.
- [x] **Node reuse.** Nodes, child lists and handlers come from two per-window arenas that alternate each frame, so a frame allocates only the closures the app creates.
- [x] **Native dialogs.** File open and save panels with type filters, alerts and the colour picker, shown as sheets on the window.
- [x] **Trackpad and scrolling.** Pinch, rotate, swipe and smart zoom gestures, scroll phases and momentum, and smoothly animated mouse-wheel scrolling.
- [x] **Drag and drop.** Drag nodes within a window with a floating preview and hover feedback, and accept files and text dropped from other apps.
- [x] **Partial repaint.** Each frame fingerprints what it paints and repaints only the regions that changed, and a window that changed nothing skips presenting. Custom drawings opt in with `Version`; without one they repaint every frame.
- [x] **Input methods.** Japanese, Chinese and other composed input, accent keys and the emoji picker through macOS input methods, with composing text underlined in place and the candidate window at the caret.
- [x] **Font fallback.** Characters missing from the UI font come from system fonts for Chinese, Japanese, Korean, Arabic, Hebrew, Thai, Indic scripts and symbols, loaded only when first needed.
- [x] **Colour emoji.** Apple Color Emoji bitmaps at the nearest size, with skin tones, flags, keycaps, joined sequences and emoji presentation selectors.
- [ ] **Text shaping.** Ligatures, combining marks, right-to-left scripts, and emoji families.
- [ ] **Accessibility.** VoiceOver support through the macOS accessibility APIs.
- [x] **Drag out.** Drag files and text from the app into other apps.
- [ ] **Menu bar and notifications.** Status bar items and system notifications.
- [x] **App packaging.** Build an `.app` with its icon and signature in plain Go, on any system or from Nix. Signing with a certificate and notarizing go through Apple's tools and have not been tried with a real certificate yet. See [packaging](packaging.md).
- [ ] **Linux.** Wayland and X11 windows, input and clipboard.
- [ ] **Windows.** Win32 windows, input and clipboard.
- [ ] **GPU rendering.** An optional Metal backend for large or animated windows.
- [x] **Documentation and tests.** Doc comments on every exported name, unit tests, and sample apps with screenshots drawn from their code.
- [ ] **A first release.** A stable `v0.1` API with semantic versioning.
- [ ] **Infinite canvas.** A pannable, zoomable surface that holds tiles and panels, arranged like a tiling window manager inside one window, with pinch and scroll to move around.
- [x] **Code diff.** Line and word diffs of two texts or a `git diff` patch, shown unified or side by side in a virtualized view with line numbers, word highlights, expandable unchanged lines and a hook for syntax colours.
