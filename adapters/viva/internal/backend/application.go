package viva

import (
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
)

func vivaError(err error) error {
	if errors.Is(err, host.ErrUnsupported) {
		return fmt.Errorf("%w: %v", app.ErrUnsupported, err)
	}
	return err
}

func (a *Adapter) SetOpenURLHandler(handler func(string)) {
	// app installs this on the UI thread. Native watchers already execute there;
	// post delivery so launch registration finishes before application callbacks.
	a.openURL = handler
	if native, ok := a.session.Platform().(services.DeepLink); ok {
		if handler == nil {
			native.WatchOpenURL(nil)
			return
		}
		deliver := func(url string) {
			if url != "" {
				_ = a.session.Post(func() {
					if !a.closed && a.openURL != nil {
						a.openURL(url)
					}
				})
			}
		}
		if !a.initialURLRead {
			url, err := native.InitialURL()
			if err != nil {
				a.serviceError = err
			} else {
				a.initialURLRead = true
				deliver(url)
			}
		}
		native.WatchOpenURL(deliver)
	}
}

func (a *Adapter) initialWindow(c app.BackendConfig) {
	apply := func(r services.WindowRequest) {
		if err := a.queueWindow(r); err != nil {
			a.serviceError = err
		}
	}
	scale := a.windowScale()
	if scale <= 0 {
		scale = 1
	}
	px := func(v int) int { return int(float64(v) * scale) }
	if c.Title != "" {
		apply(services.WindowRequest{Action: services.WindowTitle, Text: c.Title})
	}
	if c.MinWidth > 0 || c.MinHeight > 0 {
		apply(services.WindowRequest{Action: services.WindowLimits, A: px(c.MinWidth), B: px(c.MinHeight)})
	}
	if c.HasOrigin {
		if _, ok := a.session.Platform().(services.DesktopWindows); ok {
			_ = a.postWindow(func() { a.serviceError = a.placeDesktopContent(c) })
		} else {
			apply(services.WindowRequest{Action: services.WindowMove, A: int(float64(c.Origin.X) * scale), B: int(float64(c.Origin.Y) * scale)})
		}
	}
	switch c.WindowMode {
	case app.BackendWindowFrameless:
		apply(services.WindowRequest{Action: services.WindowDecorations, On: false})
	case app.BackendWindowCustomTitlebar:
		apply(services.WindowRequest{Action: services.WindowHeaderVisible, On: false})
		apply(services.WindowRequest{Action: services.WindowTitlebarButtonsVisible, On: true})
	}
	if c.Icon.Size != 0 || len(c.Icon.RGBA) != 0 {
		pixels := append([]byte(nil), c.Icon.RGBA...)
		_ = a.session.Post(func() {
			if icon, ok := a.session.Platform().(services.WindowIcon); ok {
				a.serviceError = icon.SetWindowIcon(pixels, c.Icon.Size, c.Icon.Size)
			} else {
				a.serviceError = app.ErrUnsupported
			}
		})
	}
}

type statusItem struct {
	a       *Adapter
	native  services.Statusbar
	id      string
	config  app.BackendStatusItemConfig
	actions map[string]func()
	removed atomic.Bool
}

func (s *statusItem) menu() []services.MenuItem {
	s.actions = map[string]func(){}
	if s.config.Menu == nil {
		return nil
	}
	next := 0
	var convert func([]app.BackendMenuItem, bool) []services.MenuItem
	convert = func(items []app.BackendMenuItem, enabled bool) []services.MenuItem {
		out := make([]services.MenuItem, 0, len(items))
		for _, item := range items {
			next++
			id := strconv.Itoa(next)
			active := enabled && !item.Disabled && !item.Separator
			if active && len(item.Submenu) == 0 {
				s.actions[id] = item.OnSelect
			}
			out = append(out, services.MenuItem{ID: id, Title: item.Title, Enabled: active, Checked: item.Checked, Checkable: item.Checked, Separator: item.Separator, Children: convert(item.Submenu, active)})
		}
		return out
	}
	return convert(s.config.Menu(), true)
}
func (a *Adapter) AddStatusItem(c app.BackendStatusItemConfig) (app.BackendStatusItem, error) {
	native, ok := a.session.Platform().(services.Statusbar)
	if !ok {
		return nil, app.ErrUnsupported
	}
	if a.closed {
		return nil, host.ErrClosed
	}
	if !c.Icon.Valid() {
		return nil, fmt.Errorf("viva: invalid status icon")
	}
	a.statusID++
	s := &statusItem{a: a, native: native, id: strconv.FormatUint(a.statusID, 10), config: c}
	if err := native.AddStatusItem(services.StatusItemSpec{ID: s.id, IconRGBA: c.Icon.RGBA, Width: c.Icon.Size, Height: c.Icon.Size, Tooltip: c.Tooltip, Menu: s.menu()}); err != nil {
		return nil, vivaError(err)
	}
	if a.statusItems == nil {
		a.statusItems = map[string]*statusItem{}
	}
	a.statusItems[s.id] = s
	native.WatchStatusItems(func(id string) {
		_ = a.session.Post(func() {
			s := a.statusItems[id]
			if s == nil || s.removed.Load() || a.closed {
				return
			}
			if s.config.Menu != nil {
				a.serviceError = native.UpdateStatusItemMenu(id, s.menu())
			}
			if s.config.OnClick != nil {
				s.config.OnClick(app.BackendStatusClick{Button: 1})
			}
		})
	}, func(id, menuID string) {
		_ = a.session.Post(func() {
			s := a.statusItems[id]
			if s != nil && !s.removed.Load() && !a.closed {
				if f := s.actions[menuID]; f != nil {
					f()
				}
			}
		})
	})
	return s, nil
}
func (s *statusItem) SetIcon(icon app.BackendStatusIcon) error {
	if s.removed.Load() {
		return host.ErrClosed
	}
	if !icon.Valid() {
		return fmt.Errorf("viva: invalid status icon")
	}
	return vivaError(s.native.UpdateStatusItemIcon(s.id, icon.RGBA, icon.Size, icon.Size))
}
func (s *statusItem) SetTooltip(text string) {
	if !s.removed.Load() {
		s.a.serviceError = s.native.UpdateStatusItemTooltip(s.id, text)
	}
}
func (s *statusItem) Remove() {
	if s.removed.Swap(true) {
		return
	}
	_ = s.a.session.Post(func() { s.a.serviceError = s.native.RemoveStatusItem(s.id); delete(s.a.statusItems, s.id) })
}

// The platform has no taskbar progress API; keep the failure visible in diagnostics.
func (a *Adapter) SetProgress(fraction float32) { a.serviceError = host.ErrUnsupported } // No platform taskbar progress surface.
