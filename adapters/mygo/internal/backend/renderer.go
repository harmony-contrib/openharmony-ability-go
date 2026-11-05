//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo/backend/gles"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

// A UI frame has no GL lease: a framework callback may run a modal service or
// synchronously close its own window. Creation, drawing and release each own
// only the native context needed for their actual GPU work.
type leasedRenderer struct {
	readFramebuffer func(gles.Context, int, int) ([]byte, error)
	a               *Adapter
	inner           render.Renderer
	create          func() (render.Renderer, error)
}

func newLeasedRenderer(a *Adapter, create func() (render.Renderer, error)) (render.Renderer, error) {
	if err := a.device.BeginGLES(a.current); err != nil {
		if errors.Is(err, host.ErrSurfaceLost) {
			return &leasedRenderer{a: a, create: create}, nil
		}
		return nil, err
	}
	inner, err := create()
	endErr := a.device.EndGLES(false)
	if err != nil {
		return nil, err
	}
	r := &leasedRenderer{a: a, inner: inner}
	if endErr != nil {
		r.Release()
		return nil, endErr
	}
	if inner == nil {
		return nil, fmt.Errorf("mygo ability: empty renderer")
	}
	return r, nil
}
func (r *leasedRenderer) Render(scene *render.Scene) error {
	if r.inner == nil && r.create == nil {
		return host.ErrClosed
	}
	if err := r.a.device.BeginGLES(r.a.current); err != nil {
		// Native detachment precedes delivery of its queued Go event. Preserve the
		// renderer while unavailable; SurfaceCreated schedules the real next swap.
		if errors.Is(err, host.ErrSurfaceLost) {
			return nil
		}
		return err
	}
	var err error
	if r.inner == nil {
		r.inner, err = r.create()
		if err == nil && r.inner == nil {
			err = fmt.Errorf("mygo ability: empty renderer")
		}
		if err == nil {
			r.create = nil
		}
	}
	if err == nil {
		err = r.inner.Render(scene)
	}
	if err == nil && r.a.fonts != nil {
		err = r.a.fonts.Error()
	}
	endErr := r.a.device.EndGLES(err == nil)
	if err != nil {
		return err
	}
	if endErr == nil {
		r.a.framed++
	}
	return endErr
}
func (r *leasedRenderer) Release() {
	r.create = nil
	if r.inner == nil {
		return
	}
	inner := r.inner
	r.inner = nil
	var err error
	if resources, ok := r.a.device.(gpu.ResourceGLES); ok {
		err = resources.BeginGLESResources()
	} else {
		err = r.a.device.BeginGLES(r.a.current)
	}
	if err != nil {
		r.a.serviceError = fmt.Errorf("mygo release GLES resources: %w", err)
		return
	}
	inner.Release()
	if err = r.a.device.EndGLES(false); err != nil {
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

// Capture owns a draw-only lease and never swaps a frame into the live window.
func (r *leasedRenderer) Capture(scene *render.Scene) (width, height int, rgba []byte, err error) {
	if r.inner == nil && r.create == nil {
		return 0, 0, nil, host.ErrClosed
	}
	if err = r.a.device.BeginGLES(r.a.current); err != nil {
		return
	}
	defer func() {
		err = errors.Join(err, r.a.device.EndGLES(false))
		if err != nil {
			width, height, rgba = 0, 0, nil
		}
	}()
	if r.inner == nil {
		r.inner, err = r.create()
		if err != nil {
			return
		}
		if r.inner == nil {
			err = fmt.Errorf("mygo ability: empty renderer")
			return
		}
		r.create = nil
	}
	if err = r.inner.Render(scene); err != nil {
		return
	}
	if r.a.fonts != nil {
		if err = r.a.fonts.Error(); err != nil {
			return
		}
	}
	width, height = r.a.current.Width, r.a.current.Height
	read := r.readFramebuffer
	if read == nil {
		read = gles.ReadFramebuffer
	}
	rgba, err = read(glContext{r.a.device}, width, height)
	if err != nil {
		return
	}
	if width <= 0 || height <= 0 || width > len(rgba)/4 || height > len(rgba)/(width*4) || len(rgba) != width*height*4 {
		err = fmt.Errorf("mygo: invalid framebuffer readback")
		return
	}
	for i := 0; i < len(rgba); i += 4 {
		rgba[i], rgba[i+2] = rgba[i+2], rgba[i]
	}
	return
}

var _ render.Capturer = (*leasedRenderer)(nil)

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
	if width != w.a.current.Width || height != w.a.current.Height {
		w.a.err = host.ErrSurfaceLost
		return
	}
	if err := w.a.device.BeginGLES(w.a.current); err != nil {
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
