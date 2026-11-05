//go:build mygo_custom_backend && !js

package mygo

import (
	"github.com/egoist/mygo/backend"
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
	scale := w.a.current.Scale
	if scale <= 0 {
		scale = 1
	}
	if o.StateBounds != nil {
		r := *o.StateBounds
		w.a.queueWindow(services.WindowRequest{Action: services.WindowMove, A: r.X, B: r.Y}, nil)
		w.a.queueWindow(services.WindowRequest{Action: services.WindowResize, A: r.Width, B: r.Height}, nil)
	} else if !o.Center && (o.X != 0 || o.Y != 0) {
		w.a.queueWindow(services.WindowRequest{Action: services.WindowMove, A: int(float64(o.X) * scale), B: int(float64(o.Y) * scale)}, nil)
	}
	if o.Frameless {
		w.a.queueWindow(services.WindowRequest{Action: services.WindowDecorations, On: false}, nil)
	}
	if o.TitleBarStyle == "hidden" || o.TitleBarStyle == "hiddenInset" {
		w.a.queueWindow(services.WindowRequest{Action: services.WindowHeaderVisible, On: false}, nil)
		w.a.queueWindow(services.WindowRequest{Action: services.WindowTitlebarButtonsVisible, On: !o.HideWindowButtons}, nil)
	}
	if o.AlwaysOnTop {
		w.a.queueWindow(services.WindowRequest{Action: services.WindowTopmost, On: true}, nil)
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
			w.a.queueWindow(r, nil)
		}
	}
	if o.BackgroundColor != nil {
		w.SetBackgroundColor(*o.BackgroundColor)
	}
	if o.FullScreen {
		w.SetFullScreen(true)
	} else if o.Maximized {
		w.Maximize()
	}
	if w.a.applicationMenu != nil {
		w.SetMenu(nil)
	}
	if o.AutoHideMenu {
		w.SetAutoHideMenu(true)
	}
}
func (w *window) StartDrag() {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowStartDrag}, nil)
}
func (w *window) SetMinimizable(on bool) {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowMinimizable, On: on}, func() { w.opts.Minimizable = on })
}
func (w *window) IsMinimizable() bool { return w.opts.Minimizable }
func (w *window) SetMaximizable(on bool) {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowMaximizable, On: on}, func() { w.opts.Maximizable = on })
}
func (w *window) IsMaximizable() bool { return w.opts.Maximizable }
func (w *window) SetClosable(on bool) {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowClosable, On: on}, func() { w.opts.Closable = on })
}
func (w *window) SetBackgroundColor(c backend.Color) {
	value := uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	w.a.queueWindow(services.WindowRequest{Action: services.WindowBackgroundColor, A: int(value)}, nil)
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
func (w *window) TitleBar() backend.TitleBar {
	if w.opts.Frameless || w.fullscreen || w.opts.HideWindowButtons || w.opts.TitleBarStyle == "" || w.opts.TitleBarStyle == "default" {
		return backend.TitleBar{}
	}
	return backend.TitleBar{Height: max(w.opts.TitleBarHeight, 28), Right: 138}
}
