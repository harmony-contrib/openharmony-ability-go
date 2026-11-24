//go:build openharmony && cgo

package main

import (
	"fmt"

	myapp "github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
	mygo "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"
	viva "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func init() {
	myClicks := 0
	myValue := ""
	myVideo := new(videoDemo)
	mygo.Register("mygo", func() error {

		clicks := &myClicks
		value := &myValue
		content := myui.View(func(c *myui.Context) {
			myui.Box(c).Fill().Children(func() {
				if myVideo.view(c) {
					return
				}
				myui.Column(c).Fill().Center().Gap(16).Children(func() {
					myui.Text(c, "MyGo · 原生 Go 控件").FontSize(24)
					if myui.PrimaryButton(c.Key("counter"), "Click +1").Width(220).Height(72).Clicked() {
						(*clicks)++
					}
					myui.Textf(c, "Clicks: %d", *clicks).FontSize(24)
					myui.TextInput(c.Key("name"), value).Width(300).Placeholder("文本输入 / Name")
				})
			})
		})
		myapp.App.WhenReady(func() {
			myapp.NewWindow(myapp.WindowOptions{Title: "MyGo on OpenHarmony", Width: 640, Height: 480, Content: content})
		})
		return myapp.App.Run()
	}, mygo.WithDiagnostics(func() string {
		return fmt.Sprintf("MyGo model clicks=%d input=%q %s", myClicks, myValue, myVideo.detail())
	}))
	vivaClicks := 0
	vivaClipboardChanges := 0
	var name string
	viva.Register("viva", func() error {
		page := func(c ui.C) {
			ui.Column(c).Fill().Pad(24).Gap(16).Items(ui.Start).Children(func() {
				ui.Text(c, "Viva · 原生 Go 控件").FontSize(24)
				ui.Text(c, "Viva native backend → GLES → XComponent")
				if ui.Button(c, fmt.Sprintf("点击 +1 / Clicks: %d", vivaClicks)).Width(300).Clicked() {
					vivaClicks++
				}
				ui.TextField(c, &name, "文本输入 / Name", "Native text input").Width(300)
				ui.Text(c, "Native Go · formal platform backend").Muted()
			})
		}
		if err := app.OnClipboardChange(func() { vivaClipboardChanges++ }); err != nil {
			return err
		}
		return ui.Run(app.Config{Title: "Viva on OpenHarmony", Width: 640, Height: 480}, ui.PageConfig{View: page})
	}, viva.WithDiagnostics(func() string {
		return fmt.Sprintf("Viva model clicks=%d input=%q clipboard-changes=%d", vivaClicks, name, vivaClipboardChanges)
	}))
}
func main() {}
