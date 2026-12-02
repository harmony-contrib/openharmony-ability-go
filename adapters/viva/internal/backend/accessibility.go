package viva

import (
	"fmt"
	backend "github.com/vivaui/viva/host"
	"strconv"
	"strings"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/gfx"
)

func (a *Adapter) fileDrop(e host.Event) (backend.Frame, error) {
	if a.config.OnFileDrop == nil {
		return backend.Frame{}, nil
	}
	phase := backend.FileDropOver
	if e.Kind == host.DragLeave {
		phase = backend.FileDropLeave
	}
	if e.Kind == host.DragDrop {
		phase = backend.FileDropDrop
	}
	event := backend.FileDropEvent{Phase: phase, X: float32(e.Drag.X), Y: float32(e.Drag.Y)}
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

func (a *Adapter) updateAccessibility(nodes []backend.AccessibilityNode) error {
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
		backend.A11yRoleApplication: "application", backend.A11yRoleGroup: "group",
		backend.A11yRoleButton: "button", backend.A11yRoleText: "text", backend.A11yRoleTextField: "textinput",
		backend.A11yRoleCheckbox: "checkbox", backend.A11yRoleSlider: "slider", backend.A11yRoleImage: "image",
		backend.A11yRoleLink: "link", backend.A11yRoleRadio: "radio", backend.A11yRoleTab: "tab",
		backend.A11yRoleMenuItem: "menuitem", backend.A11yRoleCombobox: "select", backend.A11yRoleSwitch: "switch",
		backend.A11yRoleMenu: "menu", backend.A11yRoleMenubar: "menubar", backend.A11yRoleListBox: "list",
		backend.A11yRoleOption: "listitem", backend.A11yRoleGrid: "grid", backend.A11yRoleGridCell: "gridcell",
		backend.A11yRoleHeading: "heading", backend.A11yRoleStatus: "text", backend.A11yRoleSeparator: "separator",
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
			HasChecked: n.Role == backend.A11yRoleCheckbox || n.Role == backend.A11yRoleRadio || n.Role == backend.A11yRoleSwitch,
			Editable:   (n.Role == backend.A11yRoleTextField || n.Role == backend.A11yRoleCombobox) && !n.ReadOnly}
		patterns := n.Patterns()
		if n.Operable() {
			if patterns&(backend.PatternInvoke|backend.PatternToggle|backend.PatternSelectionItem|backend.PatternExpandCollapse) != 0 {
				v.Actions |= services.AccessClick
			}
			if n.Focusable {
				v.Actions |= services.AccessFocus
			}
			if patterns&backend.PatternRangeValue != 0 {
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
	if a.id >= 0 {
		if err := native.UpdateAccessibilityTree(a.id, rooted); err != nil {
			return err
		}
	}
	old := make(map[gfx.ID]backend.AccessibilityNode, len(a.accessNodes))
	for _, n := range a.accessNodes {
		old[n.ID] = n
	}
	a.accessIDs = mapping
	a.accessNodes = append([]backend.AccessibilityNode{}, nodes...)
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
	req := backend.AccessibilityRequest{Node: gfx.IDFromBits(id), Text: action.Argument}
	switch uint32(action.Action) {
	case services.AccessClick:
		req.Action = backend.AccessibilityPress
	case services.AccessFocus:
		req.Action = backend.AccessibilityFocus
	case services.AccessScrollForward:
		req.Action = backend.AccessibilityIncrement
	case services.AccessScrollBackward:
		req.Action = backend.AccessibilityDecrement
	case services.AccessSetText:
		req.Action = backend.AccessibilitySetText
	case services.AccessSelectText, services.AccessSetCursor:
		req.Action = backend.AccessibilitySetSelection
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
	_, err := a.config.OnAccessibility(req, func(frame backend.Frame) error {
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
