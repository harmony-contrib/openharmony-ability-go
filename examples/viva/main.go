//go:build openharmony && cgo

package main

import (
	"fmt"

	viva "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func init() {
	clicks := 0
	clipboardChanges := 0
	var name string

	viva.Register("viva", func() error {
		page := func(c ui.C) {
			ui.Column(c).Fill().Pad(24).Gap(16).Items(ui.Start).Children(func() {
				ui.Text(c, "Viva · 原生 Go 控件").FontSize(24)
				ui.Text(c, "Viva native backend → GLES → XComponent")
				if ui.Button(c, fmt.Sprintf("点击 +1 / Clicks: %d", clicks)).Width(300).Clicked() {
					clicks++
				}
				ui.TextField(c, &name, "文本输入 / Name", "Native text input").Width(300)
				ui.Text(c, "Native Go · formal platform backend").Muted()
			})
		}
		if err := app.OnClipboardChange(func() { clipboardChanges++ }); err != nil {
			return err
		}
		return ui.Run(
			app.Config{Title: "Viva on OpenHarmony", Width: 640, Height: 480},
			ui.PageConfig{View: page},
		)
	}, viva.WithDiagnostics(func() string {
		return fmt.Sprintf("Viva model clicks=%d input=%q clipboard-changes=%d", clicks, name, clipboardChanges)
	}))
}

func main() {}
