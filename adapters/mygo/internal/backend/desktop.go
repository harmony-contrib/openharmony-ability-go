//go:build mygo_custom_backend && !js

package mygo

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) displaySpace() (services.DisplaySpace, error) {
	system, err := a.system()
	if err != nil {
		return services.DisplaySpace{}, err
	}
	displays, err := system.Displays()
	if err != nil {
		return services.DisplaySpace{}, err
	}
	if len(displays) == 0 {
		return services.DisplaySpace{}, fmt.Errorf("mygo: no displays available")
	}
	return services.NewDisplaySpace(displays), nil
}

func (w *window) RefreshRate() float64 {
	if w.closed || w.id < 0 || !w.currentSurface().Valid() {
		return 0
	}
	if w.refreshRateKnown {
		return w.refreshRate
	}
	w.refreshRate, w.refreshRateKnown = 0, true
	system, err := w.a.system()
	if err != nil {
		w.a.serviceError = err
		return 0
	}
	displays, err := system.Displays()
	if err != nil {
		w.a.serviceError = err
		return 0
	}
	var id int64
	if native, ok := w.a.session.Platform().(services.DesktopWindows); ok {
		geometry, err := native.WindowGeometry(w.id)
		if err != nil {
			w.a.serviceError = err
			return 0
		}
		id = geometry.DisplayID
	} else if len(displays) == 1 && displays[0].Primary {
		id = displays[0].ID
	} else {
		return 0 // Do not use the primary monitor's rate for an unknown window.
	}
	for _, d := range displays {
		if d.ID == id && d.RefreshRate > 0 && !math.IsInf(d.RefreshRate, 0) && !math.IsNaN(d.RefreshRate) {
			w.refreshRate = d.RefreshRate
			break
		}
	}
	return w.refreshRate
}

func (w *window) desktopGeometry() (services.WindowGeometry, services.DisplaySpace, bool, error) {
	native, ok := w.a.session.Platform().(services.DesktopWindows)
	if !ok {
		return services.WindowGeometry{}, services.DisplaySpace{}, false, nil
	}
	if err := w.ensureSubWindow(); err != nil {
		return services.WindowGeometry{}, services.DisplaySpace{}, true, err
	}
	g, err := native.WindowGeometry(w.id)
	if err != nil {
		return g, services.DisplaySpace{}, true, err
	}
	space, err := w.a.displaySpace()
	if err == nil {
		if _, _, _, found := space.DisplayBounds(g.DisplayID); !found {
			err = fmt.Errorf("mygo: window display %d unavailable", g.DisplayID)
		}
	}
	return g, space, true, err
}

func (w *window) placeBounds(rect backend.Rect, physical, content bool) {
	w.queueMutation(func() error {
		if err := w.ensureSubWindow(); err != nil {
			return err
		}
		system, err := w.a.system()
		if err != nil {
			return err
		}
		if native, ok := w.a.session.Platform().(services.DesktopWindows); ok {
			space, err := w.a.displaySpace()
			if err != nil {
				return err
			}
			bounds := services.Bounds(rect)
			if content {
				g, err := native.WindowGeometry(w.id)
				if err != nil {
					return err
				}
				outer, found := space.RectOnDisplay(g.DisplayID, g.Bounds)
				content := g.ContentBounds
				if g.HasComponentBounds {
					content = g.ComponentBounds
				}
				inner, _ := space.RectOnDisplay(g.DisplayID, content)
				if !found {
					return fmt.Errorf("mygo: window display unavailable")
				}
				bounds.X -= inner.X - outer.X
				bounds.Y -= inner.Y - outer.Y
				bounds.Width += outer.Width - inner.Width
				bounds.Height += outer.Height - inner.Height
			}
			id, pixels, found := space.Place(bounds, physical)
			if !found {
				return fmt.Errorf("mygo: invalid desktop bounds")
			}
			return native.SetWindowBoundsOnDisplay(w.id, id, pixels)
		}
		scale := w.currentSurface().Scale
		if scale <= 0 || physical {
			scale = 1
		}
		px := func(n int) int { return int(math.Round(float64(n) * scale)) }
		if err := system.WindowOperation(services.WindowRequest{WindowID: w.id, Action: services.WindowMove, A: px(rect.X), B: px(rect.Y)}); err != nil {
			return err
		}
		return system.WindowOperation(services.WindowRequest{WindowID: w.id, Action: services.WindowResize, A: px(rect.Width), B: px(rect.Height)})
	}, nil)
}

func (w *window) WindowStateBounds() backend.Rect {
	if g, space, supported, err := w.desktopGeometry(); supported {
		if err != nil {
			w.a.serviceError = err
			return backend.Rect{}
		}
		pixels, _ := space.PhysicalRect(g.DisplayID, g.Bounds)
		return backend.Rect(pixels)
	}
	s := w.currentSurface()
	return backend.Rect{X: int(s.OriginX), Y: int(s.OriginY), Width: s.Width, Height: s.Height}
}

func (a *Adapter) RestoreWindowState(opts *backend.WindowOptions, pixels backend.Rect) bool {
	if opts == nil || pixels.Width <= 0 || pixels.Height <= 0 {
		return false
	}
	if _, ok := a.session.Platform().(services.DesktopWindows); !ok {
		return false
	}
	system, err := a.system()
	if err != nil {
		a.serviceError = err
		return false
	}
	list, err := system.Displays()
	if err != nil {
		a.serviceError = err
		return false
	}
	for _, d := range list {
		if max(pixels.X, d.X) < min(pixels.X+pixels.Width, d.X+d.Width) && max(pixels.Y, d.Y) < min(pixels.Y+pixels.Height, d.Y+d.Height) {
			copy := pixels
			opts.StateBounds = &copy
			return true
		}
	}
	return false
}

var _ backend.WindowStateWindow = (*window)(nil)
var _ backend.WindowStateBackend = (*Adapter)(nil)

func (w *window) initialDisplayPlacement() (int64, services.Bounds, bool, error) {
	if _, ok := w.a.session.Platform().(services.DesktopWindows); !ok {
		return 0, services.Bounds{}, false, nil
	}
	system, err := w.a.system()
	if err != nil {
		return 0, services.Bounds{}, true, err
	}
	displays, err := system.Displays()
	if err != nil {
		return 0, services.Bounds{}, true, err
	}
	if len(displays) == 0 {
		return 0, services.Bounds{}, true, fmt.Errorf("mygo: no displays available")
	}
	space := services.NewDisplaySpace(displays)
	o := w.opts
	rect := services.Bounds{X: o.X, Y: o.Y, Width: o.Width, Height: o.Height}
	if o.StateBounds != nil {
		rect = services.Bounds(*o.StateBounds)
	} else if o.Center {
		primary := displays[0]
		for _, d := range displays {
			if d.Primary {
				primary = d
				break
			}
		}
		_, work, _, _ := space.DisplayBounds(primary.ID)
		rect.X, rect.Y = work.X+(work.Width-rect.Width)/2, work.Y+(work.Height-rect.Height)/2
	}
	id, pixels, ok := space.Place(rect, o.StateBounds != nil)
	if !ok {
		return 0, services.Bounds{}, true, fmt.Errorf("mygo: invalid initial window bounds")
	}
	return id, pixels, true, nil
}
