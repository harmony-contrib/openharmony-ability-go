//go:build mygo_custom_backend && !js

package mygo

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/backend/gles"
	"github.com/egoist/mygo/backend/media"
	"github.com/egoist/mygo/backend/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type videoGroup struct {
	mu      sync.Mutex
	native  services.Video
	closed  bool
	players map[*videoEngine]bool
	frames  map[uintptr]services.VideoNativeFrame
}

var videoFrameToken atomic.Uintptr

type videoEngine struct {
	services.VideoPlayer
	group       *videoGroup
	sequence    uint64
	nativeFrame services.VideoNativeFrame
	frameToken  uintptr
	picture     media.Picture
	once        sync.Once
	closeErr    error
}

func (a *Adapter) InstallVideo() {
	if native, ok := a.session.Platform().(services.Video); ok {
		a.videos = &videoGroup{native: native, players: map[*videoEngine]bool{}}
		releaseFactory := media.UseFactory(a.videos.open)
		releaseUpload := gles.UseVideoUpload(a.videos.upload)
		a.videoRelease = func() { releaseFactory(); releaseUpload() }
	}
}
func (g *videoGroup) open(source media.Source) (media.Engine, error) {
	g.mu.Lock()
	closed := g.closed
	g.mu.Unlock()
	if closed {
		return nil, host.ErrClosed
	}
	p, err := g.native.OpenVideo(services.VideoSource{URL: source.URL, Path: source.Path, Data: source.Data})
	if err != nil {
		return nil, err
	}
	v := &videoEngine{VideoPlayer: p, group: g}
	g.mu.Lock()
	closed = g.closed
	if !closed {
		g.players[v] = true
	}
	g.mu.Unlock()
	if closed {
		_ = p.Close()
		return nil, host.ErrClosed
	}
	return v, nil
}
func (v *videoEngine) State() (media.State, error) {
	state, err := v.VideoPlayer.State()
	return media.State(state), err
}
func (v *videoEngine) Interval() time.Duration { return 0 }
func (v *videoEngine) Frame(time.Time) (media.Picture, bool, bool) {
	f, ok := v.VideoPlayer.Frame()
	if !ok {
		return media.Picture{}, false, false
	}
	changed := v.sequence != f.Sequence
	if !changed && v.picture.W != 0 {
		if f.Native != nil {
			f.Native.Release()
		}
		return v.picture, false, true
	}
	v.releaseFrame()
	v.nativeFrame = f.Native
	v.sequence = f.Sequence
	picture := media.Picture{W: f.Width, H: f.Height}
	if f.Native != nil {
		v.frameToken = videoFrameToken.Add(1)
		if v.frameToken == 0 {
			v.frameToken = videoFrameToken.Add(1)
		}
		v.group.mu.Lock()
		if v.group.frames == nil {
			v.group.frames = make(map[uintptr]services.VideoNativeFrame)
		}
		v.group.frames[v.frameToken] = f.Native
		v.group.mu.Unlock()
		picture.Surface = &scene.Surface{Native: v.frameToken, NativeID: uint64(v.frameToken)}
		picture.RGBA = f.Native.CopyRGBA
	} else {
		picture.RGBA = func(dst []byte) []byte {
			if cap(dst) < len(f.RGBA) {
				dst = make([]byte, len(f.RGBA))
			}
			dst = dst[:len(f.RGBA)]
			copy(dst, f.RGBA)
			return dst
		}
	}
	v.picture = picture
	return picture, changed, true
}

func (g *videoGroup) upload(token uintptr, texture uint32) bool {
	g.mu.Lock()
	frame := g.frames[token]
	if frame != nil {
		frame = frame.Retain()
	}
	g.mu.Unlock()
	if frame == nil {
		return false
	}
	defer frame.Release()
	return frame.UploadGL(texture)
}

func (v *videoEngine) releaseFrame() {
	v.group.mu.Lock()
	delete(v.group.frames, v.frameToken)
	v.group.mu.Unlock()
	v.frameToken = 0
	if v.nativeFrame != nil {
		v.nativeFrame.Release()
		v.nativeFrame = nil
	}
}

func (v *videoEngine) Close() error {
	v.once.Do(func() {
		v.group.mu.Lock()
		delete(v.group.players, v)
		v.group.mu.Unlock()
		v.VideoPlayer.SetWake(nil)
		v.releaseFrame()
		v.picture = media.Picture{}
		v.closeErr = v.VideoPlayer.Close()
	})
	return v.closeErr
}
func (g *videoGroup) close() {
	g.mu.Lock()
	g.closed = true
	var players []*videoEngine
	for v := range g.players {
		players = append(players, v)
	}
	g.mu.Unlock()
	for _, v := range players {
		_ = v.Close()
	}
}
