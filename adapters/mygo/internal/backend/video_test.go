//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/backend/media"
	"github.com/egoist/mygo/backend/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type videoFixture struct {
	services.VideoPlayer
	frame      services.VideoFrame
	closes     atomic.Int32
	wakeClears atomic.Int32
}

func (v *videoFixture) Frame() (services.VideoFrame, bool)  { return v.frame, true }
func (v *videoFixture) State() (services.VideoState, error) { return services.VideoReady, nil }
func (v *videoFixture) Close() error                        { v.closes.Add(1); return nil }
func (v *videoFixture) SetWake(fn func()) {
	if fn == nil {
		v.wakeClears.Add(1)
	}
}

type videoServiceFixture struct {
	open func(services.VideoSource) (services.VideoPlayer, error)
}

func (v videoServiceFixture) OpenVideo(s services.VideoSource) (services.VideoPlayer, error) {
	return v.open(s)
}
func TestVideoFramesAndGroupDisposal(t *testing.T) {
	p := &videoFixture{frame: services.VideoFrame{Width: 2, Height: 1, RGBA: []byte{255, 0, 0, 255, 0, 0, 255, 255}, Sequence: 1}}
	g := &videoGroup{players: map[*videoEngine]bool{}, native: videoServiceFixture{func(s services.VideoSource) (services.VideoPlayer, error) {
		if s.Path != "/movie.mp4" {
			t.Fatal(s)
		}
		return p, nil
	}}}
	e, err := g.open(media.Source{Path: "/movie.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	picture, changed, ok := e.Frame(time.Time{})
	if !changed || !ok || picture.W != 2 || picture.H != 1 || e.Interval() != 0 {
		t.Fatal(picture, changed, ok)
	}
	pixels := picture.RGBA(nil)
	pixels[0] = 0
	if p.frame.RGBA[0] != 255 {
		t.Fatal("frame data escaped mutable")
	}
	if _, changed, ok = e.Frame(time.Time{}); changed || !ok {
		t.Fatal("same frame republished")
	}
	p.frame = services.VideoFrame{Width: 1, Height: 1, RGBA: []byte{0, 255, 0, 255}, Sequence: 2}
	if _, changed, ok = e.Frame(time.Time{}); !changed || !ok {
		t.Fatal("new frame not published")
	}
	if state, err := e.State(); state != media.Ready || err != nil {
		t.Fatal(state, err)
	}
	g.close()
	g.close()
	_ = e.Close()
	if p.closes.Load() != 1 || p.wakeClears.Load() != 1 {
		t.Fatal("player not released exactly once")
	}
	if _, err = g.open(media.Source{}); !errors.Is(err, host.ErrClosed) {
		t.Fatal(err)
	}
}
func TestVideoOpenRacingDisposalReleasesLatePlayer(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	p := new(videoFixture)
	g := &videoGroup{players: map[*videoEngine]bool{}, native: videoServiceFixture{func(services.VideoSource) (services.VideoPlayer, error) { close(entered); <-release; return p, nil }}}
	result := make(chan error, 1)
	go func() { _, err := g.open(media.Source{}); result <- err }()
	<-entered
	g.close()
	close(release)
	if err := <-result; !errors.Is(err, host.ErrClosed) {
		t.Fatal(err)
	}
	if p.closes.Load() != 1 {
		t.Fatal("late player leaked")
	}
}

type videoLease struct {
	refs, uploads, copies *atomic.Int32
	released              bool
}

func (v *videoLease) Retain() services.VideoNativeFrame {
	v.refs.Add(1)
	return &videoLease{refs: v.refs, uploads: v.uploads, copies: v.copies}
}
func (v *videoLease) Release() {
	if v.released {
		panic("double release")
	}
	v.released = true
	v.refs.Add(-1)
}
func (v *videoLease) CopyRGBA(dst []byte) []byte {
	if v.released {
		panic("copy after release")
	}
	v.copies.Add(1)
	return append(dst[:0], 255, 0, 0, 255)
}
func (v *videoLease) UploadGL(texture uint32) bool {
	if v.released {
		panic("upload after release")
	}
	v.uploads.Add(1)
	return texture == 7
}

type leasedVideo struct {
	videoFixture
	native *videoLease
}

type importVideoLease struct {
	*videoLease
	fail  error
	views *atomic.Int32
}

func (v *importVideoLease) Retain() services.VideoNativeFrame {
	return &importVideoLease{videoLease: v.videoLease.Retain().(*videoLease), fail: v.fail, views: v.views}
}
func (v *importVideoLease) ImportGL() (services.VideoGLFrame, error) {
	if v.fail != nil {
		return nil, v.fail
	}
	v.views.Add(1)
	return &importedVideoView{views: v.views}, nil
}

type importedVideoView struct {
	views    *atomic.Int32
	released bool
}

func (*importedVideoView) Info() services.VideoGLFrameInfo {
	return services.VideoGLFrameInfo{Texture: 13, Target: 0x8D65, Width: 2, Height: 1, CropX: 1, CropY: 1, RangeScale: 1, Transfer: 1, Gamut: 1}
}
func (v *importedVideoView) Release() error {
	if v.released {
		panic("double view release")
	}
	v.released = true
	v.views.Add(-1)
	return nil
}

func TestVideoSamplerRetainsFrameAcrossEngineRetirement(t *testing.T) {
	refs, uploads, copies, views := new(atomic.Int32), new(atomic.Int32), new(atomic.Int32), new(atomic.Int32)
	refs.Store(1)
	source := &importVideoLease{videoLease: &videoLease{refs: refs, uploads: uploads, copies: copies}, views: views}
	g := &videoGroup{frames: map[uintptr]services.VideoNativeFrame{42: source}}
	view := g.sample(42)
	if view == nil || view.Texture != 13 || view.Transfer != 1 || view.Gamut != 1 || refs.Load() != 2 || views.Load() != 1 || copies.Load() != 0 {
		t.Fatal(view, refs.Load(), views.Load())
	}
	delete(g.frames, 42)
	source.Release()
	if g.sample(42) != nil || !view.Copy2D(7) || refs.Load() != 1 || uploads.Load() != 1 {
		t.Fatal("owned view lost when engine retired")
	}
	if err := view.Release(); err != nil || refs.Load() != 0 || views.Load() != 0 {
		t.Fatal(err, refs.Load(), views.Load())
	}
}

func TestVideoSamplerImportFailureRetiresTemporaryLease(t *testing.T) {
	refs := new(atomic.Int32)
	refs.Store(1)
	source := &importVideoLease{videoLease: &videoLease{refs: refs}, views: new(atomic.Int32), fail: errors.New("no external texture")}
	g := &videoGroup{frames: map[uintptr]services.VideoNativeFrame{42: source}}
	if g.sample(42) != nil || refs.Load() != 1 {
		t.Fatal("failed import leaked a native frame")
	}
	source.Release()
}

func (v *leasedVideo) Frame() (services.VideoFrame, bool) {
	f := v.frame
	f.Native = v.native.Retain()
	return f, true
}
func TestVideoNativeLeaseLifetimeAndLazyCPUCopy(t *testing.T) {
	refs, uploads, copies := new(atomic.Int32), new(atomic.Int32), new(atomic.Int32)
	refs.Store(1)
	source := &videoLease{refs: refs, uploads: uploads, copies: copies}
	p := &leasedVideo{native: source}
	p.frame = services.VideoFrame{Width: 1, Height: 1, Sequence: 1}
	g := &videoGroup{players: map[*videoEngine]bool{}, native: videoServiceFixture{func(services.VideoSource) (services.VideoPlayer, error) { return p, nil }}}
	e, err := g.open(media.Source{})
	if err != nil {
		t.Fatal(err)
	}
	picture, changed, ok := e.Frame(time.Time{})
	if !ok || !changed || picture.Surface == nil || picture.Surface.Format != scene.SurfaceBGRA || !g.upload(picture.Surface.Native, 7) || copies.Load() != 0 || refs.Load() != 2 {
		t.Fatal(ok, changed, copies.Load(), refs.Load())
	}
	if _, changed, _ := e.Frame(time.Time{}); changed || refs.Load() != 2 {
		t.Fatal("unchanged frame lease leaked")
	}
	if got := picture.RGBA(nil); len(got) != 4 || copies.Load() != 1 {
		t.Fatal(got)
	}
	p.frame.Sequence = 2
	if _, changed, _ := e.Frame(time.Time{}); !changed || refs.Load() != 2 {
		t.Fatal("old lease not retired")
	}
	if g.upload(picture.Surface.Native, 7) {
		t.Fatal("retired token still resolves")
	}
	g.close()
	g.close()
	if refs.Load() != 1 || uploads.Load() != 1 {
		t.Fatal(refs.Load(), uploads.Load())
	}
	if len(g.frames) != 0 {
		t.Fatal("closed frame tokens retained")
	}
	source.Release()
	if refs.Load() != 0 {
		t.Fatal("lease leak")
	}
}
