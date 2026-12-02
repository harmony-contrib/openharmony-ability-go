//go:build openharmony && cgo

package main

import (
	"fmt"

	myapp "github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
	mygo "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"
)

func init() {
	clicks := 0
	value := ""
	demoVideo := new(videoDemo)

	mygo.Register("mygo", func() error {
		content := myui.View(func(c *myui.Context) {
			myui.Box(c).Fill().Children(func() {
				if demoVideo.view(c) {
					return
				}
				myui.Column(c).Fill().Center().Gap(16).Children(func() {
					myui.Text(c, "MyGo · 原生 Go 控件").FontSize(24)
					myui.Row(c).Gap(12).Children(func() {
						if myui.PrimaryButton(c.Key("counter"), "Click +1").Width(160).Height(56).Clicked() {
							clicks++
						}
						if myui.Button(c.Key("reset"), "Reset").Disabled(clicks == 0).Height(56).Clicked() {
							clicks = 0
						}
					})
					myui.Textf(c, "Clicks: %d", clicks).FontSize(24)
					myui.TextInput(c.Key("name"), &value).Width(300).Placeholder("文本输入 / Name")
				})
			})
		})
		myapp.App.WhenReady(func() {
			myapp.NewWindow(myapp.WindowOptions{
				Title:   "MyGo on OpenHarmony",
				Width:   640,
				Height:  480,
				Content: content,
			})
		})
		return myapp.App.Run()
	}, mygo.WithDiagnostics(func() string {
		return fmt.Sprintf("MyGo model clicks=%d input=%q %s", clicks, value, demoVideo.detail())
	}))
}

func main() {}
