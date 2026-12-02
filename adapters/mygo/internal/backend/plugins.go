//go:build mygo_host && !js

package mygo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	backend "github.com/egoist/mygo/host"
	"github.com/egoist/mygo/host/media"
	"github.com/egoist/mygo/host/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

var (
	_ backend.PluginBackend     = (*Adapter)(nil)
	_ backend.PluginViewSurface = (*window)(nil)
)

// PluginViewFactory constructs a native plugin view embedded in a window surface.
type PluginViewFactory func(id int, args []byte, h backend.WindowHandler) (backend.WebView, error)

// RegisterPlugin registers a Go/C plugin handler reachable via mygo.Native(name).
func (a *Adapter) RegisterPlugin(name string, h services.PluginHandler) {
	if name == "" {
		return
	}
	if a.customPlugins == nil {
		a.customPlugins = map[string]services.PluginHandler{}
	}
	if h == nil {
		delete(a.customPlugins, name)
		return
	}
	a.customPlugins[name] = h
}

// RegisterPluginView registers a view factory reachable via mygo.NewPluginView(win, viewType, args).
func (a *Adapter) RegisterPluginView(viewType string, factory PluginViewFactory) {
	if viewType == "" {
		return
	}
	if a.pluginViews == nil {
		a.pluginViews = map[string]PluginViewFactory{}
	}
	if factory == nil {
		delete(a.pluginViews, viewType)
		return
	}
	a.pluginViews[viewType] = factory
}

// EmitPluginEvent delivers a native plugin event on the serial executor.
func (a *Adapter) EmitPluginEvent(plugin, name string, data []byte) {
	payload := append([]byte(nil), data...)
	_ = a.session.Post(func() {
		if a.closed || a.pluginEvents == nil {
			return
		}
		a.pluginEvents(plugin, name, payload)
	})
}

// PluginCall routes a JSON method call to a registered plugin, the built-in
// camera plugin, or the platform's services.PluginHost.
func (a *Adapter) PluginCall(plugin, method string, args []byte, done func(result []byte, err error)) {
	argCopy := append([]byte(nil), args...)
	_ = a.session.Post(func() {
		if a.closed {
			if done != nil {
				done(nil, backend.ErrUnsupported)
			}
			return
		}
		res, err := a.dispatchPluginCall(plugin, method, argCopy)
		if done != nil {
			done(res, mapPluginError(err))
		}
	})
}

func (a *Adapter) dispatchPluginCall(plugin, method string, args []byte) ([]byte, error) {
	if h := a.customPlugins[plugin]; h != nil {
		return h.Call(method, args)
	}
	if plugin == "camera" {
		return a.cameraPluginCall(method, args)
	}
	if ph, ok := a.session.Platform().(services.PluginHost); ok {
		return ph.CallPlugin(plugin, method, args)
	}
	return nil, backend.ErrUnsupported
}

func mapPluginError(err error) error {
	if err == nil {
		return nil
	}
	var pe *services.PluginError
	if errors.As(err, &pe) {
		return &backend.PluginError{Code: pe.Code, Message: pe.Message}
	}
	if errors.Is(err, host.ErrUnsupported) {
		return backend.ErrUnsupported
	}
	return err
}

// OnPluginEvent registers the receiver for events emitted by native plugins.
func (a *Adapter) OnPluginEvent(fn func(plugin, name string, data []byte)) {
	a.pluginEvents = fn
	if !a.pluginWatched {
		if ph, ok := a.session.Platform().(services.PluginHost); ok {
			a.pluginWatched = true
			ph.WatchPluginEvents(func(plugin, name string, data []byte) {
				a.EmitPluginEvent(plugin, name, data)
			})
		}
	}
}

// NewPluginView creates an embedded plugin view (such as "camera" or a
// custom registered plugin view) on the window surface.
func (w *window) NewPluginView(viewType string, args []byte, h backend.WindowHandler) (backend.WebView, error) {
	if w.closed || w.a.closed {
		return nil, host.ErrClosed
	}
	w.a.nextPluginID++
	id := w.a.nextPluginID

	var view backend.WebView
	var err error
	if factory := w.a.pluginViews[viewType]; factory != nil {
		view, err = factory(id, append([]byte(nil), args...), h)
	} else if viewType == "camera" {
		view, err = w.newCameraPluginView(id, args)
	} else {
		return nil, backend.ErrUnsupported
	}
	if err != nil {
		return nil, mapPluginError(err)
	}
	if w.pluginViews == nil {
		w.pluginViews = map[int]backend.WebView{}
	}
	w.pluginViews[id] = view
	return view, nil
}

// ---- Built-in NDK Camera Plugin & External-Texture Preview View ----

type cameraPluginView struct {
	backend.WindowBase
	id       int
	w        *window
	session  services.CameraSession
	front    bool
	codes    bool
	mu       sync.Mutex
	closed   bool
	sequence uint64
	native   services.CameraNativeFrame
	token    uintptr
	picture  media.Picture
}

func (w *window) newCameraPluginView(id int, rawArgs []byte) (*cameraPluginView, error) {
	camSvc, ok := w.a.session.Platform().(services.Camera)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	var cfg struct {
		Front  bool `json:"front"`
		Codes  bool `json:"codes"`
		Width  int  `json:"width"`
		Height int  `json:"height"`
	}
	if len(rawArgs) > 0 {
		_ = json.Unmarshal(rawArgs, &cfg)
	}
	sess, err := camSvc.OpenCamera(services.CameraOptions{
		Front:        cfg.Front,
		TargetWidth:  cfg.Width,
		TargetHeight: cfg.Height,
	})
	if err != nil {
		return nil, err
	}
	w.a.ensureVideoGroup(nil)
	v := &cameraPluginView{
		id:      id,
		w:       w,
		session: sess,
		front:   cfg.Front,
		codes:   cfg.Codes,
	}
	sess.SetWake(func() {
		if !w.closed && !w.a.closed {
			w.RequestFrame()
		}
	})
	if w.a.cameras == nil {
		w.a.cameras = map[int]*cameraPluginView{}
	}
	w.a.cameras[id] = v
	return v, nil
}

func (v *cameraPluginView) ViewID() int                      { return v.id }
func (v *cameraPluginView) Focus()                           {}
func (v *cameraPluginView) TabInto(bool)                     {}
func (v *cameraPluginView) SetBackgroundColor(backend.Color) {}

// Frame retrieves the latest camera preview frame, publishing an external OES
// texture token in the shared GLES sampler table (with CPU RGBA fallback).
func (v *cameraPluginView) Frame() (media.Picture, bool, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed || v.session == nil {
		return media.Picture{}, false, false
	}
	f, ok := v.session.Frame()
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
	v.releaseFrameLocked()
	v.native = f.Native
	v.sequence = f.Sequence
	pic := media.Picture{W: f.Width, H: f.Height}
	if f.Native != nil {
		v.token = v.w.a.videos.registerCameraFrame(f.Native)
		pic.Surface = &scene.Surface{
			Format:   scene.SurfaceBGRA,
			Native:   v.token,
			NativeID: uint64(v.token),
		}
		pic.RGBA = f.Native.CopyRGBA
	} else if len(f.RGBA) > 0 {
		rgba := f.RGBA
		pic.RGBA = func(dst []byte) []byte {
			if cap(dst) < len(rgba) {
				dst = make([]byte, len(rgba))
			}
			dst = dst[:len(rgba)]
			copy(dst, rgba)
			return dst
		}
	}
	v.picture = pic
	return pic, changed, true
}

func (v *cameraPluginView) releaseFrameLocked() {
	if v.token != 0 && v.w != nil && v.w.a != nil && v.w.a.videos != nil {
		v.w.a.videos.unregisterCameraFrame(v.token)
	}
	v.token = 0
	if v.native != nil {
		v.native.Release()
		v.native = nil
	}
}

func (v *cameraPluginView) Close() {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return
	}
	v.closed = true
	v.releaseFrameLocked()
	v.picture = media.Picture{}
	sess := v.session
	v.session = nil
	v.mu.Unlock()

	if sess != nil {
		sess.SetWake(nil)
		_ = sess.Close()
	}
	if v.w != nil {
		delete(v.w.pluginViews, v.id)
		if v.w.a != nil {
			delete(v.w.a.cameras, v.id)
		}
	}
}

func (a *Adapter) closeCameras() {
	for _, cam := range a.cameras {
		cam.Close()
	}
	a.cameras = nil
}

func (a *Adapter) cameraPluginCall(method string, rawArgs []byte) ([]byte, error) {
	var req struct {
		ID int `json:"id"`
	}
	if len(rawArgs) > 0 {
		_ = json.Unmarshal(rawArgs, &req)
	}
	switch method {
	case "takePhoto":
		cam := a.cameras[req.ID]
		if cam == nil {
			return nil, &services.PluginError{Code: "notFound", Message: fmt.Sprintf("camera view %d not found", req.ID)}
		}
		cam.mu.Lock()
		sess := cam.session
		closed := cam.closed
		cam.mu.Unlock()
		if closed || sess == nil {
			return nil, &services.PluginError{Code: "closed", Message: "camera session closed"}
		}
		tmp, err := os.CreateTemp("", "mygo-camera-*.jpg")
		if err != nil {
			return nil, &services.PluginError{Code: "io", Message: err.Error()}
		}
		photoPath := filepath.Clean(tmp.Name())
		_ = tmp.Close()
		if err := sess.TakePhoto(photoPath); err != nil {
			_ = os.Remove(photoPath)
			return nil, &services.PluginError{Code: "captureFailed", Message: err.Error()}
		}
		return json.Marshal(struct {
			Path string `json:"path"`
		}{Path: photoPath})
	case "dispose":
		if cam := a.cameras[req.ID]; cam != nil {
			cam.Close()
		}
		return []byte("{}"), nil
	default:
		return nil, &services.PluginError{Code: "unknownMethod", Message: "camera: unknown method " + method}
	}
}
