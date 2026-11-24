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
	viva.Register("ability", func() error {
		return ui.Run(app.Config{Title: "Ability Go", Width: 640, Height: 480}, ui.PageConfig{View: func(c ui.C) {
			ui.Column(c).Fill().Pad(24).Gap(16).Children(func() {
				ui.Text(c, "Ability Go · 自定义后端").FontSize(24)
				if ui.Button(c, fmt.Sprintf("Click +1 / Clicks: %d", clicks)).Width(300).Clicked() {
					clicks++
				}
				ui.Text(c, "Go UI → adapter → Ability → GLES / XComponent")
			})
		}})
	}, viva.WithDiagnostics(func() string { return fmt.Sprintf("Ability model clicks=%d", clicks) }))
}
func main() {}
