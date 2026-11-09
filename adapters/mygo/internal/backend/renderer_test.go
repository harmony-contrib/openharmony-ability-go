//go:build mygo_custom_backend && !js

package mygo

import (
	"bytes"
	"errors"
	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/backend/gles"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"testing"
)

type leaseDevice struct {
	t                   *testing.T
	active, lost        bool
	resources, presents int
	endError            error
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
	return d.endError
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
	r, err := newLeasedRenderer(&window{a: a}, func() (render.Renderer, error) {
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
	a.windows = []*window{w}
	w.surface = host.Surface{Width: 2, Height: 1, Scale: 1, Generation: 1}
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
	if d.active || d.presents != 1 || d.resources != 1 || target.released != 1 || len(a.windows) != 0 {
		t.Fatalf("invalid lease lifetime: %+v, releases=%d", d, target.released)
	}
}
func TestFailedDrawReleasesWithoutPresenting(t *testing.T) {
	d := &leaseDevice{t: t}
	a := &Adapter{device: d}
	target := &leaseTarget{d: d, fail: true}
	r, err := newLeasedRenderer(&window{a: a}, func() (render.Renderer, error) { return target, nil })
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
		r, err := newLeasedRenderer(&window{a: a}, func() (render.Renderer, error) { created++; return target, nil })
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

func TestCaptureLeaseChannelsAndFailurePaths(t *testing.T) {
	for _, mode := range []string{"success", "draw-error", "read-error", "lost", "lazy", "end-error", "invalid-read"} {
		t.Run(mode, func(t *testing.T) {
			d := &leaseDevice{t: t, lost: mode == "lost"}
			a := &Adapter{device: d}
			win := &window{a: a, surface: host.Surface{Width: 2, Height: 1, Scale: 1, Generation: 1}}
			target := &leaseTarget{d: d, fail: mode == "draw-error"}
			if mode == "end-error" {
				d.endError = errors.New("release failed")
			}
			r := &leasedRenderer{w: win, a: a, inner: target}
			if mode == "lazy" {
				r.inner = nil
				r.create = func() (render.Renderer, error) { return target, nil }
			}
			reads := 0
			r.readFramebuffer = func(_ gles.Context, w, h int) ([]byte, error) {
				reads++
				if !d.active {
					t.Fatal("read without lease")
				}
				if w != 2 || h != 1 {
					t.Fatal(w, h)
				}
				if mode == "invalid-read" {
					return []byte{1}, nil
				}
				if mode == "read-error" {
					return nil, errors.New("read failed")
				}
				return []byte{10, 20, 30, 128, 40, 50, 60, 255}, nil
			}
			w, h, pix, err := r.Capture(&render.Scene{})
			if mode == "success" || mode == "lazy" {
				if err != nil || w != 2 || h != 1 || !bytes.Equal(pix, []byte{30, 20, 10, 128, 60, 50, 40, 255}) {
					t.Fatal(w, h, pix, err)
				}
			} else if err == nil || pix != nil {
				t.Fatal("lost failure", err, pix)
			}
			if d.active || d.presents != 0 || a.framed != 0 {
				t.Fatal("capture retained or presented lease")
			}
			if (mode == "draw-error" || mode == "lost") && reads != 0 {
				t.Fatal("read after failure")
			}
		})
	}
}

type testPresenter struct {
	d      *leaseDevice
	frames int
	err    error
}

func (p *testPresenter) Present(b []byte, stride, w, h int) error {
	if !p.d.active {
		p.d.t.Fatal("pixel presentation without lease")
	}
	p.frames++
	return p.err
}
func TestSoftwarePresentationOwnsLeaseAndRejectsStaleSize(t *testing.T) {
	d := &leaseDevice{t: t}
	a := &Adapter{device: d}
	p := &testPresenter{d: d}
	w := &window{a: a, surface: host.Surface{Generation: 1, Width: 2, Height: 1, Scale: 1}, createPresenter: func() (pixelPresenter, error) {
		if !d.active {
			t.Fatal("create without lease")
		}
		return p, nil
	}}
	w.PresentPixels(make([]byte, 8), 8, 2, 1)
	if a.err != nil || d.active || d.presents != 1 || p.frames != 1 {
		t.Fatal(a.err, d, p)
	}
	w.PresentPixels(make([]byte, 4), 4, 1, 1)
	if !errors.Is(a.err, host.ErrSurfaceLost) || p.frames != 1 {
		t.Fatal("stale size presented")
	}
	p.err = errors.New("failed present")
	w.PresentPixels(make([]byte, 8), 8, 2, 1)
	if a.err == nil || d.active || d.presents != 1 {
		t.Fatal("failed upload presented")
	}
}
