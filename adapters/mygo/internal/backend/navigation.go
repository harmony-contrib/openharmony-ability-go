//go:build mygo_host && !js

package mygo

import (
	"errors"
	"slices"
	"strconv"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

// mobileNavigationAdapter wraps *Adapter on phone/tablet form factors to expose
// backend.NavigationBackend without changing desktop (2in1/pc) multi-window behavior.
type mobileNavigationAdapter struct {
	*Adapter
}

var (
	_ backend.Backend           = mobileNavigationAdapter{}
	_ backend.DeviceBackend     = mobileNavigationAdapter{}
	_ backend.PluginBackend     = mobileNavigationAdapter{}
	_ backend.NavigationBackend = mobileNavigationAdapter{}
	_ backend.StackSurface      = (*window)(nil)
)

// IsMobile reports whether the host is a mobile phone or tablet form factor.
// Desktop ("2in1"/"pc") and generic/unspecified ("default"/"") hosts return false
// so desktop multi-window behavior stays unchanged.
func (a *Adapter) IsMobile() bool {
	switch a.DeviceType() {
	case "phone", "tablet":
		return true
	default:
		return false
	}
}

func (a *Adapter) navigationService() services.Navigation {
	if a.session == nil {
		return nil
	}
	nav, _ := a.session.Platform().(services.Navigation)
	return nav
}

func (a *Adapter) mobileNavigationEnabled() bool {
	return a.IsMobile() && a.navigationService() != nil
}

// Backend returns the backend.Backend to register with MyGo.
// On mobile devices with the ohos.navigation plugin, it exposes NavigationBackend
// (tabs + pushed window stack). On 2in1 desktops it returns *Adapter directly so
// MyGo keeps multi-window behavior.
func (a *Adapter) Backend() backend.Backend {
	if a.mobileNavigationEnabled() {
		return mobileNavigationAdapter{a}
	}
	return a
}

func (a *Adapter) watchNavigation() {
	if a.navWatched {
		return
	}
	nav := a.navigationService()
	if nav == nil {
		return
	}
	a.navWatched = true
	nav.WatchNavigation(services.NavigationCallbacks{
		TabSelected: func(_ int, index int) {
			_ = a.session.Post(func() {
				if a.closed || a.activeTabs == nil {
					return
				}
				a.activeTabs.handleUserSelect(index)
			})
		},
		WindowPopped: func(windowID int) {
			_ = a.session.Post(func() {
				if a.closed {
					return
				}
				a.handleWindowPopped(windowID)
			})
		},
		StackPopped: func(windowID, toDepth int) {
			_ = a.session.Post(func() {
				if a.closed {
					return
				}
				a.handleStackPopped(windowID, toDepth)
			})
		},
		BarItemClicked: func(windowID, itemID int) {
			_ = a.session.Post(func() {
				if a.closed {
					return
				}
				a.handleBarItemClicked(windowID, itemID)
			})
		},
	})
}

func (a *Adapter) activeMobileWindow() *window {
	for i := len(a.mobileShown) - 1; i >= 0; i-- {
		if w := a.mobileShown[i]; w != nil && !w.closed {
			return w
		}
	}
	return nil
}

func (a *Adapter) unshowMobile(w *window) {
	if i := slices.Index(a.mobileShown, w); i >= 0 {
		a.mobileShown = slices.Delete(a.mobileShown, i, i+1)
	}
}

func (a *Adapter) refocusMobile(old *window) {
	front := a.activeMobileWindow()
	if old == front {
		if front != nil {
			front.syncMobilePresentation(true)
		}
		return
	}
	if old != nil && !old.closed {
		old.syncMobilePresentation(false)
		if old.focused {
			old.focused = false
			if old.handler != nil {
				old.handler.Blurred()
				old.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceBlur})
			}
		}
		if old.handler != nil && old.opts.Surface {
			old.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceHidden})
		}
	}
	if front != nil && !front.closed {
		front.visible = true
		front.syncMobilePresentation(true)
		if !front.focused {
			front.focused = true
			if front.handler != nil {
				front.handler.Focused()
				front.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFocus})
			}
		}
		if front.handler != nil && front.opts.Surface {
			// Clear any stale requested flag set while front was occluded off-screen,
			// so RequestFrame always schedules a real host VSync to repaint the shared surface.
			front.requested.Store(false)
			front.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceShown})
			front.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceResize, Mods: front.mods})
			front.RequestFrame()
		}
	}
	a.syncBackAvailable()
}

func (w *window) hostWindowID() int {
	if w.logical {
		return 0
	}
	return w.id
}

func (w *window) syncMobilePresentation(active bool) {
	if w.page != nil && !w.page.closed {
		if active {
			w.visible = true
			w.syncPage()
		} else {
			_ = w.page.native.SetWebViewVisible(w.page.id, false)
		}
	}
	if !active {
		for _, v := range w.webViews {
			if v != w.page && !v.closed && v.placed {
				_ = v.native.SetWebViewVisible(v.id, false)
				v.placed = false
			}
		}
	}
}

type mobileTabBar struct {
	a       *Adapter
	tabs    []*window
	handler backend.TabsHandler
	closed  bool
}

func (m mobileNavigationAdapter) NewTabs(tabs []backend.Tab, h backend.TabsHandler) (backend.TabBar, error) {
	a := m.Adapter
	if a.closed {
		return nil, host.ErrClosed
	}
	nav := a.navigationService()
	if nav == nil {
		return nil, backend.ErrUnsupported
	}
	if len(tabs) == 0 {
		return nil, errors.New("mygo: NewTabs needs a tab")
	}
	a.watchNavigation()
	old := a.activeMobileWindow()
	if old == nil {
		old = a.mainWindow()
	}
	bar := &mobileTabBar{
		a:       a,
		tabs:    make([]*window, len(tabs)),
		handler: h,
	}
	navTabs := make([]services.NavigationTab, len(tabs))
	for i, tab := range tabs {
		w, ok := tab.Window.(*window)
		if !ok || w == nil || w.closed {
			return nil, errors.New("mygo: invalid tab window")
		}
		bar.tabs[i] = w
		w.visible = true
		w.tabBar = bar
		w.tabIndex = i
		a.unshowMobile(w)
		a.mobileShown = append(a.mobileShown, w)
		navTabs[i] = services.NavigationTab{
			Title:    tab.Title,
			Symbol:   tab.Symbol,
			IconPNG:  slices.Clone(tab.Icon),
			WindowID: w.id,
		}
	}
	// Make tab 0 the front-most window.
	first := bar.tabs[0]
	a.unshowMobile(first)
	a.mobileShown = append(a.mobileShown, first)
	if err := nav.SetTabs(0, navTabs, 0); err != nil {
		a.serviceError = err
		return nil, err
	}
	a.activeTabs = bar
	a.refocusMobile(old)
	return bar, nil
}

func (t *mobileTabBar) fronted(index int) {
	if index < 0 || index >= len(t.tabs) {
		return
	}
	a := t.a
	old := a.activeMobileWindow()
	var mine, rest []*window
	for _, w := range a.mobileShown {
		if w.tabBar == t && w.tabIndex == index {
			mine = append(mine, w)
		} else {
			rest = append(rest, w)
		}
	}
	a.mobileShown = append(rest, mine...)
	a.refocusMobile(old)
}

func (t *mobileTabBar) handleUserSelect(index int) {
	if t.closed || index < 0 || index >= len(t.tabs) {
		return
	}
	t.fronted(index)
	if t.handler != nil {
		t.handler.TabSelected(index)
	}
}

func (t *mobileTabBar) Select(i int) {
	if t.closed || i < 0 || i >= len(t.tabs) {
		return
	}
	t.fronted(i)
	if nav := t.a.navigationService(); nav != nil {
		if err := nav.SelectTab(0, i); err != nil {
			t.a.serviceError = err
		}
	}
}

func (t *mobileTabBar) SetBadge(i int, badge string) {
	if t.closed || i < 0 || i >= len(t.tabs) {
		return
	}
	if nav := t.a.navigationService(); nav != nil {
		if err := nav.SetTabBadge(0, i, badge); err != nil {
			t.a.serviceError = err
		}
	}
}

func (t *mobileTabBar) SetTitle(i int, title string) {
	if t.closed || i < 0 || i >= len(t.tabs) {
		return
	}
	if nav := t.a.navigationService(); nav != nil {
		if err := nav.SetTabTitle(0, i, title); err != nil {
			t.a.serviceError = err
		}
	}
}

func (t *mobileTabBar) Close() {
	if t.closed {
		return
	}
	t.closed = true
	if t.a.activeTabs == t {
		t.a.activeTabs = nil
	}
	if nav := t.a.navigationService(); nav != nil {
		if err := nav.CloseTabs(0); err != nil {
			t.a.serviceError = err
		}
	}
}

func (m mobileNavigationAdapter) PushWindow(parent, child backend.Window, animated bool) {
	a := m.Adapter
	p, ok1 := parent.(*window)
	c, ok2 := child.(*window)
	if !ok1 || !ok2 || p == nil || c == nil || p.closed || c.closed {
		return
	}
	nav := a.navigationService()
	if nav == nil {
		return
	}
	a.watchNavigation()
	old := a.activeMobileWindow()
	if old == nil {
		old = p
	}
	// Ensure parent is in the mobile stack before pushing child over it.
	if slices.Index(a.mobileShown, p) < 0 {
		a.mobileShown = append(a.mobileShown, p)
	}
	c.tabBar = p.tabBar
	c.tabIndex = p.tabIndex
	c.pushedParent = p
	c.visible = true
	a.unshowMobile(c)
	a.mobileShown = append(a.mobileShown, c)
	if err := nav.PushWindow(p.id, c.id, c.opts.Title, animated); err != nil {
		a.serviceError = err
	}
	a.refocusMobile(old)
}

func (m mobileNavigationAdapter) PopWindow(win backend.Window, animated bool) {
	a := m.Adapter
	w, ok := win.(*window)
	if !ok || w == nil || w.closed {
		return
	}
	old := a.activeMobileWindow()
	a.unshowMobile(w)
	w.pushedParent = nil
	if nav := a.navigationService(); nav != nil {
		if err := nav.PopWindow(w.id, animated); err != nil {
			a.serviceError = err
		}
	}
	a.refocusMobile(old)
	if nh, ok := w.handler.(backend.NavigationHandler); ok {
		nh.Popped()
	} else {
		w.Close()
	}
}

func (a *Adapter) handleWindowPopped(windowID int) {
	w := a.windowByID(windowID)
	if w == nil || w.closed {
		return
	}
	old := a.activeMobileWindow()
	a.unshowMobile(w)
	w.pushedParent = nil
	a.refocusMobile(old)
	if nh, ok := w.handler.(backend.NavigationHandler); ok {
		nh.Popped()
	} else {
		w.Close()
	}
}

func (a *Adapter) handleStackPopped(windowID, toDepth int) {
	w := a.windowByID(windowID)
	if w == nil {
		w = a.activeMobileWindow()
	}
	if w == nil || w.closed {
		return
	}
	if toDepth < 0 {
		toDepth = 0
	}
	w.stackDepth = toDepth
	a.syncBackAvailable()
	if w.handler != nil {
		w.handler.SurfaceEvent(backend.SurfaceEvent{
			Kind: backend.SurfaceStackPopped,
			To:   toDepth,
		})
	}
}

func (a *Adapter) handleBarItemClicked(windowID, itemID int) {
	w := a.windowByID(windowID)
	if w == nil {
		w = a.activeMobileWindow()
	}
	if w == nil || w.closed {
		return
	}
	idx := itemID - 1
	if idx < 0 || idx >= len(w.barItems) {
		return
	}
	if fn := w.barItems[idx].OnClick; fn != nil {
		fn()
	}
}

// ─── StackSurface on *window ────────────────────────────────────────────────

// CanStack reports whether w can host a native mobile navigation stack bar.
// Returns false on 2in1 desktops and for OwnScene windows.
func (w *window) CanStack() bool {
	if w == nil || w.closed || w.a == nil || w.opts.OwnScene {
		return false
	}
	return w.a.mobileNavigationEnabled()
}

// StackMoves reports false: ArkTS renders the native top navigation bar while
// ui.Router animates transitions in the native surface below (same as Android).
func (w *window) StackMoves() bool {
	return false
}

// SetStack updates the native top navigation bar stack for w.
func (w *window) SetStack(screens []backend.StackScreen) {
	if w == nil || w.closed || w.a == nil {
		return
	}
	nav := w.a.navigationService()
	if nav == nil {
		return
	}
	w.a.watchNavigation()
	w.stackDepth = len(screens)
	list := make([]services.NavigationStackScreen, len(screens))
	for i, s := range screens {
		list[i] = services.NavigationStackScreen{
			Key:   strconv.FormatUint(s.Key, 10),
			Title: s.Title,
		}
	}
	showRootBar := len(screens) > 0 && (screens[0].Title != "" || len(w.barItems) > 0)
	if err := nav.SetStack(w.id, list, showRootBar); err != nil {
		w.a.serviceError = err
	}
	w.a.syncBackAvailable()
}

// StackShown is a no-op because StackMoves() is false.
func (w *window) StackShown() {}
