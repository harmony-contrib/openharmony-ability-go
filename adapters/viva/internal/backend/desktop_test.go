package viva

import (
	"errors"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"testing"
)

type desktopPlatform struct {
	*testsupport.Platform
	displays []services.Display
	geometry services.WindowGeometry
	placed   services.WindowGeometry
}

func (p *desktopPlatform) Displays() ([]services.Display, error) { return p.displays, p.Err }
func (p *desktopPlatform) WindowGeometry(int) (services.WindowGeometry, error) {
	return p.geometry, p.Err
}
func (p *desktopPlatform) SetWindowBoundsOnDisplay(_ int, id int64, b services.Bounds) error {
	p.placed = services.WindowGeometry{DisplayID: id, Bounds: b}
	return p.Err
}
func TestDesktopContentPlacementAndFrameSnapshot(t *testing.T) {
	p := &desktopPlatform{Platform: testsupport.New(), displays: []services.Display{
		{ID: 1, Width: 1920, Height: 1080, Scale: 1, Primary: true},
		{ID: 2, X: -3840, Y: 200, Width: 3840, Height: 2160, Scale: 2}},
		geometry: services.WindowGeometry{DisplayID: 2, Bounds: services.Bounds{X: 100, Y: 80, Width: 1200, Height: 800},
			ContentBounds:      services.Bounds{X: 110, Y: 140, Width: 1180, Height: 730},
			HasComponentBounds: true, ComponentBounds: services.Bounds{X: 110, Y: 240, Width: 1180, Height: 630}}}
	a := &Adapter{session: host.New(p), frameReady: true}
	a.refreshDesktopFrame()
	want := gfx.Rect{X: -3785, Y: 320, Width: 590, Height: 315}
	if r, ok := a.FrameBounds(); !ok || r != want {
		t.Fatal(r, ok)
	}
	c := app.BackendConfig{HasOrigin: true, Origin: gfx.Point{X: want.X, Y: want.Y}, Width: 590, Height: 315}
	if err := a.placeDesktopContent(c); err != nil {
		t.Fatal(err)
	}
	if p.placed.DisplayID != 2 || p.placed.Bounds != p.geometry.Bounds {
		t.Fatal(p.placed)
	}
	p.Err = errors.New("display disconnected")
	a.refreshDesktopFrame()
	if _, ok := a.FrameBounds(); ok || !errors.Is(a.serviceError, p.Err) {
		t.Fatal(ok, a.serviceError)
	}
	p.Err = nil
	p.displays[1].X = 1920
	a.refreshDesktopFrame()
	if r, ok := a.FrameBounds(); !ok || r.X != 1975 {
		t.Fatal(r, ok)
	}
}
