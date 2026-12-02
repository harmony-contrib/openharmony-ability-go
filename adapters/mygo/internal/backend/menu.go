//go:build mygo_host && !js

package mygo

import (
	"encoding/base64"
	"fmt"
	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"strconv"
	"strings"
)

func cloneMenu(m *backend.Menu) *backend.Menu {
	if m == nil {
		return nil
	}
	out := *m
	out.Items = nil
	for _, v := range m.Items {
		if v != nil {
			item := *v
			item.Submenu = cloneMenu(v.Submenu)
			out.Items = append(out.Items, &item)
		}
	}
	return &out
}
func menuItems(m *backend.Menu) []services.MenuItem {
	if m == nil {
		return nil
	}
	var out []services.MenuItem
	for _, i := range m.Items {
		if i == nil || !i.Visible {
			continue
		}
		icon := ""
		if i.Icon != nil {
			icon = base64.StdEncoding.EncodeToString(i.Icon.PNG)
		}
		out = append(out, services.MenuItem{Icon: icon, ID: strconv.Itoa(i.ID), Title: i.LabelWithSubtitle(), Enabled: i.Enabled, Checked: i.Checked, Checkable: i.Type == backend.MenuItemCheckbox || i.Type == backend.MenuItemRadio, Separator: i.Type == backend.MenuItemSeparator, Shortcut: acceleratorAliases(i.Accelerator), Children: menuItems(i.Submenu)})
	}
	return out
}
func findMenu(m *backend.Menu, id int) *backend.MenuItem {
	if m != nil {
		for _, i := range m.Items {
			if i == nil || !i.Visible || !i.Enabled || i.Type == backend.MenuItemSeparator {
				continue
			}
			if i.ID == id && i.Submenu == nil {
				return i
			}
			if v := findMenu(i.Submenu, id); v != nil {
				return v
			}
		}
	}
	return nil
}

type popupWait struct {
	menu   *backend.Menu
	window *window
	chosen int
	done   bool
}

func popupWindowMatches(w *window, windowID string) bool {
	if windowID == "" {
		return true
	}
	if w == nil || w.id <= 0 {
		return windowID == "main" || windowID == "0"
	}
	return windowID == strconv.Itoa(w.id)
}

func (a *Adapter) watchMenu() (services.Menu, error) {
	n, ok := a.session.Platform().(services.Menu)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	n.WatchMenu(func(id string) {
		_ = a.session.Post(func() {
			if a.closed {
				return
			}
			if strings.HasPrefix(id, "edit:") {
				a.handleEditMenuClick(id)
				return
			}
			value, err := strconv.Atoi(id)
			if err != nil {
				return
			}
			if a.popupWait != nil && !a.popupWait.done && findMenu(a.popupWait.menu, value) != nil {
				a.popupWait.chosen = value
				a.popupWait.done = true
				a.Wake()
				return
			}
			if a.popupMenu != nil && findMenu(a.popupMenu, value) != nil {
				a.menuClick(a.popupWindow, value)
				return
			}
			if a.mainWindow() != nil && a.mainWindow().menu != nil && findMenu(a.mainWindow().menu, value) != nil {
				a.menuClick(a.mainWindow(), value)
				return
			}
			if findMenu(a.applicationMenu, value) != nil {
				a.menuClick(nil, value)
			}
		})
	}, nil)
	if cw, ok := a.session.Platform().(services.MenuCloseWatcher); ok {
		cw.WatchMenuClose(func(windowID string) {
			_ = a.session.Post(func() {
				if a.closed {
					return
				}
				if a.popupWait != nil && !a.popupWait.done && popupWindowMatches(a.popupWait.window, windowID) {
					a.popupWait.done = true
					a.Wake()
				}
			})
		})
	}
	return n, nil
}
func (a *Adapter) menuClick(w *window, id int) {
	if w != nil {
		if !w.closed && w.handler != nil {
			w.handler.MenuItemClicked(id)
		}
	} else if a.handler != nil {
		a.handler.MenuItemClicked(id)
	}
}
func (a *Adapter) SetApplicationMenu(m *backend.Menu) {
	n, err := a.watchMenu()
	if err != nil {
		a.serviceError = err
		return
	}
	next := cloneMenu(m)
	if a.mainWindow() == nil || a.mainWindow().menu == nil {
		err = n.SetMenubarItems(0, menuItems(next))
	}
	a.serviceError = err
	if err == nil {
		a.applicationMenu = next
	}
}
func (w *window) SetMenu(m *backend.Menu) {
	n, err := w.a.watchMenu()
	if err != nil {
		w.a.serviceError = err
		return
	}
	next := cloneMenu(m)
	shown := next
	if shown == nil {
		shown = w.a.applicationMenu
	}
	err = n.SetMenubarItems(max(0, w.id), menuItems(shown))
	w.a.serviceError = err
	if err == nil {
		w.menu = next
	}
}
func (w *window) SetAutoHideMenu(on bool) {
	if n, ok := w.a.session.Platform().(services.Menu); ok {
		w.a.serviceError = n.SetMenubarVisible(max(0, w.id), !on)
		if w.a.serviceError == nil {
			w.opts.AutoHideMenu = on
		}
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (a *Adapter) PopupMenu(m *backend.Menu, win backend.Window, pos *backend.Point) {
	n, err := a.watchMenu()
	if err != nil {
		a.serviceError = err
		return
	}
	var w *window
	if win != nil {
		var ok bool
		w, ok = win.(*window)
		if !ok || w.a != a || w.closed {
			a.serviceError = backend.ErrUnsupported
			return
		}
	}
	cloned := cloneMenu(m)
	items := menuItems(cloned)
	if len(items) == 0 {
		return
	}
	x, y := 0, 0
	if pos != nil {
		x, y = pos.X, pos.Y
	}
	popupID := 0
	if w != nil {
		popupID = max(0, w.id)
	}
	_, blocking := a.session.Platform().(services.MenuCloseWatcher)
	prevMenu, prevWindow, prevWait := a.popupMenu, a.popupWindow, a.popupWait
	var wait *popupWait
	if blocking {
		wait = &popupWait{menu: cloned, window: w}
		a.popupWait = wait
	}
	a.popupMenu, a.popupWindow = cloned, w
	a.serviceError = n.PopupMenu(popupID, items, x, y, pos != nil)
	if a.serviceError != nil {
		a.popupMenu, a.popupWindow, a.popupWait = prevMenu, prevWindow, prevWait
		return
	}
	if !blocking {
		return
	}
	for !wait.done && !a.closed && (w == nil || !w.closed) {
		if err := a.session.Step(); err != nil {
			break
		}
	}
	a.popupMenu, a.popupWindow, a.popupWait = prevMenu, prevWindow, prevWait
	if wait.chosen != 0 && !a.closed {
		a.menuClick(w, wait.chosen)
	}
}
func updateMenu(m *backend.Menu, item *backend.MenuItem) {
	if m != nil {
		for i, v := range m.Items {
			if v == nil {
				continue
			}
			if v.ID == item.ID {
				c := *item
				c.Submenu = cloneMenu(item.Submenu)
				m.Items[i] = &c
			} else {
				updateMenu(v.Submenu, item)
			}
		}
	}
}
func (a *Adapter) UpdateMenuItem(item *backend.MenuItem) {
	if item == nil {
		return
	}
	updateMenu(a.applicationMenu, item)
	if a.mainWindow() != nil {
		updateMenu(a.mainWindow().menu, item)
	}
	updateMenu(a.popupMenu, item)
	if n, ok := a.session.Platform().(services.Menu); ok {
		m := a.applicationMenu
		if a.mainWindow() != nil && a.mainWindow().menu != nil {
			m = a.mainWindow().menu
		}
		a.serviceError = n.SetMenubarItems(0, menuItems(m))
	} else {
		a.serviceError = backend.ErrUnsupported
	}
	for _, t := range a.trays {
		updateMenu(t.menu, item)
		t.updateMenu()
	}
}
func (a *Adapter) ActivateMenuItem(handle uintptr, path []string) error {
	if a.closed {
		return host.ErrClosed
	}
	if len(path) == 0 {
		return fmt.Errorf("mygo: empty menu path")
	}
	if _, ok := a.session.Platform().(services.Menu); !ok {
		return backend.ErrUnsupported
	}
	m := a.applicationMenu
	var w *window
	if handle != 0 {
		if a.mainWindow() == nil || a.mainWindow().Handle() != handle {
			return fmt.Errorf("mygo: unknown window")
		}
		if a.mainWindow().menu != nil {
			m = a.mainWindow().menu
			w = a.mainWindow()
		}
	}
	for depth, label := range path {
		var found *backend.MenuItem
		if m != nil {
			for _, item := range m.Items {
				if item != nil && item.Visible && item.Label == label {
					found = item
					break
				}
			}
		}
		if found == nil || !found.Enabled || found.Type == backend.MenuItemSeparator {
			return fmt.Errorf("mygo: menu item unavailable: %q", label)
		}
		if depth == len(path)-1 {
			if found.Submenu != nil {
				return fmt.Errorf("mygo: menu path ends at submenu")
			}
			a.menuClick(w, found.ID)
			return nil
		}
		m = found.Submenu
	}
	return fmt.Errorf("mygo: invalid menu path")
}

var _ backend.MenuAutomation = (*Adapter)(nil)
