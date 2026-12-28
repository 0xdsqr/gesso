<p align="center">
  <img src="docs/assets/logo.svg" alt="" width="120">
</p>

<h1 align="center">Gesso</h1>

<p align="center">
  Desktop apps in plain Go, drawn pixel by pixel on the CPU.
</p>

Gesso opens a real macOS window and draws everything inside it itself: text, buttons, menus, shadows, emoji. It has **zero dependencies**: no web view, no cgo, no C compiler, and no module beyond Go's standard library. `go build` gives you a single binary of about 3.5 MB that opens in about a fifth of a second. Linux and Windows are next.

Because all the drawing is ordinary Go, an app doesn't even need a window to run. You, or your coding agent, can save any screen as a PNG, script clicks and typing against it, and check the result.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="examples/images/workbench-dark.png">
    <img src="examples/images/workbench-light.png" alt="A coding-agent workbench built with gesso: threads across projects, a transcript with tool calls and an inline diff, and a composer" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="examples/images/chat-dark.png">
    <img src="examples/images/chat-light.png" alt="A messaging app built with gesso" width="49%">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="examples/images/diff-dark.png">
    <img src="examples/images/diff-light.png" alt="A split code diff built with gesso" width="49%">
  </picture>
</p>

```go
func view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	clicks := ui.State[int](cx, "clicks")
	return ui.Col(
		ui.Label(fmt.Sprintf("Clicked %d times", *clicks), t.Type.Body, t.Color.TextMuted),
		widget.Button{Label: "Click me", Kind: widget.Primary}.Node(cx, "button", func() { *clicks++ }),
	).Gap(t.Space.M).Pad(geom.All(t.Space.XL))
}

func main() {
	app.Run(ui.NewRoot(view), app.Options{Title: "Hello", Width: 420, Height: 240})
}
```

The view is plain Go, rebuilt every frame from your state. Gesso lays it out, works out which pixels changed, and repaints only those; an idle window draws nothing at all.

## Use it with your agent

Point your coding agent at this repo and the [gesso skill](skills/gesso/SKILL.md). It explains the model, the layout rules and the gotchas, and how to check work headlessly: any app built on [`app.Run`](app/app.go) draws one frame to a file instead of opening a window when `GESSO_PNG` is set.

```sh
GESSO_PNG=shot.png GESSO_APPEARANCE=dark go run ./examples/chat
```

> Build me a <thing> with gesso (github.com/0xdsqr/gesso). Follow skills/gesso/SKILL.md, start from examples/chat, and check every change by rendering it with GESSO_PNG.

To install the skill for Claude Code, copy `skills/gesso` into `.claude/skills/` in your project.

## Examples

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="examples/images/collage-dark.png">
    <img src="examples/images/collage-light.png" alt="Twelve pieces of gesso side by side: controls, a menu, a chart, buttons, many scripts and emoji, a 100,000-row list, a dialog, icons and images, text styles, text fields, tiles on a canvas, and Japanese input" width="100%">
  </picture>
</p>

[**examples**](examples/README.md) has a picture of every feature next to the code that drew it: layout, buttons, controls, text, colour emoji, text fields, input methods, menus, tooltips, dialogs, a 100,000-row list, focus, icons and images, custom drawing, drag and drop, an infinite canvas, and partial repaint. The apps pictured above are there too, [workbench](examples/workbench), [chat](examples/chat) and [diff](examples/diff), with the interactive [gallery](examples/gallery) of every widget, overlay, native dialog and gesture. Every picture is drawn by gesso and regenerated with `go run ./cmd/shots`.

[Tiles](examples/tiles) puts live panels on an infinite canvas to pan, zoom and rearrange:

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="examples/images/canvas-dark.png">
    <img src="examples/images/canvas-light.png" alt="Panels tiled on an infinite canvas: a to-do list, logs, charts and a note" width="100%">
  </picture>
</p>

## Add it

```sh
go get github.com/0xdsqr/gesso
CGO_ENABLED=0 go build ./...
```

Gesso needs Go 1.26 or later and runs on macOS today; Linux and Windows are next. Nothing else is needed to build: no C compiler, no SDKs, no frameworks to link.

## Ship it

```sh
go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.svg ./cmd/chat
```

That makes `Chat.app`, with its icon and a signature, in plain Go: it needs no Xcode, and it works from Linux or inside a Nix build too. See [docs/packaging.md](docs/packaging.md) for universal apps, Nix, and signing and notarizing for other people's Macs.

## Features

- **Pure Go, zero dependencies.** `go.mod` requires nothing, and CI fails if that changes. Gesso talks to macOS, fills shapes and reads fonts with [its own code](internal).
- **CPU rendering, built to be fast.** A software rasterizer with partial repaint, glyph caches, and per-window node arenas, so a frame allocates almost nothing.
- **Declarative layout.** Rows, columns, stacks and scroll views, rebuilt each frame from plain Go.
- **Widgets.** Buttons, toggles, sliders, selects, tabs, text inputs and text areas, drawn from a light and dark theme.
- **Menus and overlays.** Popovers, context menus, tooltips and modal dialogs.
- **Keyboard first.** Focus rings, Tab navigation, shortcuts, input methods, and text editing with selection and undo.
- **VoiceOver.** Widgets describe themselves to macOS's accessibility API, and your own drawings can too.
- **Virtualized lists.** Only the rows on screen are built, so long lists cost the same as short ones.
- **At home on the Mac.** Native file dialogs and alerts, menu bar items, notifications, the keychain, and a light or dark theme that follows the system.
- **Infinite canvas.** Pan and zoom a board without edges, with panels that tile on it like the windows of a tiling window manager.
- **Drag and drop.** Within the window, in from other apps, and out to them.

See [docs/features.md](docs/features.md) for the full list, including what's planned.

## Performance

Gesso started as an experiment to see whether a pure Go UI could hold its own against established toolkits like [Fyne](https://fyne.io). So far, apps reach their first frame in about 200 ms, most of it spent inside macOS, a 100,000-row list scrolls in half a millisecond a frame, and a window of 120 widgets draws in under 2 ms.

See [docs/performance.md](docs/performance.md) for every benchmark, what it costs the CPU, and how to run them.
