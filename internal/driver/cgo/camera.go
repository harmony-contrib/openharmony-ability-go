//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "camera_bridge.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

var cameraIDs atomic.Uint64
var cameraWakes sync.Map // uint64 -> *nativeCamera; no Go pointers retained by C

type nativeCamera struct {
	mu       sync.Mutex
	p        *Platform
	id       uint64
	native   *C.OHAbility_Camera
	closed   bool
	wake     func()
	width    int
	height   int
	sequence uint64
	latest   services.CameraFrame
}

func (p *Platform) OpenCamera(opts services.CameraOptions) (services.CameraSession, error) {
	p.cameraMu.Lock()
	if p.camerasClosed {
		p.cameraMu.Unlock()
		return nil, host.ErrClosed
	}
	id := cameraIDs.Add(1)
	cam := &nativeCamera{p: p, id: id}
	if p.cameras == nil {
		p.cameras = make(map[*nativeCamera]bool)
	}
	p.cameras[cam] = true
	p.cameraMu.Unlock()

	cameraWakes.Store(id, cam)
	cOpts := C.OHAbility_CameraOptions{
		front:         C.bool(opts.Front),
		target_width:  C.int32_t(opts.TargetWidth),
		target_height: C.int32_t(opts.TargetHeight),
	}
	var native *C.OHAbility_Camera
	if rc := C.og_camera_open(&cOpts, C.uintptr_t(id), &native); rc != 0 {
		cameraWakes.Delete(id)
		p.cameraMu.Lock()
		delete(p.cameras, cam)
		p.cameraMu.Unlock()
		return nil, pluginError(int(rc), "camera open")
	}
	var w, h C.int32_t
	C.OHAbility_CameraSize(native, &w, &h)
	cam.mu.Lock()
	cam.native = native
	cam.width, cam.height = int(w), int(h)
	closed := cam.closed
	cam.mu.Unlock()
	if closed {
		C.OHAbility_CameraClose(native)
		cameraWakes.Delete(id)
		p.cameraMu.Lock()
		delete(p.cameras, cam)
		p.cameraMu.Unlock()
		return nil, host.ErrClosed
	}
	return cam, nil
}

//export GoAbilityCameraWake
func GoAbilityCameraWake(id C.uintptr_t) {
	if value, ok := cameraWakes.Load(uint64(id)); ok {
		value.(*nativeCamera).onFrameAvailable()
	}
}

func (c *nativeCamera) onFrameAvailable() {
	c.mu.Lock()
	if c.closed || c.native == nil {
		c.mu.Unlock()
		return
	}
	native := c.native
	wake := c.wake
	c.mu.Unlock()

	var raw *C.OHAbility_CameraFrame
	if rc := C.OHAbility_CameraAcquireFrame(native, &raw); rc != 0 || raw == nil {
		return
	}
	var w, h C.int32_t
	C.OHAbility_CameraFrameSize(raw, &w, &h)
	nf := &nativeCameraFrame{frame: raw, width: int(w), height: int(h)}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		nf.Release()
		return
	}
	old := c.latest.Native
	c.sequence++
	c.latest = services.CameraFrame{
		Width:    int(w),
		Height:   int(h),
		Native:   nf,
		Sequence: c.sequence,
	}
	wake = c.wake
	c.mu.Unlock()

	if old != nil {
		old.Release()
	}
	if wake != nil {
		wake()
	}
}

func (c *nativeCamera) SetWake(fn func()) {
	c.mu.Lock()
	c.wake = fn
	c.mu.Unlock()
}

func (c *nativeCamera) Size() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.width, c.height
}

func (c *nativeCamera) Frame() (services.CameraFrame, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.latest.Native == nil {
		return services.CameraFrame{}, false
	}
	f := c.latest
	f.Native = f.Native.Retain()
	return f, true
}

func (c *nativeCamera) TakePhoto(outputPath string) error {
	if outputPath == "" || strings.ContainsRune(outputPath, 0) {
		return fmt.Errorf("ability: invalid camera photo path")
	}
	c.mu.Lock()
	if c.closed || c.native == nil {
		c.mu.Unlock()
		return host.ErrClosed
	}
	native := c.native
	c.mu.Unlock()

	cPath := C.CString(outputPath)
	defer C.free(unsafe.Pointer(cPath))
	return pluginError(int(C.OHAbility_CameraTakePhoto(native, cPath, 5000)), "camera take photo")
}

func (c *nativeCamera) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.wake = nil
	native := c.native
	c.native = nil
	old := c.latest.Native
	c.latest = services.CameraFrame{}
	c.mu.Unlock()

	cameraWakes.Delete(c.id)
	c.p.cameraMu.Lock()
	delete(c.p.cameras, c)
	c.p.cameraMu.Unlock()

	if old != nil {
		old.Release()
	}
	if native != nil {
		C.OHAbility_CameraClose(native)
	}
	return nil
}

func (p *Platform) closeCameras() {
	p.cameraMu.Lock()
	p.camerasClosed = true
	list := make([]*nativeCamera, 0, len(p.cameras))
	for c := range p.cameras {
		list = append(list, c)
	}
	p.cameraMu.Unlock()
	for _, c := range list {
		_ = c.Close()
	}
}

type nativeCameraFrame struct {
	mu     sync.Mutex
	frame  *C.OHAbility_CameraFrame
	width  int
	height int
}

func (f *nativeCameraFrame) Retain() services.CameraNativeFrame {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return &nativeCameraFrame{}
	}
	C.OHAbility_CameraFrameRetain(f.frame)
	return &nativeCameraFrame{frame: f.frame, width: f.width, height: f.height}
}

func (f *nativeCameraFrame) Release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame != nil {
		C.OHAbility_CameraFrameRelease(f.frame)
		f.frame = nil
	}
}

func (f *nativeCameraFrame) Size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.width, f.height
}

func (f *nativeCameraFrame) CopyRGBA(dst []byte) []byte {
	f.mu.Lock()
	if f.frame == nil {
		f.mu.Unlock()
		return nil
	}
	var out C.OHAbility_CameraRGBA
	rc := C.OHAbility_CameraFrameCopyRGBA(f.frame, &out)
	f.mu.Unlock()
	if rc != 0 || out.rgba == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(out.rgba))
	if out.length > 8192*8192*4 {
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

func (f *nativeCameraFrame) ImportGL() (services.VideoGLFrame, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.frame == nil {
		return nil, host.ErrClosed
	}
	var view *C.OHAbility_CameraGLFrame
	if rc := C.OHAbility_CameraFrameImportGL(f.frame, &view); rc != 0 {
		return nil, fmt.Errorf("ability: import camera texture (%d)", int(rc))
	}
	var info C.OHAbility_CameraGLFrameInfo
	C.OHAbility_CameraGLFrameGetInfo(view, &info)
	return &nativeCameraGLFrame{view: view, info: services.VideoGLFrameInfo{
		Texture: uint32(info.texture), Target: uint32(info.target), Width: int(info.width), Height: int(info.height),
		Rotation: int(info.rotation), Flip: int(info.flip), Transfer: int(info.transfer), Gamut: int(info.gamut),
		CropX: float32(info.crop_x), CropY: float32(info.crop_y), RangeOffset: float32(info.range_offset), RangeScale: float32(info.range_scale),
	}}, nil
}

type nativeCameraGLFrame struct {
	mu   sync.Mutex
	view *C.OHAbility_CameraGLFrame
	info services.VideoGLFrameInfo
}

func (f *nativeCameraGLFrame) Info() services.VideoGLFrameInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.view == nil {
		return services.VideoGLFrameInfo{}
	}
	return f.info
}

func (f *nativeCameraGLFrame) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.view == nil {
		return nil
	}
	rc := C.OHAbility_CameraGLFrameRelease(f.view)
	if rc == C.OH_ABILITY_ERROR_NOT_READY {
		return host.ErrSurfaceLost
	}
	f.view = nil
	if rc != 0 {
		return fmt.Errorf("ability: release camera texture (%d)", int(rc))
	}
	return nil
}

var _ services.Camera = (*Platform)(nil)
