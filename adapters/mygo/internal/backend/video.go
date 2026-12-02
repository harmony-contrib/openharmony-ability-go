//go:build mygo_host && !js

package mygo

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/host/gles"
	"github.com/egoist/mygo/host/media"
	"github.com/egoist/mygo/host/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type videoGroup struct {
	mu           sync.Mutex
	native       services.Video
	closed       bool
	players      map[*videoEngine]bool
	frames       map[uintptr]services.VideoNativeFrame
	cameraFrames map[uintptr]services.CameraNativeFrame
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
	native, hasVideo := a.session.Platform().(services.Video)
	_, hasCamera := a.session.Platform().(services.Camera)
	if !hasVideo && !hasCamera {
		return
	}
	a.ensureVideoGroup(native)
	var releaseFactory func()
	if hasVideo {
		releaseFactory = media.UseFactory(a.videos.open)
	}
	releaseUpload := gles.UseVideoUpload(a.videos.upload)
	releaseSampler := gles.UseVideoSampler(a.videos.sample)
	a.videoRelease = func() {
		if releaseFactory != nil {
			releaseFactory()
		}
		releaseUpload()
		releaseSampler()
	}
}

func (a *Adapter) ensureVideoGroup(native services.Video) *videoGroup {
	if a.videos == nil {
		a.videos = &videoGroup{native: native, players: map[*videoEngine]bool{}}
	} else if native != nil && a.videos.native == nil {
		a.videos.native = native
	}
	return a.videos
}

func (g *videoGroup) registerCameraFrame(frame services.CameraNativeFrame) uintptr {
	if g == nil || frame == nil {
		return 0
	}
	token := videoFrameToken.Add(1)
	if token == 0 {
		token = videoFrameToken.Add(1)
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return 0
	}
	if g.cameraFrames == nil {
		g.cameraFrames = make(map[uintptr]services.CameraNativeFrame)
	}
	g.cameraFrames[token] = frame
	g.mu.Unlock()
	return token
}

func (g *videoGroup) unregisterCameraFrame(token uintptr) {
	if g == nil || token == 0 {
		return
	}
	g.mu.Lock()
	delete(g.cameraFrames, token)
	g.mu.Unlock()
}

func (g *videoGroup) retainCameraFrame(token uintptr) services.CameraNativeFrame {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil
	}
	if frame := g.cameraFrames[token]; frame != nil {
		return frame.Retain()
	}
	return nil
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
		// The importer samples RGB, not separate NV12 planes. Mark the
		// surface accordingly so the scene builder also permits image blur.
		picture.Surface = &scene.Surface{Format: scene.SurfaceBGRA, Native: v.frameToken, NativeID: uint64(v.frameToken)}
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

// retainFrame protects lookups against player replacement/close; the caller
// owns the returned lease and does all decoder work outside the group lock.
func (g *videoGroup) retainFrame(token uintptr) services.VideoNativeFrame {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil
	}
	if frame := g.frames[token]; frame != nil {
		return frame.Retain()
	}
	return nil
}

func (g *videoGroup) colorInfo(token uintptr) (services.VideoColorInfo, error) {
	frame := g.retainFrame(token)
	if frame == nil {
		return services.VideoColorInfo{}, host.ErrClosed
	}
	defer frame.Release()
	if color, ok := frame.(services.VideoColorMetadata); ok {
		return color.ColorInfo()
	}
	return services.VideoColorInfo{}, host.ErrUnsupported
}

func (g *videoGroup) uploadExtended(token uintptr, texture uint32, white, peak float32) error {
	frame := g.retainFrame(token)
	if frame == nil {
		return host.ErrClosed
	}
	defer frame.Release()
	if upload, ok := frame.(services.VideoExtendedUploader); ok {
		return upload.UploadExtendedGL(texture, white, peak)
	}
	return host.ErrUnsupported
}

func (g *videoGroup) upload(token uintptr, texture uint32) bool {
	frame := g.retainFrame(token)
	if frame == nil {
		return false
	}
	defer frame.Release()
	return frame.UploadGL(texture)
}

func (g *videoGroup) sample(token uintptr) *gles.VideoTexture {
	if frame := g.retainFrame(token); frame != nil {
		importer, ok := frame.(services.VideoGLImporter)
		if !ok {
			frame.Release()
			return nil
		}
		view, err := importer.ImportGL()
		if err != nil {
			frame.Release()
			return nil
		}
		info := view.Info()
		if info.Target != 0x8D65 {
			_ = view.Release()
			frame.Release()
			return nil
		}
		return &gles.VideoTexture{Texture: info.Texture, Width: info.Width, Height: info.Height,
			Rotation: info.Rotation, Flip: info.Flip, Transfer: info.Transfer, Gamut: info.Gamut,
			CropX: info.CropX, CropY: info.CropY, RangeOffset: info.RangeOffset, RangeScale: info.RangeScale,
			Copy2D: frame.UploadGL,
			Release: func() error {
				err := view.Release()
				if !errors.Is(err, host.ErrSurfaceLost) {
					frame.Release()
				}
				return err
			},
		}
	}
	if camFrame := g.retainCameraFrame(token); camFrame != nil {
		view, err := camFrame.ImportGL()
		if err != nil {
			camFrame.Release()
			return nil
		}
		info := view.Info()
		if info.Target != 0x8D65 {
			_ = view.Release()
			camFrame.Release()
			return nil
		}
		return &gles.VideoTexture{Texture: info.Texture, Width: info.Width, Height: info.Height,
			Rotation: info.Rotation, Flip: info.Flip, Transfer: info.Transfer, Gamut: info.Gamut,
			CropX: info.CropX, CropY: info.CropY, RangeOffset: info.RangeOffset, RangeScale: info.RangeScale,
			Release: func() error {
				err := view.Release()
				if !errors.Is(err, host.ErrSurfaceLost) {
					camFrame.Release()
				}
				return err
			},
		}
	}
	return nil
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
