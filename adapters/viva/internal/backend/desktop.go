package viva

import (
	"fmt"
	backend "github.com/vivaui/viva/host"
	"math"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/gfx"
)

func (a *Adapter) desktopSpace() (services.DisplaySpace, error) {
	system, err := a.nativeSystem()
	if err != nil {
		return services.DisplaySpace{}, err
	}
	displays, err := system.Displays()
	if err != nil {
		return services.DisplaySpace{}, err
	}
	if len(displays) == 0 {
		return services.DisplaySpace{}, fmt.Errorf("viva: no displays available")
	}
	return services.NewDisplaySpace(displays), nil
}

// Refresh only on the serialized application executor. FrameBounds remains a
// thread-safe snapshot and never crosses into the native UI thread itself.
func (a *Adapter) refreshDesktopFrame() {
	native, ok := a.session.Platform().(services.DesktopWindows)
	if !ok || a.id < 0 {
		return
	}
	fail := func(err error) {
		a.serviceError = err
		a.frameMu.Lock()
		a.desktopFrameInvalid = true
		a.frameMu.Unlock()
	}
	g, err := native.WindowGeometry(a.id)
	if err != nil {
		fail(err)
		return
	}
	space, err := a.desktopSpace()
	if err != nil {
		fail(err)
		return
	}
	content := g.ContentBounds
	if g.HasComponentBounds {
		content = g.ComponentBounds
	}
	bounds, ok := space.RectOnDisplay(g.DisplayID, content)
	if !ok {
		fail(fmt.Errorf("viva: window display unavailable"))
		return
	}
	a.frameMu.Lock()
	a.bounds = gfx.Rect{X: float32(bounds.X), Y: float32(bounds.Y), Width: float32(bounds.Width), Height: float32(bounds.Height)}
	a.desktopFrameInvalid = false
	a.frameMu.Unlock()
}

func (a *Adapter) placeDesktopBounds(origin *gfx.Point, width, height int, resize bool) error {
	native := a.session.Platform().(services.DesktopWindows)
	g, err := native.WindowGeometry(a.id)
	if err != nil {
		return err
	}
	space, err := a.desktopSpace()
	if err != nil {
		return err
	}
	outer, ok := space.RectOnDisplay(g.DisplayID, g.Bounds)
	if !ok {
		return fmt.Errorf("viva: window display unavailable")
	}
	content := g.ContentBounds
	if g.HasComponentBounds {
		content = g.ComponentBounds
	}
	inner, _ := space.RectOnDisplay(g.DisplayID, content)
	r := outer
	if origin != nil {
		r.X = int(math.Round(float64(origin.X))) - (inner.X - outer.X)
		r.Y = int(math.Round(float64(origin.Y))) - (inner.Y - outer.Y)
	}
	if resize {
		r.Width = width + outer.Width - inner.Width
		r.Height = height + outer.Height - inner.Height
	}
	id, pixels, ok := space.Place(r, false)
	if !ok {
		return fmt.Errorf("viva: invalid window bounds")
	}
	return native.SetWindowBoundsOnDisplay(a.id, id, pixels)
}

func (a *Adapter) placeDesktopContent(c backend.Config) error {
	return a.placeDesktopBounds(&c.Origin, c.Width, c.Height, true)
}
