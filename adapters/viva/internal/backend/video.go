package viva

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	hostmedia "github.com/vivaui/viva/host/media"
)

var (
	vivaVideoPlayerID   atomic.Uint64
	vivaVideoFrameToken atomic.Uintptr
)

type videoFrameEntry struct {
	native services.VideoNativeFrame
	rgba   []byte
	width  int
	height int
}

type videoGroup struct {
	mu      sync.Mutex
	native  services.Video
	closed  bool
	players map[*videoEngine]bool
	frames  map[uintptr]videoFrameEntry
}

type videoEngine struct {
	services.VideoPlayer
	id          uint64
	group       *videoGroup
	playing     atomic.Bool
	sequence    uint64
	nativeFrame services.VideoNativeFrame
	frameToken  uintptr
	picture     hostmedia.Picture
	once        sync.Once
	closeErr    error
}

type videoTexture struct {
	texture gpu.Texture
	handle  uintptr
	version uint32
	used    uint64
	dynamic bool
}

// InstallVideo wires Viva's ui/video (via host/media.UseFactory) to
// OpenHarmony's native AVPlayer decoder when the platform exposes services.Video.
func (a *Adapter) InstallVideo() {
	native, ok := a.session.Platform().(services.Video)
	if !ok {
		return
	}
	if a.videoRelease != nil {
		a.videoRelease()
		a.videoRelease = nil
	}
	a.videos = &videoGroup{
		native:  native,
		players: make(map[*videoEngine]bool),
		frames:  make(map[uintptr]videoFrameEntry),
	}
	a.videoRelease = hostmedia.UseFactory(a.videos.open)
}

func (g *videoGroup) open(source hostmedia.Source) (hostmedia.Engine, error) {
	g.mu.Lock()
	closed := g.closed
	g.mu.Unlock()
	if closed {
		return nil, host.ErrClosed
	}
	p, err := g.native.OpenVideo(services.VideoSource{
		URL:  source.URL,
		Path: source.Path,
		Data: source.Data,
	})
	if err != nil {
		if errors.Is(err, host.ErrUnsupported) {
			return nil, fmt.Errorf("%w: %v", hostmedia.ErrUnsupported, err)
		}
		return nil, err
	}
	v := &videoEngine{
		VideoPlayer: p,
		id:          vivaVideoPlayerID.Add(1),
		group:       g,
	}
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

func (v *videoEngine) State() (hostmedia.State, error) {
	state, err := v.VideoPlayer.State()
	if state == services.VideoEnded || state == services.VideoFailed {
		v.playing.Store(false)
	}
	return hostmedia.State(state), err
}

func (v *videoEngine) Playing() bool {
	if !v.playing.Load() {
		return false
	}
	state, _ := v.VideoPlayer.State()
	if state == services.VideoEnded || state == services.VideoFailed {
		v.playing.Store(false)
		return false
	}
	return true
}

func (v *videoEngine) Play() {
	v.playing.Store(true)
	v.VideoPlayer.Play()
}

func (v *videoEngine) Pause() {
	v.playing.Store(false)
	v.VideoPlayer.Pause()
}

func (v *videoEngine) Interval() time.Duration {
	return time.Second / 60
}

func (v *videoEngine) Frame() (hostmedia.Picture, bool, bool) {
	f, ok := v.VideoPlayer.Frame()
	if !ok {
		return hostmedia.Picture{}, false, false
	}
	changed := v.sequence != f.Sequence
	if !changed && v.picture.ID != 0 {
		if f.Native != nil {
			f.Native.Release()
		}
		return v.picture, false, true
	}
	v.releaseFrame()
	v.nativeFrame = f.Native
	v.sequence = f.Sequence
	token := vivaVideoFrameToken.Add(1)
	if token == 0 {
		token = vivaVideoFrameToken.Add(1)
	}
	v.frameToken = token
	entry := videoFrameEntry{
		native: f.Native,
		width:  f.Width,
		height: f.Height,
	}
	if f.Native == nil && len(f.RGBA) > 0 {
		entry.rgba = append([]byte(nil), f.RGBA...)
	}
	v.group.mu.Lock()
	if !v.group.closed {
		v.group.frames[token] = entry
	}
	v.group.mu.Unlock()
	v.picture = hostmedia.Picture{
		Handle: token,
		ID:     v.id,
		W:      f.Width,
		H:      f.Height,
	}
	return v.picture, changed, true
}

func (v *videoEngine) releaseFrame() {
	if v.frameToken != 0 {
		v.group.mu.Lock()
		delete(v.group.frames, v.frameToken)
		v.group.mu.Unlock()
		v.frameToken = 0
	}
	if v.nativeFrame != nil {
		v.nativeFrame.Release()
		v.nativeFrame = nil
	}
}

func (v *videoEngine) Close() error {
	v.once.Do(func() {
		v.playing.Store(false)
		v.group.mu.Lock()
		delete(v.group.players, v)
		v.group.mu.Unlock()
		v.VideoPlayer.SetWake(nil)
		v.releaseFrame()
		v.picture = hostmedia.Picture{}
		v.closeErr = v.VideoPlayer.Close()
	})
	return v.closeErr
}

func (g *videoGroup) retainFrame(token uintptr) (videoFrameEntry, bool) {
	if g == nil || token == 0 {
		return videoFrameEntry{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return videoFrameEntry{}, false
	}
	entry, ok := g.frames[token]
	if !ok {
		return videoFrameEntry{}, false
	}
	if entry.native != nil {
		entry.native = entry.native.Retain()
	}
	return entry, true
}

func (g *videoGroup) close() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.closed = true
	players := make([]*videoEngine, 0, len(g.players))
	for p := range g.players {
		players = append(players, p)
	}
	clear(g.frames)
	g.mu.Unlock()
	for _, p := range players {
		_ = p.Close()
	}
}

func (a *Adapter) resolveVideoTexture(l label) (gpu.Texture, bool, error) {
	if a.videoTextures == nil {
		a.videoTextures = make(map[uint64]*videoTexture)
	}
	vt := a.videoTextures[l.textureID]
	if vt != nil && vt.texture != 0 && vt.version == l.textureVersion && vt.handle == l.textureHandle {
		vt.used = a.pictureClock
		return vt.texture, true, nil
	}
	group := a.root().videos
	entry, ok := group.retainFrame(l.textureHandle)
	if !ok {
		if vt != nil && vt.texture != 0 {
			vt.used = a.pictureClock
			return vt.texture, true, nil
		}
		return 0, false, nil
	}
	if entry.native != nil {
		defer entry.native.Release()
	}

	if vt == nil {
		vt = &videoTexture{}
		a.videoTextures[l.textureID] = vt
	}

	// Fast path: direct GPU upload into a retained GL_TEXTURE_2D handle.
	if entry.native != nil {
		if dyn, ok := a.device.(gpu.DynamicTextureGLES); ok {
			if vt.texture == 0 || !vt.dynamic {
				if vt.texture != 0 {
					a.device.DeleteGLES(vt.texture)
					vt.texture = 0
				}
				tex, err := dyn.CreateTextureGLES()
				if err != nil {
					return 0, false, err
				}
				vt.texture = tex
				vt.dynamic = true
			}
			if entry.native.UploadGL(uint32(vt.texture)) {
				vt.handle = l.textureHandle
				vt.version = l.textureVersion
				vt.used = a.pictureClock
				return vt.texture, true, nil
			}
		}
	}

	// Fallback path: upload premultiplied RGBA pixels through UploadGLES.
	w, h := entry.width, entry.height
	if w <= 0 {
		w = l.textureW
	}
	if h <= 0 {
		h = l.textureH
	}
	rgba := entry.rgba
	if len(rgba) == 0 && entry.native != nil {
		rgba = entry.native.CopyRGBA(nil)
	}
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		if vt.texture != 0 {
			vt.used = a.pictureClock
			return vt.texture, true, nil
		}
		return 0, false, nil
	}
	tex, err := a.device.UploadGLES(host.Pixels{
		Bytes:  rgba[:w*h*4],
		Width:  w,
		Height: h,
		Stride: w * 4,
		Format: host.RGBA,
	})
	if err != nil {
		return 0, false, fmt.Errorf("viva video texture %d: %w", l.textureID, err)
	}
	if vt.texture != 0 {
		a.device.DeleteGLES(vt.texture)
	}
	vt.texture = tex
	vt.dynamic = false
	vt.handle = l.textureHandle
	vt.version = l.textureVersion
	vt.used = a.pictureClock
	return vt.texture, true, nil
}

func (a *Adapter) trimVideoTextures() {
	if len(a.videoTextures) == 0 {
		return
	}
	live := make(map[uint64]bool, len(a.videoTextures))
	for _, l := range a.labels {
		if l.textureID != 0 {
			live[l.textureID] = true
		}
	}
	for id, vt := range a.videoTextures {
		if !live[id] && vt.used < a.pictureClock {
			if vt.texture != 0 {
				a.discarded = append(a.discarded, vt.texture)
			}
			delete(a.videoTextures, id)
		}
	}
}
