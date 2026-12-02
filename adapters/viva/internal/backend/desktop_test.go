package viva

import (
	"errors"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/vivaui/viva/gfx"
	backend "github.com/vivaui/viva/host"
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

func TestDisplaysChangedRefreshesAllWindowSnapshots(t *testing.T) {
	p := &desktopPlatform{Platform: testsupport.New(), displays: []services.Display{{ID: 1, X: 800, Width: 1200, Height: 800, Scale: 1}},
		geometry: services.WindowGeometry{DisplayID: 1, ContentBounds: services.Bounds{X: 20, Y: 30, Width: 400, Height: 300}}}
	a := &Adapter{session: host.New(p), frameReady: true}
	sub := &Adapter{session: a.session, parent: a, id: 7, frameReady: true}
	a.subWindows = []*Adapter{sub}
	var reported []gfx.Rect
	for _, w := range []*Adapter{a, sub} {
		w.config = &backend.Config{OnFrameChange: func(b gfx.Rect) { reported = append(reported, b) }}
	}
	if err := a.Event(a.session, host.Event{Kind: host.DisplaysChanged}); err != nil {
		t.Fatal(err)
	}
	want := gfx.Rect{X: 820, Y: 30, Width: 400, Height: 300}
	if len(reported) != 2 || reported[0] != want || reported[1] != want {
		t.Fatal(reported)
	}
	// A disconnected display invalidates every snapshot without reporting invented bounds.
	p.displays = nil
	if err := a.Event(a.session, host.Event{Kind: host.DisplaysChanged}); err != nil {
		t.Fatal(err)
	}
	if _, ok := sub.FrameBounds(); ok || len(reported) != 2 {
		t.Fatal("stale secondary window frame")
	}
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
	c := backend.Config{HasOrigin: true, Origin: gfx.Point{X: want.X, Y: want.Y}, Width: 590, Height: 315}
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
