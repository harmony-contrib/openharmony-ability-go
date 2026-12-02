//go:build openharmony && cgo

package cgo

/*
#include "services.h"
*/
import "C"
import (
	"fmt"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (p *Platform) SetTabs(windowID int, tabs []services.NavigationTab, selected int) error {
	if len(tabs) == 0 {
		return fmt.Errorf("ability: SetTabs requires at least one tab")
	}
	a := new(cArena)
	defer a.free()
	mem := a.alloc(len(tabs), unsafe.Sizeof(C.OHAbility_NavigationTabItem{}))
	if mem == nil {
		return a.err
	}
	items := unsafe.Slice((*C.OHAbility_NavigationTabItem)(mem), len(tabs))
	for i, tab := range tabs {
		item := C.OHAbility_NavigationTabItem{
			title:      a.str(tab.Title),
			has_symbol: C.bool(tab.Symbol != ""),
			symbol:     a.str(tab.Symbol),
			has_badge:  C.bool(tab.Badge != ""),
			badge:      a.str(tab.Badge),
			window_id:  C.int64_t(tab.WindowID),
		}
		if len(tab.IconPNG) > 0 {
			item.has_icon_png = true
			item.icon_png = a.bytes(tab.IconPNG)
		}
		items[i] = item
	}
	if a.err != nil {
		return a.err
	}
	req := C.OHAbility_NavigationSetTabsRequest{
		window_id: C.int64_t(windowID),
		tabs: C.OHAbility_NavigationTabItemList{
			data:   (*C.OHAbility_NavigationTabItem)(mem),
			length: C.size_t(len(items)),
		},
		selected: C.int32_t(selected),
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SetTabs(t, &req) })
}

func (p *Platform) SelectTab(windowID, index int) error {
	req := C.OHAbility_NavigationSelectTabRequest{
		window_id: C.int64_t(windowID),
		index:     C.int32_t(index),
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SelectTab(t, &req) })
}

func (p *Platform) SetTabBadge(windowID, index int, badge string) error {
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_NavigationSetTabBadgeRequest{
		window_id: C.int64_t(windowID),
		index:     C.int32_t(index),
		badge:     a.str(badge),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SetTabBadge(t, &req) })
}

func (p *Platform) SetTabTitle(windowID, index int, title string) error {
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_NavigationSetTabTitleRequest{
		window_id: C.int64_t(windowID),
		index:     C.int32_t(index),
		title:     a.str(title),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SetTabTitle(t, &req) })
}

func (p *Platform) CloseTabs(windowID int) error {
	req := C.OHAbility_NavigationCloseTabsRequest{
		window_id: C.int64_t(windowID),
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_CloseTabs(t, &req) })
}

func (p *Platform) SetBarItems(windowID int, items []services.NavigationBarItem) error {
	a := new(cArena)
	defer a.free()
	var list C.OHAbility_NavigationBarItemList
	if len(items) > 0 {
		mem := a.alloc(len(items), unsafe.Sizeof(C.OHAbility_NavigationBarItem{}))
		if mem == nil {
			return a.err
		}
		native := unsafe.Slice((*C.OHAbility_NavigationBarItem)(mem), len(items))
		for i, it := range items {
			entry := C.OHAbility_NavigationBarItem{
				id:         C.int32_t(it.ID),
				title:      a.str(it.Title),
				has_symbol: C.bool(it.Symbol != ""),
				symbol:     a.str(it.Symbol),
			}
			if len(it.IconPNG) > 0 {
				entry.has_icon_png = true
				entry.icon_png = a.bytes(it.IconPNG)
			}
			native[i] = entry
		}
		list = C.OHAbility_NavigationBarItemList{
			data:   (*C.OHAbility_NavigationBarItem)(mem),
			length: C.size_t(len(native)),
		}
	}
	if a.err != nil {
		return a.err
	}
	req := C.OHAbility_NavigationSetBarItemsRequest{
		window_id: C.int64_t(windowID),
		items:     list,
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SetBarItems(t, &req) })
}

func (p *Platform) SetStack(windowID int, screens []services.NavigationStackScreen, showRootBar bool) error {
	a := new(cArena)
	defer a.free()
	var list C.OHAbility_NavigationStackScreenList
	if len(screens) > 0 {
		mem := a.alloc(len(screens), unsafe.Sizeof(C.OHAbility_NavigationStackScreen{}))
		if mem == nil {
			return a.err
		}
		native := unsafe.Slice((*C.OHAbility_NavigationStackScreen)(mem), len(screens))
		for i, s := range screens {
			native[i] = C.OHAbility_NavigationStackScreen{
				key:   a.str(s.Key),
				title: a.str(s.Title),
			}
		}
		list = C.OHAbility_NavigationStackScreenList{
			data:   (*C.OHAbility_NavigationStackScreen)(mem),
			length: C.size_t(len(native)),
		}
	}
	if a.err != nil {
		return a.err
	}
	req := C.OHAbility_NavigationSetStackRequest{
		window_id:     C.int64_t(windowID),
		screens:       list,
		show_root_bar: C.bool(showRootBar),
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_SetStack(t, &req) })
}

func (p *Platform) PushWindow(parentWindowID, childWindowID int, title string, animated bool) error {
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_NavigationPushWindowRequest{
		parent_window_id: C.int64_t(parentWindowID),
		child_window_id:  C.int64_t(childWindowID),
		title:            a.str(title),
		animated:         C.bool(animated),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_PushWindow(t, &req) })
}

func (p *Platform) PopWindow(windowID int, animated bool) error {
	req := C.OHAbility_NavigationPopWindowRequest{
		window_id: C.int64_t(windowID),
		animated:  C.bool(animated),
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Navigation_PopWindow(t, &req) })
}

func (p *Platform) WatchNavigation(callbacks services.NavigationCallbacks) {
	p.navMu.Lock()
	p.navCallbacks = callbacks
	p.navMu.Unlock()
}

//export GoAbilityNavigationEvent
func GoAbilityNavigationEvent(kind C.int, windowID C.int64_t, value C.int32_t) C.int {
	s := activeSession()
	if s == nil {
		return 0
	}
	wid, val := int(windowID), int(value)
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.navMu.RLock()
		cb := p.navCallbacks
		p.navMu.RUnlock()
		switch int(kind) {
		case 1:
			if cb.TabSelected != nil {
				cb.TabSelected(wid, val)
			}
		case 2:
			if cb.WindowPopped != nil {
				cb.WindowPopped(wid)
			}
		case 3:
			if cb.StackPopped != nil {
				cb.StackPopped(wid, val)
			}
		case 4:
			if cb.BarItemClicked != nil {
				cb.BarItemClicked(wid, val)
			}
		}
	}); err != nil {
		report(err)
		return 0
	}
	return 1
}

var _ services.Navigation = (*Platform)(nil)
