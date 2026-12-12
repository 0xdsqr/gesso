package widget_test

import (
	"fmt"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

// Widgets are described afresh every frame from the app's own state, and
// report changes through callbacks.
func Example() {
	settings := struct {
		Sync   bool
		Volume float32
		View   int
	}{Sync: true, Volume: 40}

	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(
			widget.Switch{Label: "Sync", On: settings.Sync}.Node(cx, "sync", func(on bool) { settings.Sync = on }),
			widget.Slider{Value: settings.Volume, Max: 100, Step: 5}.Node(cx, "volume", func(v float32) { settings.Volume = v }),
			widget.Segmented{Options: []string{"List", "Grid"}, Selected: settings.View}.Node(cx, "view", func(i int) { settings.View = i }),
			widget.Button{Label: "Done", Kind: widget.Primary}.Node(cx, "done", func() {}),
		).Gap(12).Pad(geom.All(16)).Align(ui.Start)
	})
	root.SetTheme(theme.Light(theme.Fallback()))
	root.Draw(gfx.NewCanvas(400, 300, 1))
	fmt.Println(root.Find("volume").Frame().W)
	// Output: 200
}
