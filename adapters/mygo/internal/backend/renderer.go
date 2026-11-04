//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

// A UI frame has no GL lease: a framework callback may run a modal service or
// synchronously close its own window. Creation, drawing and release each own
// only the native context needed for their actual GPU work.
type leasedRenderer struct {
	a      *Adapter
	inner  render.Renderer
	create func() (render.Renderer, error)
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
