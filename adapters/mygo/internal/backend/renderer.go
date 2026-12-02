//go:build mygo_host && !js

package mygo

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo/host/gles"
	"github.com/egoist/mygo/host/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

func (w *window) currentSurface() host.Surface {
	if w.closed || w.id < 0 {
		return host.Surface{WindowID: w.id}
	}
	if w.a != nil && w.a.mobileNavigationEnabled() {
		if active := w.a.activeMobileWindow(); active != nil {
			if active != w {
				return host.Surface{WindowID: w.id}
			}
			if w.a.session != nil {
				if surface := w.a.session.SurfaceFor(0); surface.Generation != 0 {
					return surface
				}
			}
			if main := w.a.mainWindow(); main != nil && main.surface.Valid() {
				surface := main.surface
				surface.WindowID = 0
				return surface
			}
		} else if w.logical {
			return host.Surface{WindowID: w.id}
		}
	}
	if w.a.session != nil {
		if surface := w.a.session.SurfaceFor(w.id); surface.Generation != 0 {
			return surface
		}
	}
	surface := w.surface
	surface.WindowID = w.id
	if surface.Scale <= 0 {
		surface.Scale = 1
		if w.a.session != nil && w.a.session.Surface().Scale > 0 {
			surface.Scale = w.a.session.Surface().Scale
		}
	}
	return surface
}

// A UI frame has no GL lease: a framework callback may run a modal service or
// synchronously close its own window. Creation, drawing and release each own
// only the native context needed for their actual GPU work.
type leasedRenderer struct {
	readFramebuffer          func(gles.Context, int, int) ([]byte, error)
	w                        *window
	a                        *Adapter
	inner                    render.Renderer
	create                   func() (render.Renderer, error)
	contextID                uintptr
	colorAware, wide, closed bool
}

type colorRenderer interface{ SetOutput(gles.ColorOutput) error }

func newLeasedRenderer(w *window, create func() (render.Renderer, error)) (render.Renderer, error) {
	r := &leasedRenderer{w: w, a: w.a, create: create}
	if err := r.begin(gpu.ColorSRGB); err != nil {
		if !errors.Is(err, host.ErrSurfaceLost) {
			return nil, err
		}
		// Pre-warm shaders and GL objects on the retained resource context while a
		// sub-window is still hidden so its first visible frame presents immediately.
		res, ok := r.a.device.(gpu.ResourceGLES)
		if !ok {
			return r, nil
		}
		if err := res.BeginGLESResources(); err != nil {
			return r, nil
		}
	}
	err := r.ensureInner()
	endErr := r.a.device.EndGLES(false)
	if err != nil || endErr != nil {
		r.Release()
		return nil, errors.Join(err, endErr)
	}
	_, r.colorAware = r.inner.(colorRenderer)
	return r, nil
}

func (r *leasedRenderer) ensureInner() error {
	if r.inner != nil {
		return nil
	}
	if r.create == nil {
		return host.ErrClosed
	}
	inner, err := r.create()
	if err != nil {
		if inner != nil {
			inner.Release()
		}
		return err
	}
	if inner == nil {
		return fmt.Errorf("mygo ability: empty renderer")
	}
	r.inner, r.contextID = inner, r.a.device.GLESIdentity()
	return nil
}

// begin returns with one window lease on success and none on failure. If the
// format uses another context, dispose the old renderer in its own context
// before creating any objects in the replacement. No services run under a lease.
func (r *leasedRenderer) begin(color gpu.ColorSpace) error {
	acquire := func() error {
		if d, ok := r.a.device.(gpu.ColorGLES); ok {
			return d.BeginColorGLES(r.w.currentSurface(), color)
		}
		return r.a.device.BeginGLES(r.w.currentSurface())
	}
	if err := acquire(); err != nil {
		return err
	}
	id := r.a.device.GLESIdentity()
	if old, ok := r.a.device.(gpu.ContextGLES); ok && r.inner != nil && r.contextID != 0 && id != r.contextID {
		if err := r.a.device.EndGLES(false); err != nil {
			return err
		}
		if err := old.BeginGLESContext(r.contextID); err != nil {
			return err
		}
		r.inner.Release()
		r.inner, r.contextID = nil, 0
		if err := r.a.device.EndGLES(false); err != nil {
			return err
		}
		return acquire()
	}
	return nil
}

func (r *leasedRenderer) SetWide(on bool) bool {
	r.wide = on && r.colorAware && r.w.WideGamut()
	return r.wide
}

func (r *leasedRenderer) Render(scene *render.Scene) error {
	if r.closed || (r.inner == nil && r.create == nil) {
		return host.ErrClosed
	}
	color := gpu.ColorSRGB
	if r.colorAware {
		color = r.w.outputColor(scene, r.wide)
	}
	for {
		if err := r.begin(color); err != nil {
			// Native detachment precedes its queued event. SurfaceCreated requests
			// the next frame; do not make the framework replace a live GPU renderer.
			if errors.Is(err, host.ErrSurfaceLost) {
				return nil
			}
			if color != gpu.ColorSRGB && errors.Is(err, gpu.ErrColorUnavailable) {
				r.w.colorUnavailable |= 1 << color
				r.a.serviceError = err
				color = gpu.ColorSRGB
				continue
			}
			return err
		}
		err := r.ensureInner()
		if err == nil {
			if c, ok := r.inner.(colorRenderer); ok {
				output := gles.ColorSRGB
				if color == gpu.ColorDisplayP3 {
					output = gles.ColorDisplayP3
				}
				if color == gpu.ColorBT2020PQ {
					output = gles.ColorBT2020PQ
				}
				err = c.SetOutput(gles.ColorOutput{Encoding: output})
			}
		}
		if err == nil {
			err = r.inner.Render(scene)
		}
		if err == nil && r.a.fonts != nil {
			err = r.a.fonts.Error()
		}
		endErr := r.a.device.EndGLES(err == nil)
		// An unbind or swap failure cannot be retried as though the lease ended
		// successfully. Only a completed, unpresented wide draw can fall back.
		if endErr != nil {
			return errors.Join(err, endErr)
		}
		if err != nil && color != gpu.ColorSRGB {
			r.a.serviceError = err
			color = gpu.ColorSRGB
			continue
		}
		if err == nil {
			r.a.framed++
		}
		return err
	}
}

func (r *leasedRenderer) beginResources() error {
	if exact, ok := r.a.device.(gpu.ContextGLES); ok && r.contextID != 0 {
		return exact.BeginGLESContext(r.contextID)
	}
	if resources, ok := r.a.device.(gpu.ResourceGLES); ok {
		return resources.BeginGLESResources()
	}
	return r.a.device.BeginGLES(r.w.currentSurface())
}
func (r *leasedRenderer) Release() {
	r.closed = true
	r.create = nil
	if r.inner == nil {
		return
	}
	if err := r.beginResources(); err != nil {
		r.a.serviceError = fmt.Errorf("mygo release GLES resources: %w", err)
		return // Retain ownership so a later release can retry.
	}
	r.inner.Release()
	r.inner, r.contextID = nil, 0
	if err := r.a.device.EndGLES(false); err != nil {
		r.a.serviceError = err
	}
}
func (r *leasedRenderer) Invalidate() {
	if v, ok := r.inner.(interface{ Invalidate() }); ok {
		v.Invalidate()
	}
}
func (r *leasedRenderer) Software() bool {
	v, ok := r.inner.(interface{ Software() bool })
	return ok && v.Software()
}
func (r *leasedRenderer) FrameInfo() string {
	if v, ok := r.inner.(interface{ FrameInfo() string }); ok {
		return v.FrameInfo()
	}
	return ""
}

// Capture uses a retained resource context for renderers with an offscreen
// snapshot. It never reconfigures an HDR window to obtain SDR screenshot bytes.
func (r *leasedRenderer) Capture(scene *render.Scene) (width, height int, rgba []byte, err error) {
	if r.closed || (r.inner == nil && r.create == nil) {
		return 0, 0, nil, host.ErrClosed
	}
	if _, ok := r.inner.(render.Capturer); ok {
		err = r.beginResources()
	} else {
		err = r.begin(gpu.ColorSRGB)
	}
	if err != nil {
		return
	}
	defer func() {
		err = errors.Join(err, r.a.device.EndGLES(false))
		if err != nil {
			width, height, rgba = 0, 0, nil
		}
	}()
	if err = r.ensureInner(); err != nil {
		return
	}
	if capture, ok := r.inner.(render.Capturer); ok {
		width, height, rgba, err = capture.Capture(scene)
	} else {
		if err = r.inner.Render(scene); err != nil {
			return
		}
		width, height = r.w.currentSurface().Width, r.w.currentSurface().Height
		read := r.readFramebuffer
		if read == nil {
			read = gles.ReadFramebuffer
		}
		rgba, err = read(glContext{r.a.device}, width, height)
		if err != nil {
			return
		}
		for i := 0; i+3 < len(rgba); i += 4 {
			rgba[i], rgba[i+2] = rgba[i+2], rgba[i]
		}
	}
	if err != nil {
		return
	}
	if r.a.fonts != nil {
		if err = r.a.fonts.Error(); err != nil {
			return
		}
	}
	if width <= 0 || height <= 0 || width > len(rgba)/4 || height > len(rgba)/(width*4) || len(rgba) != width*height*4 {
		err = fmt.Errorf("mygo: invalid framebuffer readback")
	}
	return
}

var (
	_ render.Capturer = (*leasedRenderer)(nil)
	_ render.Wide     = (*leasedRenderer)(nil)
)

type pixelPresenter interface {
	Present([]byte, int, int, int) error
}

func (w *window) PresentPixels(pixels []byte, stride, width, height int) {
	if w.closed {
		w.a.err = host.ErrClosed
		return
	}
	data := host.Pixels{Bytes: pixels, Stride: stride, Width: width, Height: height, Format: host.BGRA}
	if err := data.Validate(); err != nil {
		w.a.err = err
		return
	}
	if width != w.currentSurface().Width || height != w.currentSurface().Height {
		w.a.err = host.ErrSurfaceLost
		return
	}
	if err := w.a.device.BeginGLES(w.currentSurface()); err != nil {
		if !errors.Is(err, host.ErrSurfaceLost) {
			w.a.err = err
		}
		return
	}
	var err error
	if w.presenter == nil {
		if w.createPresenter != nil {
			w.presenter, err = w.createPresenter()
		} else {
			w.presenter, err = gles.NewPresenter(glContext{w.a.device})
		}
		if err == nil && w.presenter == nil {
			err = fmt.Errorf("mygo: empty pixel presenter")
		}
	}
	if err == nil {
		err = w.presenter.Present(pixels, stride, width, height)
	}
	err = errors.Join(err, w.a.device.EndGLES(err == nil))
	w.a.err = err
	if err == nil {
		w.a.framed++
	}
}
