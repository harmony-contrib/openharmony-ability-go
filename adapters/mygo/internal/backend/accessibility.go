//go:build mygo_host && !js

package mygo

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (w *window) enableAccessibility() {
	if e, ok := w.a.session.Platform().(services.Environment); ok {
		w.accessibilityEnabled(e.Configuration().AccessibilityEnabled)
	}
}
func (w *window) accessibilityEnabled(enabled bool) {
	changed := w.accessibilityOn != enabled
	w.accessibilityOn = enabled
	if changed && enabled {
		w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.AccessibilityOn})
	}
}
func (w *window) UpdateAccessibility(tree *backend.AccessTree) {
	if w.closed {
		return
	}
	if err := w.updateAccessibility(tree); err != nil {
		w.a.serviceError = err
	}
}
func (w *window) updateAccessibility(tree *backend.AccessTree) error {
	native, ok := w.a.session.Platform().(services.AccessibilityTree)
	if !ok {
		return backend.ErrUnsupported
	}
	var originals []uint64
	if tree != nil {
		for _, n := range tree.Nodes {
			originals = append(originals, n.ID)
		}
	}
	ids, mapping, err := w.accessIDs.Snapshot(originals)
	if err != nil {
		return err
	}
	nodes := make([]services.AccessibilityNode, len(originals))
	roles := map[backend.AccessRole]string{
		backend.RoleGroup: "group", backend.RoleText: "text", backend.RoleButton: "button", backend.RoleLink: "link",
		backend.RoleCheckBox: "checkbox", backend.RoleRadio: "radio", backend.RoleSwitch: "switch", backend.RoleSlider: "slider",
		backend.RoleProgress: "progress", backend.RoleTextField: "textinput", backend.RoleImage: "image", backend.RoleList: "list",
		backend.RoleScroll: "scroll", backend.RoleDialog: "dialog", backend.RolePopup: "popup", backend.RoleTooltip: "text",
		backend.RolePopUpButton: "button", backend.RoleTabList: "tabs", backend.RoleTab: "tab", backend.RoleSplitter: "separator",
		backend.RoleStatus: "text", backend.RoleTable: "grid", backend.RoleRow: "row", backend.RoleCell: "gridcell",
		backend.RoleColumnHeader: "heading", backend.RoleTree: "list", backend.RoleTreeItem: "listitem", backend.RoleListItem: "listitem",
		backend.RoleMenuButton: "button", backend.RoleToolbar: "group", backend.RoleRadioGroup: "group", backend.RoleToggleButton: "button",
		backend.RoleComboBox: "select", backend.RoleDisclosure: "button", backend.RoleMeter: "progress", backend.RoleStepper: "slider",
		backend.RoleColorWell: "button", backend.RoleAlertDialog: "dialog", backend.RoleMenu: "menu", backend.RoleMenuBar: "menubar",
		backend.RoleMenuItem: "menuitem", backend.RoleMenuItemCheckBox: "checkbox", backend.RoleMenuItemRadio: "radio", backend.RoleHeading: "heading",
	}
	if tree != nil {
		for i, n := range tree.Nodes {
			if n.Parent < -1 || n.Parent >= i {
				return fmt.Errorf("mygo: invalid accessibility parent")
			}
			role := roles[n.Role]
			if role == "" {
				role = "group"
			}
			has := func(state backend.AccessStates) bool { return n.States&state != 0 }
			v := services.AccessibilityNode{ID: ids[i], ParentID: -1, Role: role, Label: n.Label, Value: n.Value, Description: n.Description,
				X: n.Bounds.X, Y: n.Bounds.Y, Width: n.Bounds.W, Height: n.Bounds.H,
				Focused: tree.Focus != 0 && n.ID == tree.Focus, Focusable: has(backend.AccessFocusable), Disabled: has(backend.AccessDisabled),
				Checked: has(backend.AccessChecked), Selected: has(backend.AccessSelected), Password: has(backend.AccessPassword),
				HasChecked: n.Role == backend.RoleCheckBox || n.Role == backend.RoleRadio || n.Role == backend.RoleSwitch || n.Role == backend.RoleToggleButton || n.Role == backend.RoleMenuItemCheckBox || n.Role == backend.RoleMenuItemRadio,
				Editable:   (n.Role == backend.RoleTextField || n.Role == backend.RoleComboBox) && !has(backend.AccessReadOnly), Scrollable: n.Role == backend.RoleScroll}
			if n.Parent >= 0 {
				v.ParentID = ids[n.Parent]
				nodes[n.Parent].ChildIDs = append(nodes[n.Parent].ChildIDs, v.ID)
			}
			if !v.Disabled {
				if n.Actions&backend.ActionPress != 0 {
					v.Actions |= services.AccessClick
				}
				if n.Actions&(backend.ActionFocus|backend.ActionScrollIntoView) != 0 {
					v.Actions |= services.AccessFocus
				}
				if n.Actions&backend.ActionIncrement != 0 {
					v.Actions |= services.AccessScrollForward
				}
				if n.Actions&backend.ActionDecrement != 0 {
					v.Actions |= services.AccessScrollBackward
				}
				if n.Actions&backend.ActionSetValue != 0 {
					v.Actions |= services.AccessSetText
				}
				if v.Editable {
					v.Actions |= services.AccessSelectText | services.AccessSetCursor
				}
			}
			nodes[i] = v
		}
	}
	nodes, err = services.RootAccessibilityNodes(nodes)
	if err != nil {
		return err
	}
	if w.id >= 0 {
		if err := native.UpdateAccessibilityTree(w.id, nodes); err != nil {
			return err
		}
	}
	w.accessIDs = mapping
	w.accessTree = nil
	if tree != nil {
		// Resizing reprojects the last snapshot without replaying announcements.
		w.accessTree = &backend.AccessTree{Nodes: slices.Clone(tree.Nodes), Focus: tree.Focus}
		for _, text := range tree.Announcements {
			if err := native.AnnounceAccessibility(text, false); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *window) accessibilityAction(action host.AccessAction) error {
	id, ok := w.accessIDs.Original(action.NodeID)
	if !ok {
		return nil
	}
	event := backend.SurfaceEvent{Kind: backend.AccessAction, ID: id, Text: action.Argument}
	switch uint32(action.Action) {
	case services.AccessClick:
		event.Action = backend.AccessPress
	case services.AccessFocus:
		event.Action = backend.AccessFocus
	case services.AccessScrollForward:
		event.Action = backend.AccessIncrement
	case services.AccessScrollBackward:
		event.Action = backend.AccessDecrement
	case services.AccessSetText:
		event.Action = backend.AccessSetValue
	case services.AccessSelectText, services.AccessSetCursor:
		event.Action = backend.AccessSelectText
		parts := strings.Split(action.Argument, ",")
		if len(parts) < 1 || len(parts) > 2 {
			return fmt.Errorf("mygo: invalid accessibility selection")
		}
		start, err := strconv.ParseInt(parts[0], 10, 32)
		if err != nil {
			return err
		}
		end := start
		if len(parts) == 2 {
			end, err = strconv.ParseInt(parts[1], 10, 32)
			if err != nil {
				return err
			}
		}
		event.From, event.To = int(start), int(end)
	default:
		return nil
	}
	w.handler.SurfaceEvent(event)
	return nil
}
