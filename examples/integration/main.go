//go:build openharmony && cgo

package main

import (
	"fmt"

	myapp "github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
	mygo "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"
	viva "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
)

func init() {
	myClicks := 0
	myValue := ""
	mygo.Register("mygo", func() error {

		clicks := &myClicks
		value := &myValue
		content := myui.View(func(c *myui.Context) {
			myui.Column(c).Fill().Center().Gap(16).Children(func() {
				myui.Text(c, "MyGo · 原生 Go 控件").FontSize(24)
				if myui.PrimaryButton(c.Key("counter"), "Click +1").Width(220).Height(72).Clicked() {
					(*clicks)++
				}
				myui.Textf(c, "Clicks: %d", *clicks).FontSize(24)
				myui.TextInput(c.Key("name"), value).Width(300).Placeholder("文本输入 / Name")
			})
		})
		myapp.App.WhenReady(func() {
			myapp.NewWindow(myapp.WindowOptions{Title: "MyGo on OpenHarmony", Width: 640, Height: 480, Content: content})
		})
		return myapp.App.Run()
	}, mygo.WithDiagnostics(func() string { return fmt.Sprintf("MyGo model clicks=%d input=%q", myClicks, myValue) }))
	vivaClicks := 0
	vivaClipboardChanges := 0
	var name flex.Field
	viva.Register("viva", func() error {
		var tree ui.Tree
		scope := tree.Feature("ohos")
		button := tree.ID(scope, "counter")
		field := tree.ID(scope, "name")
		var view flex.View
		clicks := &vivaClicks
		config := app.Config{Title: "Viva on OpenHarmony", Width: 640, Height: 480, Tree: &tree, TextInput: flex.Fields(&name)}
		config.Paint = func(canvas *ui.Canvas, size ui.Size) {
			theme := ui.LightTheme()
			bounds := ui.Rect{Width: size.Width, Height: size.Height}
			canvas.Fill(bounds, theme.Background)
			view.Draw(canvas, theme, bounds, func(f *flex.Frame) {
				f.Column().Fill().Pad(24).Gap(16).Items(flex.Start).Children(func() {
					f.Text("Viva · 原生 Go 控件").FontSize(24)
					f.Text("RunCanvas → Viva native backend → GLES → XComponent")
					if f.Button(button, fmt.Sprintf("点击 +1 / Clicks: %d", *clicks)).Width(300).Clicked() {
						(*clicks)++
					}
					f.Field(&name, field, "文本输入 / Name", "Native text input").Width(300)
					f.Text("Native Go · formal platform backend").Muted()
				})
			})
		}
		if err := app.OnClipboardChange(func() { vivaClipboardChanges++ }); err != nil {
			return err
		}
		return app.RunCanvas(config, nil)
	}, viva.WithDiagnostics(func() string {
		return fmt.Sprintf("Viva model clicks=%d input=%q clipboard-changes=%d", vivaClicks, name.Text(), vivaClipboardChanges)
	}))
}
func main() {}
