//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"image"
	"testing"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type desktopPlatform struct {
	*testsupport.Platform
	displays   []services.Display
	geometry   services.WindowGeometry
	point      services.PointerLocation
	placements []services.WindowGeometry
	configs    []services.SubWindowConfig
}

func (p *desktopPlatform) Displays() ([]services.Display, error)              { return p.displays, p.Err }
func (p *desktopPlatform) PointerLocation() (services.PointerLocation, error) { return p.point, p.Err }
func (p *desktopPlatform) WindowGeometry(int) (services.WindowGeometry, error) {
	return p.geometry, p.Err
}
func (p *desktopPlatform) SetWindowBoundsOnDisplay(id int, display int64, r services.Bounds) error {
	p.placements = append(p.placements, services.WindowGeometry{DisplayID: display, Bounds: r})
	return p.Err
}
func (p *desktopPlatform) CreateSubWindow(c services.SubWindowConfig) (int, error) {
	p.configs = append(p.configs, c)
	return 7, p.Err
}
func (*desktopPlatform) DestroySubWindow(int) error                { return nil }
func (*desktopPlatform) WindowStateFor(int, bool) (bool, error)    { return false, nil }
func (*desktopPlatform) SubWindowSurface(int) (host.Surface, bool) { return host.Surface{}, false }

func desktopAdapter() (*Adapter, *desktopPlatform, *window) {
	p := &desktopPlatform{Platform: testsupport.New(), displays: []services.Display{
		{ID: 1, Width: 1920, Height: 1080, Scale: 1, Primary: true},
		{ID: 2, X: -3840, Y: 200, Width: 3840, Height: 2160, Scale: 2}},
		geometry: services.WindowGeometry{DisplayID: 2, Bounds: services.Bounds{X: 100, Y: 80, Width: 1200, Height: 800}, ContentBounds: services.Bounds{X: 110, Y: 140, Width: 1180, Height: 730}},
		point:    services.PointerLocation{DisplayID: 2, X: 110, Y: 140}}
	a := &Adapter{session: host.New(p)}
	w := &window{a: a, opts: defaultWindowOptions()}
	a.windows = []*window{w}
	return a, p, w
}

func TestDesktopScreenWindowContentAndSavedPixelsAgree(t *testing.T) {
	a, p, w := desktopAdapter()
	if got := a.Screen().Displays()[1].Bounds; got != (backend.Rect{X: -3840, Y: 200, Width: 1920, Height: 1080}) {
		t.Fatal(got)
	}
	if got := w.Bounds(); got != (backend.Rect{X: -3790, Y: 240, Width: 600, Height: 400}) {
		t.Fatal(got)
	}
	inner := backend.Rect{X: -3785, Y: 270, Width: 590, Height: 365}
	if got := w.ContentBounds(); got != inner {
		t.Fatal(got)
	}
	if got := a.Screen().CursorPoint(); got != (backend.Point{X: inner.X, Y: inner.Y}) {
		t.Fatal(got)
	}
	pixels := backend.Rect{X: -3740, Y: 280, Width: 1200, Height: 800}
	if got := w.WindowStateBounds(); got != pixels {
		t.Fatal(got)
	}
	w.SetBounds(w.Bounds())
	w.SetContentBounds(inner)
	drain(t, a)
	if len(p.placements) != 2 || p.placements[0] != p.placements[1] || p.placements[0].Bounds != p.geometry.Bounds {
		t.Fatal(p.placements)
	}
	var opts backend.WindowOptions
	if !a.RestoreWindowState(&opts, pixels) || *opts.StateBounds != pixels {
		t.Fatal(opts)
	}
	w.placeBounds(*opts.StateBounds, true, false)
	drain(t, a)
	if got := p.placements[2]; got.DisplayID != 2 || got.Bounds != p.geometry.Bounds {
		t.Fatal(got)
	}
	if a.RestoreWindowState(&opts, backend.Rect{X: 10000, Y: 10000, Width: 200, Height: 100}) {
		t.Fatal("off-screen state accepted")
	}
}

func TestDesktopLayoutRefreshAndFailures(t *testing.T) {
	a, p, w := desktopAdapter()
	p.displays[1].X, p.displays[1].Y, p.displays[1].Scale = 1920, 0, 1.5
	w.SetBounds(backend.Rect{X: 2000, Y: 100, Width: 600, Height: 400})
	drain(t, a)
	if got := p.placements[0]; got.DisplayID != 2 || got.Bounds != (services.Bounds{X: 120, Y: 150, Width: 900, Height: 600}) {
		t.Fatal(got)
	}
	p.displays = p.displays[:1]
	if got := w.Bounds(); got != (backend.Rect{}) || a.serviceError == nil {
		t.Fatal("disconnected monitor invented", got, a.serviceError)
	}
	p.Err = errors.New("display query failed")
	a.serviceError = nil
	w.SetBounds(backend.Rect{Width: 100, Height: 100})
	drain(t, a)
	if len(p.placements) != 1 || !errors.Is(a.serviceError, p.Err) {
		t.Fatal(p.placements, a.serviceError)
	}
}

func TestEmbeddedComponentBoundsKeepHostControlsOutsideContent(t *testing.T) {
	a, p, w := desktopAdapter()
	p.geometry.HasComponentBounds = true
	p.geometry.ComponentBounds = services.Bounds{X: 110, Y: 240, Width: 1180, Height: 630}
	content := backend.Rect{X: -3785, Y: 320, Width: 590, Height: 315}
	if got := w.ContentBounds(); got != content {
		t.Fatal(got)
	}
	w.SetContentBounds(content)
	drain(t, a)
	if got := p.placements[0].Bounds; got != p.geometry.Bounds {
		t.Fatal(got)
	}
}

func TestDesktopSubWindowStartsOnRequestedDisplay(t *testing.T) {
	a, p, w := desktopAdapter()
	if err := a.session.Dispatch(host.Event{Kind: host.SurfaceCreated, Surface: host.Surface{Width: 1920, Height: 1080, Scale: 1}}); err != nil {
		t.Fatal(err)
	}
	w.id = -1
	w.opts.X, w.opts.Y, w.opts.Width, w.opts.Height = -3790, 240, 600, 400
	if err := w.ensureSubWindow(); err != nil {
		t.Fatal(err)
	}
	cfg := p.configs[0]
	if !cfg.HasDisplayID || cfg.DisplayID != 2 || cfg.X != 100 || cfg.Y != 80 || cfg.Width != 1200 || cfg.Height != 800 {
		t.Fatal(cfg)
	}
}

func TestDragEndUsesCapturedDesktopPointAcrossDisplays(t *testing.T) {
	a, p, w := desktopAdapter()
	p.geometry.DisplayID = 1 // Source window remains on another display.
	a.dragSource = w
	w.dragState.operations = transfer.Copy
	var got transfer.Result
	w.dragState.done = func(r transfer.Result) { got = r }
	a.dragEnded(host.Drag{HasGlobalPoint: true, GlobalX: -3740, GlobalY: 280})
	if got.Point != image.Pt(-3790, 240) || got.Err != nil || got.Canceled {
		t.Fatal(got)
	}
	p.Err = errors.New("display disappeared")
	a.dragSource = w
	w.dragState.done = func(r transfer.Result) { got = r }
	a.dragEnded(host.Drag{HasGlobalPoint: true, GlobalX: -3740, GlobalY: 280})
	if !errors.Is(got.Err, p.Err) || !errors.Is(a.serviceError, p.Err) {
		t.Fatal(got, a.serviceError)
	}
}
