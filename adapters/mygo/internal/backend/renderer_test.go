//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"testing"
)

type leaseDevice struct {
	t                   *testing.T
	active, lost        bool
	resources, presents int
}

func (d *leaseDevice) BeginGLES(host.Surface) error {
	if d.active {
		d.t.Fatal("nested native lease")
	}
	if d.lost {
		return host.ErrSurfaceLost
	}
	d.active = true
	return nil
}
func (d *leaseDevice) BeginGLESResources() error {
	if d.active {
		d.t.Fatal("nested resource lease")
	}
	d.resources++
	d.active = true
	return nil
}
func (d *leaseDevice) EndGLES(present bool) error {
	if !d.active {
		d.t.Fatal("unmatched native release")
	}
	d.active = false
	if present {
		d.presents++
	}
	return nil
}
func (*leaseDevice) GLESInfo() gpu.Info             { return gpu.Info{} }
func (*leaseDevice) GLESProcAddress(string) uintptr { return 0 }
func (*leaseDevice) GLESIdentity() uintptr          { return 1 }

type leaseTarget struct {
	d        *leaseDevice
	released int
	fail     bool
}

func (r *leaseTarget) Render(*render.Scene) error {
	if !r.d.active {
		r.d.t.Fatal("draw without context")
	}
	if r.fail {
		return errors.New("draw failed")
	}
	return nil
}
func (r *leaseTarget) Release() {
	if !r.d.active {
		r.d.t.Fatal("release without context")
	}
	r.released++
}

type leaseWindowHandler struct {
	backend.WindowHandler
	frame, close func()
}

func (h leaseWindowHandler) SurfaceEvent(e backend.SurfaceEvent) bool {
	if e.Kind == backend.SurfaceFrame {
		h.frame()
	}
	return true
}
func (h leaseWindowHandler) Closed() { h.close() }
func TestFrameworkCallbacksAndCloseDoNotHoldGLES(t *testing.T) {
	d := &leaseDevice{t: t}
	a := &Adapter{device: d}
	target := &leaseTarget{d: d}
	r, err := newLeasedRenderer(a, func() (render.Renderer, error) {
		if !d.active {
			t.Fatal("create without context")
		}
		return target, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.active || d.presents != 0 {
		t.Fatal("creation retained or presented its lease")
	}
	w := &window{a: a}
	a.window = w
	w.handler = leaseWindowHandler{frame: func() {
		if d.active {
			t.Fatal("framework service callback holds GL")
		}
		if err := r.Render(&render.Scene{}); err != nil {
			t.Fatal(err)
		}
		w.Close()
	}, close: func() {
		if d.active {
			t.Fatal("window close holds GL")
		}
		r.Release()
	}}
	if err := a.Frame(nil, host.Frame{}); err != nil {
		t.Fatal(err)
	}
	r.Release()
	if d.active || d.presents != 1 || d.resources != 1 || target.released != 1 || a.window != nil {
		t.Fatalf("invalid lease lifetime: %+v, releases=%d", d, target.released)
	}
}
func TestFailedDrawReleasesWithoutPresenting(t *testing.T) {
	d := &leaseDevice{t: t}
	a := &Adapter{device: d}
	target := &leaseTarget{d: d, fail: true}
	r, err := newLeasedRenderer(a, func() (render.Renderer, error) { return target, nil })
	if err != nil {
		t.Fatal(err)
	}
	if r.Render(&render.Scene{}) == nil {
		t.Fatal("lost drawing error")
	}
	if d.active || d.presents != 0 {
		t.Fatal("failed draw retained or presented its lease")
	}
	r.Release()
}

func TestTransientSurfaceLossDefersWithoutCPUFallback(t *testing.T) {
	for _, lostAtCreate := range []bool{false, true} {
		d := &leaseDevice{t: t, lost: lostAtCreate}
		a := &Adapter{device: d}
		target := &leaseTarget{d: d}
		created := 0
		r, err := newLeasedRenderer(a, func() (render.Renderer, error) { created++; return target, nil })
		if err != nil {
			t.Fatal(err)
		}
		d.lost = true
		if err := r.Render(&render.Scene{}); err != nil {
			t.Fatalf("transient loss escaped to framework fallback: %v", err)
		}
		if d.active || d.presents != 0 {
			t.Fatal("presented while unavailable")
		}
		d.lost = false
		if err := r.Render(&render.Scene{}); err != nil {
			t.Fatal(err)
		}
		if d.presents != 1 || created != 1 {
			t.Fatalf("did not resume same renderer: presents=%d creates=%d", d.presents, created)
		}
		d.lost = true
		r.Release()
		if target.released != 1 || d.active {
			t.Fatal("lost surface prevented retained context cleanup")
		}
	}
}
