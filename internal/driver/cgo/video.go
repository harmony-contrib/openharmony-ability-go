//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "video_bridge.h"
*/
import "C"

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

var videoIDs atomic.Uint64
var videoWakes sync.Map // uint64 -> *nativeVideo; no Go pointers retained by C

type videoControls struct {
	flags                uint
	playing, loop, muted bool
	rate, volume         float64
	seek                 time.Duration
}

const (
	videoPlay uint = 1 << iota
	videoLoop
	videoRate
	videoVolume
	videoSeek
)

type nativeVideo struct {
	mu                 sync.Mutex
	p                  *Platform
	id                 uint64
	closed             bool
	wake               func()
	signal             chan struct{}
	done               chan struct{}
	controls           videoControls
	frame              services.VideoFrame
	state              services.VideoState
	err                error
	width, height      int
	position, duration time.Duration
}

func (p *Platform) OpenVideo(source services.VideoSource) (services.VideoPlayer, error) {
	if len(source.Data) > 512<<20 || strings.ContainsRune(source.URL+source.Path, 0) {
		return nil, fmt.Errorf("ability: invalid video source")
	}
	if len(source.Data) == 0 && source.Path == "" {
		u, err := url.Parse(source.URL)
		if err != nil || u == nil || u.Scheme != "file" && u.Scheme != "https" && u.Scheme != "http" {
			return nil, fmt.Errorf("ability: unsupported video URL")
		}
		if u.Scheme == "file" {
			path, err := nativeFilePath(source.URL)
			if err != nil {
				return nil, err
			}
			source.Path = path
		}
	}
	v := &nativeVideo{p: p, id: videoIDs.Add(1), signal: make(chan struct{}, 1), done: make(chan struct{}), controls: videoControls{rate: 1, volume: 1}}
	// Copy before returning: callers may free/modify their input after Open.
	source.Data = append([]byte(nil), source.Data...)
	p.videoMu.Lock()
	if p.videosClosed {
		p.videoMu.Unlock()
		return nil, host.ErrClosed
	}
	if p.videos == nil {
		p.videos = make(map[*nativeVideo]bool)
	}
	p.videos[v] = true
	p.videoMu.Unlock()
	videoWakes.Store(v.id, v)
	go v.run(source)
	return v, nil
}

//export GoAbilityVideoWake
func GoAbilityVideoWake(id C.uintptr_t) {
	if value, ok := videoWakes.Load(uint64(id)); ok {
		value.(*nativeVideo).notify()
	}
}
func (v *nativeVideo) notify() {
	select {
	case v.signal <- struct{}{}:
	default:
	}
}
func (v *nativeVideo) fail(err error) {
	v.mu.Lock()
	v.err = err
	v.state = services.VideoFailed
	wake := v.wake
	closed := v.closed
	v.mu.Unlock()
	if !closed && wake != nil {
		wake()
	}
}
func (v *nativeVideo) run(source services.VideoSource) {
	defer close(v.done)
	defer videoWakes.Delete(v.id)
	defer func() { v.p.videoMu.Lock(); delete(v.p.videos, v); v.p.videoMu.Unlock() }()
	a := new(cArena)
	s := C.OHAbility_VideoSource{url: a.str(source.URL), path: a.str(source.Path), length: C.size_t(len(source.Data))}
	if len(source.Data) > 0 {
		s.data = a.bytes(source.Data).data
	}
	if a.err != nil {
		a.free()
		v.fail(a.err)
		return
	}
	var native *C.OHAbility_Video
	rc := C.og_video_open(&s, C.uintptr_t(v.id), &native)
	a.free()
	source.Data = nil
	if rc != 0 {
		v.fail(fmt.Errorf("ability: video open (%d)", int(rc)))
		return
	}
	defer C.OHAbility_VideoClose(native)
	defer func() {
		v.mu.Lock()
		frame := v.frame.Native
		v.frame = services.VideoFrame{}
		v.mu.Unlock()
		if frame != nil {
			frame.Release()
		}
	}()
	v.notify()
	for range v.signal {
		v.mu.Lock()
		closed := v.closed
		v.mu.Unlock()
		if closed {
			return
		}
		var state C.OHAbility_VideoStatus
		if rc = C.OHAbility_VideoGetStatus(native, &state); rc != 0 {
			v.fail(fmt.Errorf("ability: video status (%d)", int(rc)))
			continue
		}
		if state.state == 4 {
			v.fail(fmt.Errorf("ability: video playback (%d)", int(state.error)))
			continue
		}
		if state.state != 0 {
			v.mu.Lock()
			c := v.controls
			v.controls.flags = 0
			v.mu.Unlock()
			// A coalesced Pause+Seek must stop playback before requesting the
			// paused frame. Pausing after Seek can discard its newly decoded
			// picture. Resuming still follows Seek, so it starts at the target.
			if c.flags&videoPlay != 0 && !c.playing {
				c.flags &^= videoPlay
				if code := C.OHAbility_VideoPlay(native, false); code != 0 {
					v.fail(fmt.Errorf("ability: video pause (%d)", int(code)))
				}
			}
			checks := []struct {
				flag uint
				call func() C.int
			}{
				{videoLoop, func() C.int { return C.OHAbility_VideoSetLoop(native, C.bool(c.loop)) }},
				{videoRate, func() C.int { return C.OHAbility_VideoSetRate(native, C.double(c.rate)) }},
				{videoVolume, func() C.int {
					vol := c.volume
					if c.muted {
						vol = 0
					}
					return C.OHAbility_VideoSetVolume(native, C.double(vol))
				}},
				{videoSeek, func() C.int { return C.OHAbility_VideoSeek(native, C.int32_t(c.seek/time.Millisecond)) }},
				{videoPlay, func() C.int { return C.OHAbility_VideoPlay(native, C.bool(c.playing)) }},
			}
			for _, check := range checks {
				if c.flags&check.flag != 0 {
					if code := check.call(); code != 0 {
						v.fail(fmt.Errorf("ability: video command %d (%d)", check.flag, int(code)))
					}
				}
			}
		}
		var latest services.VideoFrame
		for count := 0; count < 8; count++ {
			var frame *C.OHAbility_VideoNativeFrame
			code := C.OHAbility_VideoAcquireFrame(native, &frame)
			if code == 1 {
				break
			}
			if code != 0 {
				v.fail(fmt.Errorf("ability: video frame (%d)", int(code)))
				break
			}
			var w, h C.int32_t
			code = C.OHAbility_VideoNativeFrameSize(frame, &w, &h)
			if code != 0 || w < 1 || h < 1 || w > 4096 || h > 4096 {
				C.OHAbility_VideoNativeFrameRelease(frame)
				v.fail(fmt.Errorf("ability: invalid native video frame"))
				break
			}
			if latest.Native != nil {
				latest.Native.Release()
			}
			latest = services.VideoFrame{Width: int(w), Height: int(h), Native: &nativeVideoFrame{frame: frame, owner: v}}

			if count == 7 {
				v.notify()
			}
		}
		v.mu.Lock()
		if v.closed {
			v.mu.Unlock()
			if latest.Native != nil {
				latest.Native.Release()
			}
			return
		}
		changed := v.state != services.VideoState(state.state)
		if v.err == nil {
			v.state = services.VideoState(state.state)
		}
		v.width, v.height = int(state.width), int(state.height)
		v.duration = time.Duration(max(0, int64(state.duration_ms))) * time.Millisecond
		v.position = time.Duration(max(0, int64(state.position_ms))) * time.Millisecond
		var retired services.VideoNativeFrame
		if latest.Native != nil {
			retired = v.frame.Native
			latest.Sequence = v.frame.Sequence + 1
			v.frame = latest
			v.width, v.height = latest.Width, latest.Height
			changed = true
		}
		wake := v.wake
		closed = v.closed
		v.mu.Unlock()
		if retired != nil {
			retired.Release()
		}
		if changed && !closed && wake != nil {
			wake()
		}
	}
}
func (v *nativeVideo) SetWake(wake func()) {
	v.mu.Lock()
	if !v.closed {
		v.wake = wake
	} else {
		wake = nil
	}
	v.mu.Unlock()
	if wake != nil {
		wake()
	}
}
func (v *nativeVideo) Frame() (services.VideoFrame, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed || v.frame.Native == nil {
		return services.VideoFrame{}, false
	}
	frame := v.frame
	frame.Native = frame.Native.Retain()
	return frame, frame.Native != nil
}
func (v *nativeVideo) State() (services.VideoState, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return services.VideoEnded, v.err
	}
	return v.state, v.err
}
func (v *nativeVideo) Size() (int, int)        { v.mu.Lock(); defer v.mu.Unlock(); return v.width, v.height }
func (v *nativeVideo) Duration() time.Duration { v.mu.Lock(); defer v.mu.Unlock(); return v.duration }
func (v *nativeVideo) Position() time.Duration { v.mu.Lock(); defer v.mu.Unlock(); return v.position }
func (v *nativeVideo) change(flag uint, fn func(*videoControls)) {
	v.mu.Lock()
	if !v.closed {
		fn(&v.controls)
		v.controls.flags |= flag
	}
	v.mu.Unlock()
	v.notify()
}
func (v *nativeVideo) Play()  { v.change(videoPlay, func(c *videoControls) { c.playing = true }) }
func (v *nativeVideo) Pause() { v.change(videoPlay, func(c *videoControls) { c.playing = false }) }
func (v *nativeVideo) Seek(d time.Duration) {
	if d < 0 || d/time.Millisecond > math.MaxInt32 {
		v.fail(fmt.Errorf("ability: invalid video seek"))
		return
	}
	v.change(videoSeek, func(c *videoControls) { c.seek = d })
}
func (v *nativeVideo) SetLoop(loop bool) {
	v.change(videoLoop, func(c *videoControls) { c.loop = loop })
}
func (v *nativeVideo) SetRate(rate float64) {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < .125 || rate > 4 {
		v.fail(fmt.Errorf("ability: video rate must be 0.125..4"))
		return
	}
	v.change(videoRate, func(c *videoControls) { c.rate = rate })
}
func (v *nativeVideo) SetVolume(volume float64) {
	if math.IsNaN(volume) || math.IsInf(volume, 0) || volume < 0 || volume > 1 {
		v.fail(fmt.Errorf("ability: invalid video volume"))
		return
	}
	v.change(videoVolume, func(c *videoControls) { c.volume = volume })
}
func (v *nativeVideo) SetMuted(muted bool) {
	v.change(videoVolume, func(c *videoControls) { c.muted = muted })
}
func (v *nativeVideo) Close() error {
	v.mu.Lock()
	v.closed = true
	v.wake = nil
	v.mu.Unlock()
	v.notify()
	<-v.done
	return nil
}
func (p *Platform) closeVideos() {
	p.videoMu.Lock()
	p.videosClosed = true
	var all []*nativeVideo
	for v := range p.videos {
		all = append(all, v)
	}
	p.videoMu.Unlock()
	for _, v := range all {
		_ = v.Close()
	}
}

// Each Go wrapper owns exactly one C reference. The buffer never retains a Go
// pointer, and renderer/capture access cannot race with release of this lease.
type nativeVideoFrame struct {
	mu    sync.Mutex
	frame *C.OHAbility_VideoNativeFrame
	owner *nativeVideo
}

func (f *nativeVideoFrame) Retain() services.VideoNativeFrame {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return nil
	}
	C.OHAbility_VideoNativeFrameRetain(f.frame)
	return &nativeVideoFrame{frame: f.frame, owner: f.owner}
}
func (f *nativeVideoFrame) Release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame != nil {
		C.OHAbility_VideoNativeFrameRelease(f.frame)
		f.frame = nil
	}
}
func (f *nativeVideoFrame) CopyRGBA(dst []byte) []byte {
	f.mu.Lock()
	if f.frame == nil {
		f.mu.Unlock()
		return nil
	}
	var out C.OHAbility_VideoFrame
	rc := C.OHAbility_VideoNativeFrameCopyRGBA(f.frame, &out)
	// out owns its pixels; release the lease lock before reporting to the player.
	// Frame takes the player lock before retaining a lease, in the opposite order.
	f.mu.Unlock()
	if rc != 0 {
		f.owner.fail(fmt.Errorf("ability: video pixel conversion (%d)", int(rc)))
		return nil
	}
	defer C.free(unsafe.Pointer(out.rgba))
	if out.rgba == nil || out.length > 4096*4096*4 {
		return nil
	}
	n := int(out.length)
	if cap(dst) < n {
		dst = make([]byte, n)
	} else {
		dst = dst[:n]
	}
	copy(dst, unsafe.Slice((*byte)(unsafe.Pointer(out.rgba)), n))
	return dst
}
func (f *nativeVideoFrame) UploadGL(texture uint32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frame != nil && C.OHAbility_VideoNativeFrameUploadGL(f.frame, C.uint32_t(texture)) == 0
}

func (f *nativeVideoFrame) ColorInfo() (services.VideoColorInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return services.VideoColorInfo{}, host.ErrClosed
	}
	var info C.OHAbility_VideoColorInfo
	if rc := C.OHAbility_VideoNativeFrameGetColorInfo(f.frame, &info); rc != 0 {
		return services.VideoColorInfo{}, pluginError(int(rc), "video color metadata")
	}
	return services.VideoColorInfo{Transfer: int(info.transfer), Gamut: int(info.gamut)}, nil
}

func (f *nativeVideoFrame) UploadExtendedGL(texture uint32, referenceWhiteNits, hlgPeakNits float32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return host.ErrClosed
	}
	options := C.OHAbility_VideoGLUploadOptions{output: C.OH_ABILITY_VIDEO_GL_EXTENDED_SRGB,
		reference_white_nits: C.float(referenceWhiteNits), hlg_peak_nits: C.float(hlgPeakNits)}
	return pluginError(int(C.OHAbility_VideoNativeFrameUploadGLWithOptions(f.frame, C.uint32_t(texture), &options)), "extended video upload")
}

func (f *nativeVideoFrame) ImportGL() (services.VideoGLFrame, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return nil, host.ErrClosed
	}
	var view *C.OHAbility_VideoGLFrame
	if rc := C.OHAbility_VideoNativeFrameImportGL(f.frame, &view); rc != 0 {
		return nil, fmt.Errorf("ability: import decoder texture (%d)", int(rc))
	}
	var info C.OHAbility_VideoGLFrameInfo
	C.OHAbility_VideoGLFrameGetInfo(view, &info)
	return &nativeVideoGLFrame{view: view, info: services.VideoGLFrameInfo{
		Texture: uint32(info.texture), Target: uint32(info.target), Width: int(info.width), Height: int(info.height),
		Rotation: int(info.rotation), Flip: int(info.flip), Transfer: int(info.transfer), Gamut: int(info.gamut),
		CropX: float32(info.crop_x), CropY: float32(info.crop_y), RangeOffset: float32(info.range_offset), RangeScale: float32(info.range_scale),
	}}, nil
}

type nativeVideoGLFrame struct {
	mu   sync.Mutex
	view *C.OHAbility_VideoGLFrame
	info services.VideoGLFrameInfo
}

func (f *nativeVideoGLFrame) Info() services.VideoGLFrameInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.view == nil {
		return services.VideoGLFrameInfo{}
	}
	return f.info
}

func (f *nativeVideoGLFrame) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.view == nil {
		return nil
	}
	rc := C.OHAbility_VideoGLFrameRelease(f.view)
	if rc == C.OH_ABILITY_ERROR_NOT_READY {
		return host.ErrSurfaceLost
	}
	f.view = nil
	if rc != 0 {
		return fmt.Errorf("ability: release decoder texture (%d)", int(rc))
	}
	return nil
}

var _ services.VideoGLImporter = (*nativeVideoFrame)(nil)
var _ services.VideoColorMetadata = (*nativeVideoFrame)(nil)
var _ services.VideoExtendedUploader = (*nativeVideoFrame)(nil)
