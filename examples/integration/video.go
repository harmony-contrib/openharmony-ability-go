//go:build openharmony && cgo

package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testmedia"
)

type videoDemo struct {
	player        *ui.VideoPlayer
	err           error
	opens, closes int
}

func (v *videoDemo) view(c *ui.Context) bool {
	if v.player == nil {
		if ui.Button(c.Key("open-video"), "Play video").Absolute().Right(16).Top(16).Clicked() {
			v.player, v.err = video.OpenData(testmedia.Video)
			if v.player != nil {
				v.player.SetLoop(true).SetMuted(true)
				v.opens++
			}
		}
		return false
	}
	ui.Column(c).Fill().Center().Gap(12).Children(func() {
		ui.Text(c, "MyGo native video").FontSize(24)
		ui.Video(c.Key("video"), v.player).Width(320).Height(240).Fit(ui.Contain)
		ui.Row(c).Gap(8).Children(func() {
			label := "Pause"
			if !v.player.Playing() {
				label = "Play"
			}
			if ui.Button(c.Key("play-pause"), label).Clicked() {
				if v.player.Playing() {
					v.player.Pause()
				} else {
					v.player.Play()
				}
			}
			if ui.Button(c.Key("seek-blue"), "Seek blue").Clicked() {
				v.player.Pause()
				v.player.Seek(1500 * time.Millisecond)
			}
			if ui.Button(c.Key("seek-red"), "Seek red").Clicked() {
				v.player.Pause()
				v.player.Seek(0)
			}
		})
		if err := v.player.Err(); err != nil {
			ui.Text(c, err.Error())
		}
		if ui.Button(c.Key("close-video"), "Close video").Clicked() {
			v.player.Close()
			v.player = nil
			v.closes++
		}
	})
	return true
}
func (v *videoDemo) detail() string {
	if v.player == nil {
		return fmt.Sprintf("video-open=false video-opens=%d video-closes=%d video-error=%v", v.opens, v.closes, v.err)
	}
	w, h := v.player.Size()
	return fmt.Sprintf("video-open=true video-ready=%t video-playing=%t video-size=%dx%d video-position-ms=%d video-error=%v", v.player.Ready(), v.player.Playing(), w, h, v.player.Position().Milliseconds(), v.player.Err())
}
