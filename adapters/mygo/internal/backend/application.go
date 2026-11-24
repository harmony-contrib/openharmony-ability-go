//go:build mygo_custom_backend && !js

package mygo

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
	"strings"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) watchDeepLinks() {
	if n, ok := a.session.Platform().(services.DeepLink); ok {
		deliver := func(u string) {
			if u != "" {
				_ = a.session.Post(func() {
					if !a.closed && a.handler != nil {
						if notifications, ok := a.session.Platform().(services.NotificationResponses); ok {
							tag, matched, err := notifications.ParseNotificationResponse(u)
							if err != nil {
								a.serviceError = err
								return
							}
							if matched {
								a.handler.NotificationClicked(tag)
								return
							}
						}
						a.handler.OpenURLs([]string{u})
					}
				})
			}
		}
		if !a.initialURLRead {
			u, err := n.InitialURL()
			if err != nil {
				a.serviceError = err
			} else {
				a.initialURLRead = true
				deliver(u)
			}
		}
		n.WatchOpenURL(deliver)
	}
}
func (c appController) SetOpenAtLogin(on bool, _, _, arg string) error {
	if arg != "" {
		return fmt.Errorf("%w: startup arguments", backend.ErrUnsupported)
	}
	if n, ok := c.a.session.Platform().(services.Autostart); ok {
		return n.SetAutostart(on)
	}
	return backend.ErrUnsupported
}
func (c appController) OpenAtLogin(_, _, arg string) bool {
	if arg != "" {
		c.a.serviceError = backend.ErrUnsupported
		return false
	}
	if n, ok := c.a.session.Platform().(services.Autostart); ok {
		v, e := n.AutostartEnabled()
		c.a.serviceError = e
		return e == nil && v
	}
	c.a.serviceError = backend.ErrUnsupported
	return false
}
func (a *Adapter) RegisterHotkey(id int, accelerator, description string) error {
	if a.closed {
		return host.ErrClosed
	}
	n, ok := a.session.Platform().(services.GlobalShortcut)
	if !ok {
		return backend.ErrUnsupported
	}
	accelerator = acceleratorAliases(accelerator)
	canonical, _, _, err := services.ParseShortcut(accelerator)
	if err != nil {
		return err
	}
	if previous, ok := a.hotkeys[id]; ok {
		if previous == canonical {
			return nil
		}
		return fmt.Errorf("mygo: hotkey ID %d already registered", id)
	}
	for _, value := range a.hotkeys {
		if value == canonical {
			return fmt.Errorf("mygo: shortcut already registered")
		}
	}
	if err = n.RegisterShortcut(canonical); err != nil {
		return err
	}
	if a.hotkeys == nil {
		a.hotkeys = map[int]string{}
	}
	a.hotkeys[id] = canonical
	n.WatchShortcuts(func(value string) {
		_ = a.session.Post(func() {
			if a.closed || a.handler == nil {
				return
			}
			canonical, _, _, err := services.ParseShortcut(value)
			if err != nil {
				return
			}
			for id, v := range a.hotkeys {
				if v == canonical {
					a.handler.HotkeyPressed(id)
					return
				}
			}
		})
	})
	return nil
}
func (a *Adapter) UnregisterHotkey(id int) {
	if value, ok := a.hotkeys[id]; ok {
		if n, ok := a.session.Platform().(services.GlobalShortcut); ok {
			a.serviceError = n.UnregisterShortcut(value)
			if a.serviceError == nil {
				delete(a.hotkeys, id)
			}
		}
	}
}
func decodeIcon(data []byte) ([]byte, int, int, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 1024 || config.Height > 1024 {
		return nil, 0, 0, fmt.Errorf("mygo: invalid icon dimensions")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, config.Width, config.Height))
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst.Pix, config.Width, config.Height, nil
}

type tray struct {
	a          *Adapter
	native     services.Statusbar
	id         string
	handler    backend.TrayHandler
	menu       *backend.Menu
	closed     bool
	title, tip string
}

func (a *Adapter) NewTray(name string, h backend.TrayHandler) (backend.Tray, error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	n, ok := a.session.Platform().(services.Statusbar)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	a.nextView++
	t := &tray{a: a, native: n, id: "mygo-tray-" + strconv.FormatUint(a.nextView, 10), handler: h}
	// MyGo sets the real image after NewTray; start with a transparent square.
	if err := n.AddStatusItem(services.StatusItemSpec{ID: t.id, IconRGBA: make([]byte, 4), Width: 1, Height: 1, Tooltip: name}); err != nil {
		return nil, err
	}
	if a.trays == nil {
		a.trays = map[string]*tray{}
	}
	a.trays[t.id] = t
	n.WatchStatusItems(func(id string) {
		_ = a.session.Post(func() {
			if t := a.trays[id]; t != nil && !t.closed && !a.closed && t.handler != nil {
				t.handler.Clicked()
			}
		})
	}, func(id, item string) {
		_ = a.session.Post(func() {
			t := a.trays[id]
			if t == nil || t.closed || a.closed {
				return
			}
			value, err := strconv.Atoi(item)
			if err != nil || findMenu(t.menu, value) == nil {
				return
			}
			if h, ok := t.handler.(interface{ MenuItemClicked(int) }); ok {
				h.MenuItemClicked(value)
			} else {
				a.menuClick(nil, value)
			}
		})
	})
	return t, nil
}
func (t *tray) SetID(string) {} // The native item identity is immutable for its lifetime.
func (t *tray) Dark() bool   { return t.a.Theme().IsDark() }
func (t *tray) SetImage(data []byte, template bool) error {
	if t.closed {
		return backend.ErrUnsupported
	}
	pixels, w, h, err := decodeIcon(data)
	if err != nil {
		return err
	}
	return t.native.UpdateStatusItemIcon(t.id, pixels, w, h)
}
func (t *tray) SetTitle(title string) {
	t.title = title
	t.updateTooltip()
}
func (t *tray) SetTitleMonospaced(bool) {}
func (t *tray) SetToolTip(tip string) {
	t.tip = tip
	t.updateTooltip()
}
func (t *tray) updateTooltip() {
	if t.closed {
		return
	}
	tip := t.tip
	if t.title != "" {
		tip = t.title
		if t.tip != "" {
			tip += " - " + t.tip
		}
	}
	t.a.serviceError = t.native.UpdateStatusItemTooltip(t.id, tip)
}
func (t *tray) updateMenu() {
	if !t.closed {
		t.a.serviceError = t.native.UpdateStatusItemMenu(t.id, menuItems(t.menu))
	}
}
func (t *tray) SetMenu(m *backend.Menu) { t.menu = cloneMenu(m); t.updateMenu() }
func (t *tray) PopUpMenu(m *backend.Menu) {
	if !t.closed {
		t.a.PopupMenu(m, nil, nil)
	}
}
func (t *tray) SetActivatable(bool)  {}
func (t *tray) Bounds() backend.Rect { return backend.Rect{} }
func (t *tray) Destroy() {
	if t.closed {
		return
	}
	t.closed = true
	t.a.serviceError = t.native.RemoveStatusItem(t.id)
	delete(t.a.trays, t.id)
}

var _ backend.Tray = (*tray)(nil)

// MyGo passes public accelerator spellings through to the host unchanged.
func acceleratorAliases(value string) string {
	parts := strings.Split(value, "+")
	for i, p := range parts[:max(0, len(parts)-1)] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "cmdorctrl", "commandorcontrol", "commandorctrl", "cmdorcontrol":
			parts[i] = "Control"
		}
	}
	if len(parts) > 0 {
		i := len(parts) - 1
		switch strings.ToLower(strings.TrimSpace(parts[i])) {
		case "return":
			parts[i] = "Enter"
		case "esc":
			parts[i] = "Escape"
		case "up":
			parts[i] = "ArrowUp"
		case "down":
			parts[i] = "ArrowDown"
		case "left":
			parts[i] = "ArrowLeft"
		case "right":
			parts[i] = "ArrowRight"
		}
	}
	return strings.Join(parts, "+")
}
