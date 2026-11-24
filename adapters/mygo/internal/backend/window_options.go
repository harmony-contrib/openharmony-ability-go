//go:build mygo_custom_backend && !js

package mygo

import (
	"fmt"
	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (w *window) applyInitialOptions() {
	o := w.opts
	if o.Title != "" {
		w.SetTitle(o.Title)
	}
	if o.MinSize.Width > 0 || o.MinSize.Height > 0 || o.MaxSize.Width > 0 || o.MaxSize.Height > 0 {
		w.applyLimits()
	}
	scale := w.currentSurface().Scale
	if scale <= 0 {
		scale = 1
	}
	if o.StateBounds != nil {
		r := *o.StateBounds
		w.placeBounds(r, true, false)
	} else if !o.Center && (o.X != 0 || o.Y != 0) {
		if _, ok := w.a.session.Platform().(services.DesktopWindows); ok {
			w.SetBounds(backend.Rect{X: o.X, Y: o.Y, Width: o.Width, Height: o.Height})
		} else {
			w.queueWindow(services.WindowRequest{Action: services.WindowMove, A: int(float64(o.X) * scale), B: int(float64(o.Y) * scale)}, nil)
		}
	}
	if o.Frameless {
		w.queueWindow(services.WindowRequest{Action: services.WindowDecorations, On: false}, nil)
	}
	if o.TitleBarStyle == "hidden" || o.TitleBarStyle == "hiddenInset" {
		if w.id == 0 {
			w.queueWindow(services.WindowRequest{Action: services.WindowHeaderVisible, On: false}, nil)
			w.queueWindow(services.WindowRequest{Action: services.WindowTitlebarButtonsVisible, On: !o.HideWindowButtons}, nil)
		} else if o.HideWindowButtons && !o.Frameless {
			w.queueWindow(services.WindowRequest{Action: services.WindowDecorations, On: false}, nil)
		}
	}
	if o.AlwaysOnTop {
		w.queueWindow(services.WindowRequest{Action: services.WindowTopmost, On: true}, nil)
	}
	for _, r := range []services.WindowRequest{
		{Action: services.WindowResizable, On: o.Resizable},
		{Action: services.WindowMinimizable, On: o.Minimizable},
		{Action: services.WindowMaximizable, On: o.Maximizable},
		{Action: services.WindowClosable, On: o.Closable},
		{Action: services.WindowDraggable, On: o.Movable},
		{Action: services.WindowFocusable, On: o.Focusable},
	} {
		if !r.On {
			w.queueWindow(r, nil)
		}
	}
	if o.BackgroundColor != nil {
		w.SetBackgroundColor(*o.BackgroundColor)
	}
	if !o.HasShadow {
		if _, ok := w.a.session.Platform().(services.WindowControls); ok {
			w.SetHasShadow(false)
		}
	}
	if o.Vibrancy != "" && o.Vibrancy != "none" {
		w.SetVibrancy(o.Vibrancy)
	}
	if o.Flyout != nil {
		w.PlaceFlyout(*o.Flyout, backend.Size{Width: o.Width, Height: o.Height})
	}
	if o.FullScreen {
		w.SetFullScreen(true)
	} else if o.Maximized {
		w.Maximize()
	}
	if w.id == 0 {
		if w.a.applicationMenu != nil {
			w.SetMenu(nil)
		}
		if o.AutoHideMenu {
			w.SetAutoHideMenu(true)
		}
	} else if w.a.applicationMenu != nil || o.AutoHideMenu {
		// Sub-window MenuBarComponent mounts when the sub-window first presents.
		// Calling MenuPlugin synchronously before Show blocks on menu attachment.
		w.pendingMenu = true
	}
}
func (w *window) StartDrag() {
	w.queueWindow(services.WindowRequest{Action: services.WindowStartDrag}, nil)
}
func (w *window) SetMinimizable(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowMinimizable, On: on}, func() { w.opts.Minimizable = on })
}
func (w *window) IsMinimizable() bool { return w.opts.Minimizable }
func (w *window) SetMaximizable(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowMaximizable, On: on}, func() { w.opts.Maximizable = on })
}
func (w *window) IsMaximizable() bool { return w.opts.Maximizable }
func (w *window) SetClosable(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowClosable, On: on}, func() { w.opts.Closable = on })
}
func (w *window) SetBackgroundColor(c backend.Color) {
	value := uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	w.queueWindow(services.WindowRequest{Action: services.WindowBackgroundColor, A: int(value)}, nil)
	if w.page != nil {
		w.page.SetBackgroundColor(c)
	}
}
func (w *window) SetIcon(data []byte) error {
	n, ok := w.a.session.Platform().(services.WindowIcon)
	if !ok {
		return backend.ErrUnsupported
	}
	pixels, width, height, err := decodeIcon(data)
	if err != nil {
		return err
	}
	return n.SetWindowIcon(pixels, width, height)
}
func (w *window) SetContentProtection(on bool) {
	w.queueMutation(func() error {
		wc, ok := w.a.session.Platform().(services.WindowControls)
		if !ok {
			return backend.ErrUnsupported
		}
		return wc.SetWindowPrivacyMode(w.id, on)
	}, nil)
}
func (w *window) SetHasShadow(on bool) {
	radius := 24.0
	if !on {
		radius = 0
	}
	w.queueMutation(func() error {
		wc, ok := w.a.session.Platform().(services.WindowControls)
		if !ok {
			return backend.ErrUnsupported
		}
		return wc.SetWindowShadow(w.id, on, radius)
	}, func() { w.hasShadow = on })
}
func (w *window) HasShadow() bool { return w.hasShadow }
func (w *window) SetVibrancy(material string) {
	if material == "none" {
		material = ""
	}
	radius := 32.0
	if material == "" {
		radius = 0
	}
	w.queueMutation(func() error {
		wc, ok := w.a.session.Platform().(services.WindowControls)
		if !ok {
			return backend.ErrUnsupported
		}
		return wc.SetWindowBlur(w.id, radius)
	}, func() {
		w.vibrancy = material
		// Opaque XComponent surfaces clear alpha=0 pixels to black; only report
		// a visible backing material when the window itself is transparent.
		w.materialShown = material != "" && w.opts.Transparent
	})
}
func (w *window) ShowsMaterial() bool { return w.materialShown }
func (w *window) SetInputRegion(region []backend.Rect) {
	var copied []backend.Rect
	if region != nil {
		copied = make([]backend.Rect, len(region))
		copy(copied, region)
	}
	w.queueMutation(func() error {
		wc, ok := w.a.session.Platform().(services.WindowControls)
		if !ok {
			return backend.ErrUnsupported
		}
		reset := copied == nil
		var rects []services.Bounds
		if len(copied) > 0 {
			rects = make([]services.Bounds, len(copied))
			for i, r := range copied {
				rects[i] = services.Bounds{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
			}
		}
		return wc.SetWindowInputRegion(w.id, rects, reset)
	}, func() {
		w.inputRegionSet = copied != nil
		w.inputRegion = copied
	})
}
func (w *window) TitleBar() backend.TitleBar {
	if w.opts.Frameless || w.fullscreen || w.opts.HideWindowButtons || w.opts.TitleBarStyle == "" || w.opts.TitleBarStyle == "default" {
		return backend.TitleBar{}
	}
	// Sub-windows render FloatPage's WindowTitleBar above XComponent rather than
	// overlaying window buttons inside the client surface.
	if w.id > 0 {
		return backend.TitleBar{}
	}
	if w.titleBarKnown {
		return w.titleBar
	}
	w.titleBarKnown = true
	if w.id == 0 {
		if wc, ok := w.a.session.Platform().(services.WindowControls); ok {
			if rect, err := wc.WindowTitleButtonRect(w.id); err == nil && rect.Width > 0 && rect.Height > 0 {
				right := max(0, rect.X) + rect.Width
				bottom := max(0, rect.Y) + rect.Height
				w.titleBar = backend.TitleBar{Height: max(w.opts.TitleBarHeight, bottom), Right: right, Bottom: bottom}
				return w.titleBar
			}
		}
	}
	w.titleBar = backend.TitleBar{Height: max(w.opts.TitleBarHeight, 28), Right: 138}
	return w.titleBar
}

// Negative IDs reserve deferred native windows without colliding with real IDs.
func (w *window) ensureSubWindow() error {
	if w.closed {
		return host.ErrClosed
	}
	if w.id >= 0 {
		return nil
	}
	if !w.a.session.Surface().Valid() {
		return host.ErrSurfaceLost
	}
	mw, ok := w.a.session.Platform().(services.MultiWindow)
	if !ok {
		return host.ErrUnsupported
	}
	o := w.opts
	scale := w.a.session.Surface().Scale
	cfg := services.SubWindowConfig{Name: o.Title, Width: float64(o.Width) * scale, Height: float64(o.Height) * scale,
		X: float64(o.X) * scale, Y: float64(o.Y) * scale, Decorations: !o.Frameless, Transparent: o.Transparent,
		Show: w.wantShow, Focus: w.wantFocus, Modal: o.Modal, Independent: o.Parent == nil}
	if o.Center {
		cfg.X, cfg.Y = 0, 0
	}
	if o.StateBounds != nil {
		r := o.StateBounds
		cfg.X, cfg.Y, cfg.Width, cfg.Height = float64(r.X), float64(r.Y), float64(r.Width), float64(r.Height)
	}
	if id, pixels, displays, supported, err := w.initialDisplayPlacement(); supported {
		if err != nil {
			return err
		}
		cfg.HasDisplayID, cfg.DisplayID = true, id
		cfg.X, cfg.Y, cfg.Width, cfg.Height = float64(pixels.X), float64(pixels.Y), float64(pixels.Width), float64(pixels.Height)
		w.seedDisplay(id, displays)
	}
	if c := o.BackgroundColor; c != nil {
		cfg.HasBackground = true
		cfg.BackgroundARGB = uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	}
	id, err := mw.CreateSubWindow(cfg)
	if err != nil {
		return err
	}
	if id <= 0 || w.a.windowByID(id) != nil {
		return fmt.Errorf("mygo: invalid native sub-window ID %d", id)
	}
	w.id, w.created = id, true
	pending := w.pendingWindow
	w.pendingWindow = nil
	for _, fn := range pending {
		fn()
	}
	return nil
}
