package viva

import (
	"errors"
	"fmt"
	backend "github.com/vivaui/viva/host"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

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

func (a *Adapter) SupportsDragPreview() {}

func (a *Adapter) SetQuitRequestHandler(handler func()) { a.quitRequest = handler }
func (a *Adapter) SetReopenHandler(handler func())      { a.reopenHandler = handler }

func classifyOpenTarget(target string) (isFile bool, value string) {
	if strings.HasPrefix(target, "file://") {
		if parsed, err := url.Parse(target); err == nil && parsed.Host == "" && parsed.Path != "" {
			return true, parsed.Path
		}
		return true, target
	}
	if strings.HasPrefix(target, "/") {
		return true, target
	}
	return false, target
}

func (a *Adapter) deliverDeepLinkTarget(target string) {
	if target == "" {
		return
	}
	_ = a.session.Post(func() {
		if a.closed {
			return
		}
		if notifications, ok := a.session.Platform().(services.NotificationResponses); ok {
			tag, matched, err := notifications.ParseNotificationResponse(target)
			if err != nil {
				a.serviceError = err
				return
			}
			if matched {
				if active := a.notifications[tag]; active != nil {
					delete(a.notifications, tag)
					a.syncDeepLinkHandlers()
					if active.onActivate != nil {
						active.onActivate()
					}
				}
				return
			}
		}
		isFile, value := classifyOpenTarget(target)
		if isFile {
			if a.openFile != nil {
				a.openFile(value)
				return
			}
			if len(a.pendingOpenFiles) < 32 {
				a.pendingOpenFiles = append(a.pendingOpenFiles, value)
			}
			return
		}
		if a.openURL != nil {
			a.openURL(value)
			return
		}
		if len(a.pendingOpenURLs) < 32 {
			a.pendingOpenURLs = append(a.pendingOpenURLs, value)
		}
	})
}

func (a *Adapter) syncDeepLinkHandlers() {
	native, ok := a.session.Platform().(services.DeepLink)
	if !ok {
		return
	}
	if a.openURL == nil && a.openFile == nil && len(a.notifications) == 0 {
		native.WatchOpenURL(nil)
		return
	}
	if !a.initialURLRead {
		if initial, err := native.InitialURL(); err != nil {
			a.serviceError = err
		} else {
			a.initialURLRead = true
			a.deliverDeepLinkTarget(initial)
		}
	}
	if a.openFile != nil && len(a.pendingOpenFiles) > 0 {
		queued := append([]string(nil), a.pendingOpenFiles...)
		a.pendingOpenFiles = nil
		_ = a.session.Post(func() {
			if a.closed || a.openFile == nil {
				return
			}
			for _, p := range queued {
				a.openFile(p)
			}
		})
	}
	if a.openURL != nil && len(a.pendingOpenURLs) > 0 {
		queued := append([]string(nil), a.pendingOpenURLs...)
		a.pendingOpenURLs = nil
		_ = a.session.Post(func() {
			if a.closed || a.openURL == nil {
				return
			}
			for _, u := range queued {
				a.openURL(u)
			}
		})
	}
	native.WatchOpenURL(a.deliverDeepLinkTarget)
}

func (a *Adapter) SetOpenURLHandler(handler func(string)) {
	// app installs this on the UI thread. Native watchers already execute there;
	// post delivery so launch registration finishes before application callbacks.
	a.openURL = handler
	a.syncDeepLinkHandlers()
}

func (a *Adapter) SetOpenFileHandler(handler func(string)) {
	a.openFile = handler
	a.syncDeepLinkHandlers()
}

func vivaMenuShortcut(key string, modifiers uint32) string {
	if key == "" {
		return ""
	}
	var parts []string
	if modifiers&(1<<18) != 0 {
		parts = append(parts, "Ctrl")
	}
	if modifiers&(1<<19) != 0 {
		parts = append(parts, "Alt")
	}
	if modifiers&(1<<17) != 0 {
		parts = append(parts, "Shift")
	}
	if modifiers&(1<<20) != 0 {
		parts = append(parts, "Super")
	}
	parts = append(parts, strings.ToUpper(key))
	return strings.Join(parts, "+")
}

func (a *Adapter) SetMenuBar(menus []backend.MenuBarMenu) error {
	native, ok := a.session.Platform().(services.Menu)
	if !ok {
		return fmt.Errorf("%w: the application menu bar", app.ErrUnsupported)
	}
	if a.closed {
		return host.ErrClosed
	}
	actions := map[string]func(){}
	next := 0
	var convert func([]backend.MenuBarItem, bool) []services.MenuItem
	convert = func(items []backend.MenuBarItem, enabled bool) []services.MenuItem {
		out := make([]services.MenuItem, 0, len(items))
		for _, item := range items {
			next++
			id := "menubar-" + strconv.Itoa(next)
			active := enabled && !item.Disabled && !item.Separator
			if active && len(item.Items) == 0 && item.OnSelect != nil {
				actions[id] = item.OnSelect
			}
			out = append(out, services.MenuItem{
				ID:        id,
				Title:     item.Title,
				Enabled:   active,
				Checked:   item.Checked,
				Checkable: item.Checked,
				Separator: item.Separator,
				Shortcut:  vivaMenuShortcut(item.Key, item.Modifiers),
				Children:  convert(item.Items, active),
			})
		}
		return out
	}
	top := make([]services.MenuItem, 0, len(menus))
	for _, menu := range menus {
		next++
		top = append(top, services.MenuItem{
			ID:       "menubar-" + strconv.Itoa(next),
			Title:    menu.Title,
			Enabled:  true,
			Children: convert(menu.Items, true),
		})
	}
	a.menubarActions = actions
	native.WatchMenu(func(id string) {
		_ = a.session.Post(func() {
			if a.closed {
				return
			}
			if fn := a.menubarActions[id]; fn != nil {
				fn()
			}
		})
	}, nil)
	if err := native.SetMenubarItems(max(0, a.id), top); err != nil {
		return vivaError(err)
	}
	return vivaError(native.SetMenubarVisible(max(0, a.id), len(top) > 0))
}

func (a *Adapter) initialWindow(c backend.Config) {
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
	case backend.WindowFrameless:
		apply(services.WindowRequest{Action: services.WindowDecorations, On: false})
	case backend.WindowCustomTitlebar:
		apply(services.WindowRequest{Action: services.WindowHeaderVisible, On: false})
		apply(services.WindowRequest{Action: services.WindowTitlebarButtonsVisible, On: true})
	case backend.WindowPanel:
		apply(services.WindowRequest{Action: services.WindowDecorations, On: false})
		apply(services.WindowRequest{Action: services.WindowTopmost, On: true})
		apply(services.WindowRequest{Action: services.WindowFocusable, On: true})
	case backend.WindowPreview:
		apply(services.WindowRequest{Action: services.WindowDecorations, On: false})
		apply(services.WindowRequest{Action: services.WindowTopmost, On: true})
		apply(services.WindowRequest{Action: services.WindowFocusable, On: false})
		apply(services.WindowRequest{Action: services.WindowTouchable, On: false})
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
	a.syncBackdrop()
}

type statusItem struct {
	a       *Adapter
	native  services.Statusbar
	id      string
	config  backend.StatusItemConfig
	actions map[string]func()
	removed atomic.Bool
}

func (s *statusItem) menu() []services.MenuItem {
	s.actions = map[string]func(){}
	if s.config.Menu == nil {
		return nil
	}
	next := 0
	var convert func([]backend.MenuItem, bool) []services.MenuItem
	convert = func(items []backend.MenuItem, enabled bool) []services.MenuItem {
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
func (a *Adapter) AddStatusItem(c backend.StatusItemConfig) (backend.StatusItem, error) {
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
				dismissed := !a.panelDismissedAt.IsZero() && time.Since(a.panelDismissedAt) < 300*time.Millisecond
				if dismissed {
					a.panelDismissedAt = time.Time{}
				}
				s.config.OnClick(backend.StatusClick{Button: 1, PanelDismissed: dismissed})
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
func (s *statusItem) SetIcon(icon backend.StatusIcon) error {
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
func (s *statusItem) SetHover(func(backend.StatusHover)) bool { return false }
func (s *statusItem) RefreshMenu() {
	if !s.removed.Load() && s.config.Menu != nil {
		s.a.serviceError = s.native.UpdateStatusItemMenu(s.id, s.menu())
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
