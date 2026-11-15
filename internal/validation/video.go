//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"fmt"
	"os"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testmedia"
)

func videoProbe(s *host.Session) error {
	native, ok := s.Platform().(services.Video)
	if !ok {
		return fmt.Errorf("video service missing")
	}
	gpu, ok := s.Platform().(interface {
		ValidateVideoFrame(services.VideoFrame) ([]byte, error)
	})
	if !ok {
		return fmt.Errorf("video GPU validator missing")
	}
	play := func(source services.VideoSource) error {
		p, err := native.OpenVideo(source)
		if err != nil {
			return err
		}
		defer p.Close()
		changed := make(chan struct{}, 1)
		p.SetWake(func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		})
		wait := func(test func(services.VideoFrame) bool) error {
			deadline := time.NewTimer(15 * time.Second)
			defer deadline.Stop()
			var lastSequence uint64
			var lastPixel []byte
			for {
				if state, err := p.State(); err != nil || state == services.VideoFailed {
					return fmt.Errorf("video state=%d: %v", state, err)
				}
				if frame, ok := p.Frame(); ok {
					var gpuErr error
					if frame.Native != nil {
						frame.RGBA, gpuErr = gpu.ValidateVideoFrame(frame)
					}
					matched := test(frame)
					lastSequence = frame.Sequence
					at := (frame.Height/2*frame.Width + frame.Width/2) * 4
					if at+4 <= len(frame.RGBA) {
						lastPixel = append(lastPixel[:0], frame.RGBA[at:at+4]...)
					}
					if frame.Native != nil {
						frame.Native.Release()
					}
					if matched || gpuErr != nil {
						return gpuErr
					}
				}
				select {
				case <-changed:
				case <-deadline.C:
					state, stateErr := p.State()
					return fmt.Errorf("video frame timeout: state=%d error=%v position=%s sequence=%d pixel=%v", state, stateErr, p.Position(), lastSequence, lastPixel)
				}
			}
		}
		color := func(blue bool) func(services.VideoFrame) bool {
			return func(f services.VideoFrame) bool {
				if f.Width != 64 || f.Height != 48 || len(f.RGBA) != 64*48*4 {
					return false
				}
				at := (24*64 + 32) * 4
				if f.RGBA[at+3] != 255 {
					return false
				}
				if blue {
					return f.RGBA[at+2] > 220 && f.RGBA[at] < 30
				}
				return f.RGBA[at] > 220 && f.RGBA[at+2] < 30
			}
		}
		p.SetMuted(true)
		p.Play()
		if err = wait(color(false)); err != nil {
			return fmt.Errorf("video initial red: %w", err)
		}
		p.Pause()
		p.Seek(1500 * time.Millisecond)
		if err = wait(color(true)); err != nil {
			return fmt.Errorf("video paused seek blue: %w", err)
		}
		if p.Duration() < 1900*time.Millisecond {
			return fmt.Errorf("video duration %s", p.Duration())
		}
		p.SetLoop(true)
		p.SetRate(2)
		p.Seek(0)
		p.Play()
		if err = wait(color(false)); err != nil {
			return fmt.Errorf("video restart red: %w", err)
		}
		retained, held := p.Frame()
		if retained.Native != nil {
			defer retained.Native.Release()
		}
		if err = p.Close(); err != nil {
			return err
		}
		if held && retained.Native != nil {
			retained.RGBA, err = gpu.ValidateVideoFrame(retained)
			if err != nil {
				return fmt.Errorf("retained video GPU frame after close: %w", err)
			}
			if len(retained.RGBA) != retained.Width*retained.Height*4 {
				return fmt.Errorf("retained video frame invalid after close")
			}
		}
		frame, ok := p.Frame()
		if frame.Native != nil {
			frame.Native.Release()
		}
		if ok {
			return fmt.Errorf("video frame survived close")
		}
		return nil
	}
	if err := play(services.VideoSource{Data: testmedia.Video}); err != nil {
		return fmt.Errorf("video memory: %w", err)
	}
	file, err := os.CreateTemp("", "ability-video-*.mp4")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err = file.Write(testmedia.Video); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = play(services.VideoSource{Path: path}); err != nil {
		return fmt.Errorf("video file: %w", err)
	}
	return nil
}
