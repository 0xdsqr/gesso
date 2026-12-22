---
name: gesso
description: Build native desktop apps in Go with gesso (github.com/0xdsqr/gesso), a pure-Go GUI library with zero dependencies that draws every pixel on the CPU and builds with CGO_ENABLED=0. Use when writing, changing or debugging a gesso interface, and to check the result headlessly by rendering it to PNG.
---

# Building with gesso

Gesso apps are plain Go. A view function returns a tree of nodes; the root rebuilds it every frame, lays it out, and repaints only what changed. There is no retained widget state to sync: read your state in the view, change it in handlers, and the next frame shows it.

Start from a working example and change it, rather than writing from scratch:

- [`examples`](../../examples/README.md) — one picture per feature with the exact code that drew it (from [`cmd/shots/scenes.go`](../../cmd/shots/scenes.go)).
- [`examples/chat`](../../examples/chat) — a full app on [`app.Run`](../../app/app.go): sidebar, scrolling thread, composer.
- [`examples/workbench`](../../examples/workbench) — a dense coding-agent workspace: threads, tool calls, spinners, an inline diff, a composer.
- [`examples/tiles`](../../examples/tiles) — panels on an infinite canvas that tile, stack, move and zoom.
- [`examples/gallery`](../../examples/gallery) — every widget, overlays, dialogs, drag and drop, gestures.

## The shape of an app

```go
package main

import (
	"fmt"
	"log"

	"github.com/0xdsqr/gesso/app"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

func view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	clicks := ui.State[int](cx, "clicks") // kept across frames by key
	return ui.Col(
		ui.Label(fmt.Sprintf("Clicked %d times", *clicks), t.Type.Body, t.Color.TextMuted),
		widget.Button{Label: "Click me", Kind: widget.Primary}.Node(cx, "button", func() { *clicks++ }),
	).Gap(t.Space.M).Pad(geom.All(t.Space.XL))
}

func main() {
	if err := app.Run(ui.NewRoot(view), app.Options{Title: "Hello", Width: 420, Height: 240}); err != nil {
		log.Fatal(err)
	}
}
```

State can also live in your own struct with a method as the view (`ui.NewRoot(s.view)`), as `examples/chat` does. Keep the view fast and free of side effects: it may run more than once per frame.

## Check your work headlessly

Every frame comes from the same CPU renderer with or without a window, so you can look at exactly what the user will see:

- Any program using `app.Run`: `GESSO_PNG=out.png GESSO_APPEARANCE=dark go run .` draws one frame at 2× and exits. Then open the PNG and look at it. Do this after every visual change, in both `light` and `dark`.
- `GESSO_ACCESS=out.txt go run .` writes what VoiceOver would be told, one line per element. Give everything marked `unnamed` an `.AccessLabel`. In tests, `root.AccessTree().String()` gives the same, which is also an easy way to assert what is on screen, and `root.AccessDo` presses and types.
- In tests or tools: `c := app.Render(root, 800, 600, 2)` returns the canvas; `app.SavePNG(path, c)` writes it.
- Drive input before rendering with `root.Handle(input.Event{...})` and `root.Draw(c)` after each event: `MouseMove` to hover, `MouseDown`/`MouseUp` at a node's centre to click (`root.Find(key).Frame()`), `KeyDown` with `Key` and `Text` to type, `root.Focus(key)` to focus. `cmd/shots/main.go` has a small driver that does this.
- Unit-test logic with `ui.NewRoot`, a `gfx.NewCanvas`, `root.Draw`, and `root.Find(key)` to assert frames and state. See `ui/helpers_test.go`.

## Layout

- `ui.Col`, `ui.Row`, `ui.Stack` (layers), `ui.Spacer()` (takes free space). Nil children are skipped, so `var badge *ui.Node; if n > 0 { badge = ... }` can go straight into a row.
- Size: `.W(px)`, `.H(px)`, `.Grow(f)`; unset sizes come from content. `.Gap`, `.Pad(geom.All(v))`, `geom.Sym(vertical, horizontal)`, `geom.Insets{Left: ...}`.
- `.Align(ui.Center)` aligns children across the main axis. To centre along the main axis, surround with spacers: `ui.Row(ui.Spacer(), child, ui.Spacer())`. `.Center()` only centres the lines of a `Text` node.
- A child that should shrink to its content but never overflow (a chat bubble): give it a tiny grow such as `.Grow(0.0001)` next to a `Spacer()`.
- `.ScrollY()` scrolls a column; give it a key and a height, or `.MaxH(px)` to fit its content up to a limit. `ui.List(count, rowHeight, row)` virtualizes: only visible rows are built, so 100,000 rows cost the same as 10.
- `.Offset(dx, dy)` nudges a node visually without changing layout.
- `ui.Board(&cam, children...)` is a surface without edges for maps, diagrams and canvases: place children with `.At(x, y)`, keep the `ui.Camera` in your state, and move it with `cam.Show(rect, 0)`, `cam.Reveal(rect)` and `cam.ZoomTo(z)`. Pan, pinch and Command-scroll work by themselves, and everything on it works at any zoom. `.Grid(32, c.Divider)` adds dots. Handlers get positions in the board's points; `cam.OnBoard(p)` says where on the board that is.
- `widget.Tiles` arranges panels on a board like a tiling window manager: `tiles.Open(id)`, `.Stack(id)`, `.OpenRow(id)`, `.Close(id)`, `.Overview()`, and `.Node(cx, key, func(id string) widget.Tile {...})`. See [`examples/tiles`](../../examples/tiles).

## Interaction

- Anything interactive needs `.Key("unique")`: clicks, hover, focus, drag, tooltips, scroll positions and `ui.State` all hang off keys. Keys must be unique among live nodes; build them from IDs (`"row:"+id`), not indexes, when items can move.
- `.OnClick`, `.OnDoubleClick`, `.OnContextMenu(func(p geom.Point))`, `.OnPointer`, `.OnDrag`, `.OnKey`, `.Shortcut(key, mods, fn)`, `.Tooltip(s)`, `.Focusable()`. `.KeepFocus()` has a press leave the keyboard where it is, for toolbars and splitters; `cx.FocusWithin(key)` asks about a whole subtree.
- To send the keyboard on, as to a remote screen or a game, `.Focusable().OnRawKey(fn)` gets `KeyDown`, `KeyUp`, `ModifierKey` and `Deactivate` before anything else does; `ev.Code` is the key's place on the keyboard, left and right modifiers apart.
- A node that scrolls its own content, such as a terminal, takes the wheel and trackpad with `.OnScroll(fn)`; what `fn` returns false for goes on to the `ScrollY` around it.
- `cx.Hovered(key)`, `cx.Pressed(key)`, `cx.Focused(key)`, `cx.FocusVisible(key)` style a node from its state. Only nodes with a handler can be hovered.
- Drag and drop: `.Draggable(data)` and `.OnDrop(accept, drop)`; `.DragOutFiles(paths...)` / `.DragOutText(s)` let a node be dragged into other apps.
- Animation: `v := cx.Animate(key, target, 150*time.Millisecond)` returns the eased value and asks for frames only while moving.

## Widgets and overlays

`widget.Button`, `Checkbox`, `Switch`, `Segmented`, `Slider`, `Progress`, `Tabs`, `Select`, `TextInput`, `TextArea`, `Menu`, `Dialog`. Each is a value struct with a `Node(cx, key, ...)` method. Text fields keep their text and selection in a `ui.TextField` that must outlive the frame (a struct field or `ui.State[ui.TextField](cx, key)`).

Overlays: `cx.Overlay(ui.Overlay{Anchor: key, Place: ui.BelowEnd, OnDismiss: close}, build)` for menus and popovers; `widget.Dialog{...}.Show(cx, key, close)` for a modal. Show them while your state says they are open; `OnDismiss` handles Escape and outside clicks.

## The system

- `w.OpenFile`, `w.SaveFile`, `w.Alert`, `w.PickColor` on the `*platform.Window` that `app.Options.Ready` gives you show native dialogs. They call back later on the main goroutine; change state there, then `w.Invalidate()`.
- `w.SetFullScreen(on)`, `w.FullScreen()` and `platform.WindowOptions.FullScreenChanged` handle full screen.
- `platform.NewStatusItem(platform.StatusItemOptions{Icon: canvas, Menu: func() []platform.MenuItem {...}})` adds a menu bar item. `Menu` runs each time it opens, so build it from state. For an app with no Dock icon, use `platform.Run` with `MenuBarOnly`.
- `platform.Notify(platform.Notification{ID, Title, Body, Buttons}, done)` sends a notification; clicks arrive in `platform.Options.NotificationClicked`. It needs a signed `.app` bundle: under `go run`, `done` gets `platform.ErrNotBundled`.
- `go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.svg ./cmd/chat` makes `Chat.app`, signed for this Mac. `-arch arm64,amd64` makes it universal; `-sign` and `-notarize` prepare it for other people (see `docs/packaging.md`).

## VoiceOver

Text, buttons, fields, lists and every widget describe themselves. You add:

- A name for what shows no text: `.AccessLabel("Send")` on icon buttons, sliders, selects, segmented controls and progress bars. A tooltip or a placeholder also counts.
- What a custom control or drawing is: `.Access(access.Info{Role: access.Slider, Now: v, Max: 100})`. `access.Heading` marks titles, `access.Hidden` leaves decoration out. Text painted with `ui.Draw` is invisible to VoiceOver until it has a label.
- `window.Announce("Upload finished")` for news away from where the user is.

A description that takes work to make can wait until `cx.Listening()`.

With `platform.OpenWindow` instead of `app.Run`, set `Access: root` in the options.

## Theme

Use tokens from `cx.Theme()`, never literal colours, so light and dark both work: `t.Color.Window/Surface/Raised/Sunken/Border/Divider/Text/TextMuted/TextSubtle/Accent/AccentSoft/Hover/Selected/Success/Warning/Danger`, `t.Type.Small/SmallStrong/Body/Strong/Title/Heading/Mono`, `t.Space.XS..XXL`, `t.Radius.S/M/L`.

## Custom drawing

`ui.Draw(func(c *gfx.Canvas, r geom.Rect) {...})` paints with `gfx` (paths, round rects, gradients, shadows, images). Always add `.Version(v)` with a value that changes when the drawing does (`ui.Mix`, `ui.MixFloat`, `ui.MixColor` build one); without it the node repaints every frame.

For pictures that change many times a second (video, a remote screen), keep one `gfx.NewBitmap(w, h, gfx.OrderBGRA)` and show it with `ui.Bitmap(b, ui.Contain).Grow(1)`. Any goroutine may call `b.Set(rect, pixels, stride)` for the part that changed and then `platform.Post(w.Invalidate)`; only that part is scaled and repainted. `ui.Contain.Rect(frame, w, h)` says where in the node the picture is, for mapping the pointer to its pixels.

## Performance rules

The library is built to be fast on the CPU; keep it that way:

- Don't do work in the view that doesn't depend on state: precompute, cache, or keep it in state.
- Use `ui.List` for anything long, and `Version` on `Draw` nodes.
- An idle window should draw nothing: don't call `cx.KeepAnimating()` unless something is really moving.
- Measure with `nix run .#bench` and `go test -bench` in the package you touch; see `docs/performance.md`.

## Gotchas

- A node without a key can't be hovered, clicked or focused.
- `Label` is one line, truncated with an ellipsis; `Text` wraps; `.Pre()` keeps spaces.
- Text is shaped, also from right to left, in labels and fields. It is not aligned to the right by itself. Khmer, Myanmar, Malayalam and Sinhala are not reordered yet.
- On macOS the program must run on the main goroutine; `app.Run` and `platform.Run` block until quit. Use `platform.Post(fn)` to get back to it from other goroutines, then `win.Invalidate()`.
