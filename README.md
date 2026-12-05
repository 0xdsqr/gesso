# Gesso

Gesso is a native GUI framework for Go that draws every pixel itself, so desktop apps build with `CGO_ENABLED=0` and ship as a single binary. It's built to be fast and to scale, from a settings window to a list with 100,000 rows.

## Features

- **Pure Go.** No cgo; macOS is reached at runtime through [purego](https://github.com/ebitengine/purego).
- **Declarative layout.** Rows, columns, stacks and scroll views, rebuilt each frame from plain Go.
- **Widgets.** Buttons, toggles, sliders, selects, tabs, text inputs and text areas, drawn from a light and dark theme.
- **Menus and overlays.** Popovers, context menus, tooltips and modal dialogs.
- **Keyboard first.** Focus rings, Tab navigation, shortcuts, and text editing with selection and undo.
- **Virtualized lists.** Only the rows on screen are built, so long lists cost the same as short ones.

See [docs/features.md](docs/features.md) for the full list, including what's planned.

## Performance

Gesso started as a fun experiment to see whether a pure Go UI could hold its own against established toolkits like [Fyne](https://fyne.io). So far, apps reach their first frame in about 120 ms, a 100,000-row list redraws in under a millisecond, and a window of 120 widgets draws in under 3 ms.

See [docs/performance.md](docs/performance.md) for every benchmark and how to run them.
