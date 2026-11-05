//go:build openharmony && cgo

package cgo

/*
#include "services.h"
*/
import "C"
import (
	"fmt"
	"strconv"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *cArena) menu(items []services.MenuItem, depth int, total *int) C.OHAbility_MenuItemDataList {
	if depth > 16 || len(items) > 4096-*total {
		a.err = fmt.Errorf("ability: menu too large")
		return C.OHAbility_MenuItemDataList{}
	}
	*total += len(items)
	mem := a.alloc(len(items), unsafe.Sizeof(C.OHAbility_MenuItemData{}))
	if mem == nil {
		return C.OHAbility_MenuItemDataList{}
	}
	data := unsafe.Slice((*C.OHAbility_MenuItemData)(mem), len(items))
	for i, item := range items {
		kind := "item"
		if item.Icon != "" {
			kind = "icon"
		}
		if item.Checkable || item.Checked {
			kind = "check"
		}
		if item.Action != "" {
			kind = "predefined"
		}
		if len(item.Children) > 0 {
			kind = "submenu"
		}
		if item.Separator {
			kind = "separator"
		}
		data[i] = C.OHAbility_MenuItemData{id: a.str(item.ID), item_type: a.str(kind), has_text: true, text: a.str(item.Title), has_enabled: true, enabled: C.bool(item.Enabled), has_checked: true, checked: C.bool(item.Checked), has_accelerator: C.bool(item.Shortcut != ""), accelerator: a.str(item.Shortcut), has_icon: C.bool(item.Icon != ""), icon: a.str(item.Icon), has_predefined_type: C.bool(item.Action != ""), predefined_type: a.str(item.Action)}
		if len(item.Children) > 0 {
			data[i].has_submenu_items = true
			data[i].submenu_items = a.menu(item.Children, depth+1, total)
		}
	}
	return C.OHAbility_MenuItemDataList{data: (*C.OHAbility_MenuItemData)(mem), length: C.size_t(len(items))}
}
func (p *Platform) SetMenubarItems(windowID int, items []services.MenuItem) error {
	a := new(cArena)
	defer a.free()
	total := 0
	r := C.OHAbility_MenuSetMenubarItemsRequest{window_id: a.str(strconv.Itoa(windowID)), items: a.menu(items, 0, &total)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Menu_SetMenubarItems(t, &r) })
}
func (p *Platform) SetMenubarVisible(windowID int, visible bool) error {
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_MenuSetVisibleRequest{window_id: a.str(strconv.Itoa(windowID)), visible: C.bool(visible)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Menu_SetMenubarVisible(t, &r) })
}
func (p *Platform) PopupMenu(windowID int, items []services.MenuItem, x, y int, hasPosition bool) error {
	a := new(cArena)
	defer a.free()
	total := 0
	r := C.OHAbility_MenuPopupItemsRequest{window_id: a.str(strconv.Itoa(windowID)), items: a.menu(items, 0, &total), has_x: C.bool(hasPosition), x: C.double(x), has_y: C.bool(hasPosition), y: C.double(y)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Menu_PopupItems(t, &r) })
}
func (p *Platform) ExecutePredefinedMenu(action string) error {
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_MenuPredefinedRequest{action: a.str(action)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Menu_ExecutePredefined(t, &r) })
}
func validStatusIcon(rgba []byte, width, height int) error {
	if width < 1 || height < 1 || width > 1024 || height > 1024 || len(rgba) != width*height*4 {
		return fmt.Errorf("ability: invalid status icon")
	}
	if width != height {
		return fmt.Errorf("%w: non-square status icon", host.ErrUnsupported)
	}
	return nil
}
func (a *cArena) statusMenu(items []services.MenuItem) C.OHAbility_NestedVecStatusBarMenuItemDataList {
	out := C.OHAbility_NestedVecStatusBarMenuItemDataList{}
	if len(items) > 256 {
		a.err = fmt.Errorf("ability: too many status menu items")
		return out
	}
	mem := a.alloc(len(items), unsafe.Sizeof(C.OHAbility_StatusBarMenuItemData{}))
	if mem == nil {
		return out
	}
	data := unsafe.Slice((*C.OHAbility_StatusBarMenuItemData)(mem), len(items))
	for i, item := range items {
		if item.Separator || !item.Enabled || item.Shortcut != "" || item.Icon != "" || item.Action != "" || len(item.Children) > 256 {
			a.err = fmt.Errorf("%w: status menu options", host.ErrUnsupported)
			return out
		}
		action := C.OHAbility_StatusBarMenuActionData{ability_name: a.str("EntryAbility"), has_menu_code: true, menu_code: a.str(item.ID), has_notify_only: true, notify_only: true}
		data[i] = C.OHAbility_StatusBarMenuItemData{title: a.str(item.Title), has_menu_code: true, menu_code: a.str(item.ID), has_menu_action: true, menu_action: action, has_options: true, options: C.OHAbility_StatusBarMenuOptionsData{has_selected: true, selected: C.bool(item.Checked)}}
		if len(item.Children) > 0 {
			subMem := a.alloc(len(item.Children), unsafe.Sizeof(C.OHAbility_StatusBarSubMenuItemData{}))
			if subMem == nil {
				return out
			}
			sub := unsafe.Slice((*C.OHAbility_StatusBarSubMenuItemData)(subMem), len(item.Children))
			for j, child := range item.Children {
				if child.Separator || !child.Enabled || len(child.Children) > 0 || child.Shortcut != "" || child.Icon != "" || child.Action != "" {
					a.err = fmt.Errorf("%w: status submenu options", host.ErrUnsupported)
					return out
				}
				ca := action
				ca.menu_code = a.str(child.ID)
				sub[j] = C.OHAbility_StatusBarSubMenuItemData{sub_title: a.str(child.Title), has_menu_code: true, menu_code: ca.menu_code, menu_action: ca, has_options: true, options: C.OHAbility_StatusBarMenuOptionsData{has_selected: true, selected: C.bool(child.Checked)}}
			}
			data[i].has_sub_menu = true
			data[i].sub_menu = C.OHAbility_StatusBarSubMenuItemDataList{data: (*C.OHAbility_StatusBarSubMenuItemData)(subMem), length: C.size_t(len(sub))}
		}
	}
	groupMem := a.alloc(1, unsafe.Sizeof(C.OHAbility_StatusBarMenuItemDataList{}))
	if groupMem == nil {
		return out
	}
	*(*C.OHAbility_StatusBarMenuItemDataList)(groupMem) = C.OHAbility_StatusBarMenuItemDataList{data: (*C.OHAbility_StatusBarMenuItemData)(mem), length: C.size_t(len(items))}
	return C.OHAbility_NestedVecStatusBarMenuItemDataList{data: (*C.OHAbility_StatusBarMenuItemDataList)(groupMem), length: 1}
}
func (p *Platform) AddStatusItem(spec services.StatusItemSpec) error {
	if spec.ID == "" {
		return fmt.Errorf("ability: empty status ID")
	}
	if p.statusID != "" {
		return fmt.Errorf("%w: only one application status item", host.ErrUnsupported)
	}
	if err := validStatusIcon(spec.IconRGBA, spec.Width, spec.Height); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	pixels := a.bytes(spec.IconRGBA)
	// Without a QuickOperation UIExtensionAbility, an empty name enables icon clicks.
	r := C.OHAbility_StatusBarAddItemsRequest{has_white_icon: true, white_icon: pixels, has_black_icon: true, black_icon: pixels, icon_size: C.uint32_t(spec.Width), ability_name: a.str(""), title: a.str(spec.ID), height: C.uint32_t(spec.Height), has_hover_tips: true, hover_tips: a.str(spec.Tooltip), has_menu_groups: true, menu_groups: a.statusMenu(spec.Menu)}
	if a.err != nil {
		return a.err
	}
	err := acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Statusbar_AddItems(t, &r) })
	if err == nil {
		p.statusID = spec.ID
	}
	return err
}
func (p *Platform) statusItem(id string) error {
	if id == "" || id != p.statusID {
		return fmt.Errorf("ability: unknown status item %q", id)
	}
	return nil
}
func (p *Platform) UpdateStatusItemIcon(id string, rgba []byte, width, height int) error {
	if err := p.statusItem(id); err != nil {
		return err
	}
	if err := validStatusIcon(rgba, width, height); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	pixels := a.bytes(rgba)
	r := C.OHAbility_StatusBarUpdateIconRequest{has_white_icon: true, white_icon: pixels, has_black_icon: true, black_icon: pixels, icon_size: C.uint32_t(width)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Statusbar_UpdateIcon(t, &r) })
}
func (p *Platform) UpdateStatusItemTooltip(id, tooltip string) error {
	if err := p.statusItem(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_StatusBarUpdateTipsRequest{tips: a.str(tooltip)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Statusbar_UpdateTips(t, &r) })
}
func (p *Platform) UpdateStatusItemMenu(id string, items []services.MenuItem) error {
	if err := p.statusItem(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_StatusBarUpdateMenuItemsRequest{menu_groups: a.statusMenu(items)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Statusbar_UpdateMenuItems(t, &r) })
}
func (p *Platform) RemoveStatusItem(id string) error {
	if err := p.statusItem(id); err != nil {
		return err
	}
	r := C.OHAbility_StatusBarRemoveRequest{}
	err := acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Statusbar_Remove(t, &r) })
	if err == nil {
		p.statusID = ""
	}
	return err
}
