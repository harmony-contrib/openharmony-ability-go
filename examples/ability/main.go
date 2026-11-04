//go:build openharmony && cgo

package main

import (
	"fmt"
	viva "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
)

func init() {
	clicks := 0
	var tree ui.Tree
	id := tree.ID(tree.Feature("ability-example"), "counter")
	var view flex.View
	viva.Register("ability", func() error {
		return app.RunCanvas(app.Config{Title: "Ability Go", Width: 640, Height: 480, Tree: &tree,
			Paint: func(c *ui.Canvas, size ui.Size) {
				bounds := ui.Rect{Width: size.Width, Height: size.Height}
				theme := ui.LightTheme()
				c.Fill(bounds, theme.Background)
				view.Draw(c, theme, bounds, func(f *flex.Frame) {
					f.Column().Fill().Pad(24).Gap(16).Children(func() {
						f.Text("Ability Go · 自定义后端").FontSize(24)
						if f.Button(id, fmt.Sprintf("Click +1 / Clicks: %d", clicks)).Width(300).Clicked() {
							clicks++
						}
						f.Text("Go UI → adapter → Ability → GLES / XComponent")
					})
				})
			}}, nil)
	}, viva.WithDiagnostics(func() string { return fmt.Sprintf("Ability model clicks=%d", clicks) }))
}
func main() {}
