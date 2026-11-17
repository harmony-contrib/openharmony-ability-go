package viva

import (
	"fmt"
	"math"
	"slices"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
)

func (a *Adapter) root() *Adapter {
	if a.parent != nil {
		return a.parent
	}
	return a
}

func (a *Adapter) windowByID(id int) *Adapter {
	if id == 0 {
		return a.root()
	}
	for _, w := range a.root().subWindows {
		if w.id == id && !w.closed {
			return w
		}
	}
	return nil
}

func (a *Adapter) currentSurface() host.Surface {
	if s := a.session.SurfaceFor(a.id); s.Valid() {
		return s
	}
	return a.surface
}

func (a *Adapter) windowScale() float64 {
	if s := a.currentSurface(); s.Scale > 0 {
		return s.Scale
	}
	if s := a.session.Surface(); s.Scale > 0 {
		return s.Scale
	}
	return 1
}

func (a *Adapter) openSubWindow(config app.BackendConfig) (app.BackendWindow, error) {
	if _, ok := a.session.Platform().(services.MultiWindow); !ok {
		return nil, host.ErrUnsupported
	}
	a.nextSubID++
	w := &Adapter{parent: a, id: -a.nextSubID, config: &config, session: a.session,
		device: a.device, text: a.text, visible: true}
	a.subWindows = append(a.subWindows, w)
	if err := w.ensureSubWindow(); err != nil {
		a.subWindows = slices.DeleteFunc(a.subWindows, func(v *Adapter) bool { return v == w })
		return nil, err
	}
	value, err := w.openWindow(config)
	if err != nil {
		w.closeSubWindow(true)
	}
	return value, err
}

func (a *Adapter) panelWorkArea(c app.BackendConfig, fallbackScale float64) (x, y, width, height float32) {
	if system, ok := a.session.Platform().(services.System); ok {
		if displays, err := system.Displays(); err == nil && len(displays) > 0 {
			chosen := displays[0]
			for _, d := range displays {
				if d.Primary {
					chosen = d
					break
				}
			}
			scale := chosen.Scale
			if scale <= 0 {
				scale = fallbackScale
			}
			if scale <= 0 {
				scale = 1
			}
			area := chosen.WorkArea
			if area.Width <= 0 || area.Height <= 0 {
				area = services.Bounds{X: chosen.X, Y: chosen.Y, Width: chosen.Width, Height: chosen.Height}
			}
			if area.Width > 0 && area.Height > 0 {
				return float32(float64(area.X) / scale), float32(float64(area.Y) / scale),
					float32(float64(area.Width) / scale), float32(float64(area.Height) / scale)
			}
		}
	}
	return 0, 0, float32(max(c.Width+2*app.BackendPanelMargin, 1280)), float32(max(c.Height+2*app.BackendPanelMargin, 800))
}

func (a *Adapter) placePanel(c app.BackendConfig, scale float64) (x, y float32) {
	areaX, areaY, areaW, areaH := a.panelWorkArea(c, scale)
	w, h := float32(c.Width), float32(c.Height)
	if !c.HasAnchor {
		x = areaX + (areaW-w)/2
		y = areaY + (areaH-h)/2
	} else {
		centerX := c.Anchor.X + c.Anchor.Width/2
		centerY := c.Anchor.Y + c.Anchor.Height/2
		x = centerX - w/2
		if centerY > areaY+areaH/2 {
			y = c.Anchor.Y - app.BackendPanelGap - h
		} else {
			y = c.Anchor.Y + c.Anchor.Height + app.BackendPanelGap
		}
	}
	x = min(x, areaX+areaW-w-app.BackendPanelMargin)
	x = max(x, areaX+app.BackendPanelMargin)
	y = min(y, areaY+areaH-h-app.BackendPanelMargin)
	y = max(y, areaY)
	return x, y
}

func (a *Adapter) ensureSubWindow() error {
	if a.closed || a.id >= 0 || !a.session.Surface().Valid() {
		return nil
	}
	mw := a.session.Platform().(services.MultiWindow)
	c, scale := a.config, a.session.Surface().Scale
	decorations := c.WindowMode == app.BackendWindowTitled || c.WindowMode == app.BackendWindowCustomTitlebar
	transparent := c.WindowMode == app.BackendWindowPanel || c.WindowMode == app.BackendWindowPreview
	focus := a.visible && c.WindowMode != app.BackendWindowPreview
	cfg := services.SubWindowConfig{Name: c.Title, Width: float64(c.Width) * scale,
		Height: float64(c.Height) * scale, Decorations: decorations, Transparent: transparent,
		Show: a.visible, Focus: focus, Independent: true}
	originX, originY := int(math.Round(float64(c.Origin.X))), int(math.Round(float64(c.Origin.Y)))
	if c.HasOrigin {
		cfg.X, cfg.Y = float64(c.Origin.X)*scale, float64(c.Origin.Y)*scale
	} else if c.WindowMode == app.BackendWindowPanel {
		px, py := a.placePanel(*c, scale)
		originX, originY = int(math.Round(float64(px))), int(math.Round(float64(py)))
		cfg.X, cfg.Y = float64(px)*scale, float64(py)*scale
	}
	if _, ok := a.session.Platform().(services.DesktopWindows); ok {
		space, err := a.desktopSpace()
		if err != nil {
			return err
		}
		id, pixels, ok := space.Place(services.Bounds{X: originX, Y: originY, Width: c.Width, Height: c.Height}, false)
		if !ok {
			return fmt.Errorf("viva: invalid initial window bounds")
		}
		cfg.HasDisplayID, cfg.DisplayID = true, id
		cfg.X, cfg.Y, cfg.Width, cfg.Height = float64(pixels.X), float64(pixels.Y), float64(pixels.Width), float64(pixels.Height)
	}
	id, err := mw.CreateSubWindow(cfg)
	if err != nil {
		return err
	}
	if id <= 0 || a.root().windowByID(id) != nil {
		return fmt.Errorf("viva: invalid native sub-window ID %d", id)
	}
	a.id, a.created = id, true
	if surface, ok := mw.SubWindowSurface(id); ok {
		surface.WindowID = id
		a.surface = surface
	}
	pending := a.pendingWindow
	a.pendingWindow = nil
	for _, fn := range pending {
		if !a.closed {
			fn()
		}
	}
	return a.session.RequestFrame()
}

// Resolve deferred IDs on the application executor before running native work.
func (a *Adapter) postWindow(fn func()) error {
	return a.session.Post(func() {
		if a.closed {
			return
		}
		if a.id < 0 {
			a.pendingWindow = append(a.pendingWindow, fn)
			return
		}
		fn()
	})
}

func (a *Adapter) windowState(maximized bool) (bool, error) {
	if a.id > 0 {
		return a.session.Platform().(services.MultiWindow).WindowStateFor(a.id, maximized)
	}
	system, err := a.nativeSystem()
	if err != nil {
		return false, err
	}
	return system.WindowState(maximized)
}

func (a *Adapter) closeSubWindow(destroy bool) {
	if a.closed {
		return
	}
	a.closed = true
	a.pendingWindow = nil
	a.releasePictures()
	root := a.root()
	root.subWindows = slices.DeleteFunc(root.subWindows, func(w *Adapter) bool { return w == a })
	if root.focusedWindow == a {
		root.focusedWindow = root
	}
	for _, v := range a.webViews {
		v.Close()
	}
	if destroy && a.created {
		a.serviceError = a.session.Platform().(services.MultiWindow).DestroySubWindow(a.id)
	}
	a.created = false
	a.surface = host.Surface{WindowID: a.id}
	a.closeWindow()
	if focused := root.focusedWindow; !root.closed && focused != nil && focused.config != nil && focused.accessNodes != nil {
		root.serviceError = focused.updateAccessibility(focused.accessNodes)
	}
	_ = root.session.RequestFrame()
	a.labels, a.rectangles = nil, nil
}

func (a *Adapter) updateDropEnabled() {
	root := a.root()
	d, ok := a.session.Platform().(services.Drag)
	if !ok {
		return
	}
	enabled := root.config != nil && root.config.OnFileDrop != nil
	for _, w := range root.subWindows {
		enabled = enabled || (!w.closed && w.config != nil && w.config.OnFileDrop != nil)
	}
	if err := d.SetDropEnabled(enabled); err != nil && enabled {
		a.serviceError = err
	}
}
