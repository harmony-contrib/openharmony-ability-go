package viva

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func (a *Adapter) fileDrop(e host.Event) (app.BackendFrame, error) {
	if a.config.OnFileDrop == nil {
		return app.BackendFrame{}, nil
	}
	phase := app.BackendFileDropOver
	if e.Kind == host.DragLeave {
		phase = app.BackendFileDropLeave
	}
	if e.Kind == host.DragDrop {
		phase = app.BackendFileDropDrop
	}
	event := app.BackendFileDropEvent{Phase: phase, X: float32(e.Drag.X), Y: float32(e.Drag.Y)}
	if e.Kind == host.DragDrop {
		event.Paths = services.LocalFilePaths(e.Drag.URIs)
	}
	frame, accepted, err := a.config.OnFileDrop(event)
	if d, ok := a.session.Platform().(services.Drag); ok && accepted && err == nil {
		// The native contract supports copy/move but has no reject operation.
		err = d.SetDropOperation(0)
	}
	return frame, err
}

func (a *Adapter) updateAccessibility(nodes []app.BackendAccessibilityNode) error {
	native, ok := a.session.Platform().(services.AccessibilityTree)
	if !ok {
		return host.ErrUnsupported
	}
	originals := make([]uint64, len(nodes))
	for i, n := range nodes {
		originals[i] = n.ID.Bits()
	}
	ids, mapping, err := a.accessIDs.Snapshot(originals)
	if err != nil {
		return err
	}
	converted := make([]services.AccessibilityNode, len(nodes))
	roles := map[uint8]string{
		app.BackendA11yRoleApplication: "application", app.BackendA11yRoleGroup: "group",
		app.BackendA11yRoleButton: "button", app.BackendA11yRoleText: "text", app.BackendA11yRoleTextField: "textinput",
		app.BackendA11yRoleCheckbox: "checkbox", app.BackendA11yRoleSlider: "slider", app.BackendA11yRoleImage: "image",
		app.BackendA11yRoleLink: "link", app.BackendA11yRoleRadio: "radio", app.BackendA11yRoleTab: "tab",
		app.BackendA11yRoleMenuItem: "menuitem", app.BackendA11yRoleCombobox: "select", app.BackendA11yRoleSwitch: "switch",
		app.BackendA11yRoleMenu: "menu", app.BackendA11yRoleMenubar: "menubar", app.BackendA11yRoleListBox: "list",
		app.BackendA11yRoleOption: "listitem", app.BackendA11yRoleGrid: "grid", app.BackendA11yRoleGridCell: "gridcell",
		app.BackendA11yRoleHeading: "heading", app.BackendA11yRoleStatus: "text", app.BackendA11yRoleSeparator: "separator",
	}
	for i, n := range nodes {
		role := roles[n.Role]
		if role == "" {
			role = "group"
		}
		desc := n.Description
		if desc == "" {
			desc = n.Hint
		}
		v := services.AccessibilityNode{ID: ids[i], ParentID: -1, Role: role, Label: n.Label, Value: n.Value, Description: desc,
			X: float64(n.X), Y: float64(n.Y), Width: float64(n.Width), Height: float64(n.Height), Focused: n.Focused,
			Focusable: n.Focusable, Disabled: n.Disabled, Checked: n.Checked, Selected: n.Selected, Password: n.Secure,
			HasChecked: n.Role == app.BackendA11yRoleCheckbox || n.Role == app.BackendA11yRoleRadio || n.Role == app.BackendA11yRoleSwitch,
			Editable:   (n.Role == app.BackendA11yRoleTextField || n.Role == app.BackendA11yRoleCombobox) && !n.ReadOnly}
		patterns := n.Patterns()
		if n.Operable() {
			if patterns&(app.BackendPatternInvoke|app.BackendPatternToggle|app.BackendPatternSelectionItem|app.BackendPatternExpandCollapse) != 0 {
				v.Actions |= services.AccessClick
			}
			if n.Focusable {
				v.Actions |= services.AccessFocus
			}
			if patterns&app.BackendPatternRangeValue != 0 {
				v.Actions |= services.AccessScrollForward | services.AccessScrollBackward
			}
			if v.Editable {
				v.Actions |= services.AccessSetText | services.AccessSelectText | services.AccessSetCursor
			}
		}
		converted[i] = v
	}
	rooted, err := services.RootAccessibilityNodes(converted)
	if err != nil {
		return err
	}
	if err := native.UpdateAccessibilityTree(rooted); err != nil {
		return err
	}
	old := make(map[gfx.ID]app.BackendAccessibilityNode, len(a.accessNodes))
	for _, n := range a.accessNodes {
		old[n.ID] = n
	}
	a.accessIDs = mapping
	a.accessNodes = append([]app.BackendAccessibilityNode{}, nodes...)
	for _, n := range nodes {
		before, existed := old[n.ID]
		if n.Live == gfx.LiveOff || !existed || (n.Label == before.Label && n.Value == before.Value) {
			continue
		}
		text := strings.TrimSpace(strings.Join([]string{n.Label, n.Value}, " "))
		if text != "" {
			if err := native.AnnounceAccessibility(text, n.Live == gfx.LiveAssertive); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *Adapter) accessibilityAction(action host.AccessAction) error {
	if a.closed || a.config == nil || a.config.OnAccessibility == nil {
		return nil
	}
	id, ok := a.accessIDs.Original(action.NodeID)
	if !ok {
		return nil
	}
	req := app.BackendAccessibilityRequest{Node: gfx.IDFromBits(id), Text: action.Argument}
	switch uint32(action.Action) {
	case services.AccessClick:
		req.Action = app.BackendAccessibilityPress
	case services.AccessFocus:
		req.Action = app.BackendAccessibilityFocus
	case services.AccessScrollForward:
		req.Action = app.BackendAccessibilityIncrement
	case services.AccessScrollBackward:
		req.Action = app.BackendAccessibilityDecrement
	case services.AccessSetText:
		req.Action = app.BackendAccessibilitySetText
	case services.AccessSelectText, services.AccessSetCursor:
		req.Action = app.BackendAccessibilitySetSelection
		parts := strings.Split(action.Argument, ",")
		if len(parts) < 1 || len(parts) > 2 {
			return fmt.Errorf("viva: invalid accessibility selection")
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
		req.Start, req.End = int32(start), int32(end)
	default:
		return nil
	}
	_, err := a.config.OnAccessibility(req, func(frame app.BackendFrame) error {
		if a.closed || a.config == nil {
			return host.ErrClosed
		}
		changed, err := a.apply(frame, nil)
		if err == nil && changed {
			err = a.session.RequestFrame()
		}
		return err
	})
	return err
}
