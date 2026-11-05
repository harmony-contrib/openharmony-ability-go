package services

import (
	"fmt"
	"math"
)

// ArkUI native action bits, kept here so framework cores stay platform-neutral.
const (
	AccessClick          uint32 = 0x10
	AccessFocus          uint32 = 0x40
	AccessScrollForward  uint32 = 0x100
	AccessScrollBackward uint32 = 0x200
	AccessSelectText     uint32 = 0x2000
	AccessSetText        uint32 = 0x4000
	AccessSetCursor      uint32 = 0x100000
)

// AccessibilityIDs maps framework identities into ArkUI's signed 32-bit IDs.
// Zero is reserved for a synthetic root. Retired IDs are never reused, so
// queued actions for removed nodes cannot target a different node.
type AccessibilityIDs struct {
	next    int64
	forward map[uint64]int64
	reverse map[int64]uint64
}

func (m AccessibilityIDs) Snapshot(originals []uint64) ([]int64, AccessibilityIDs, error) {
	n := AccessibilityIDs{next: m.next, forward: make(map[uint64]int64), reverse: make(map[int64]uint64)}
	if len(originals) > 4096 {
		return nil, m, fmt.Errorf("ability: accessibility tree too large")
	}
	ids := make([]int64, len(originals))
	for i, original := range originals {
		if _, exists := n.forward[original]; exists {
			return nil, m, fmt.Errorf("ability: duplicate accessibility ID")
		}
		id, exists := m.forward[original]
		if !exists {
			if n.next == math.MaxInt32 {
				return nil, m, fmt.Errorf("ability: accessibility IDs exhausted")
			}
			n.next++
			id = n.next
		}
		ids[i], n.forward[original], n.reverse[id] = id, id, original
	}
	return ids, n, nil
}
func (m AccessibilityIDs) Original(id int64) (uint64, bool) { v, ok := m.reverse[id]; return v, ok }

// RootAccessibilityNodes wraps a forest in one root and preserves traversal
// order. Input IDs must be positive; ParentID -1 denotes a top-level node.
func RootAccessibilityNodes(nodes []AccessibilityNode) ([]AccessibilityNode, error) {
	if len(nodes) == 0 {
		return nil, nil
	}
	root := AccessibilityNode{ID: 0, ParentID: -1, Role: "group"}
	x, y, right, bottom := nodes[0].X, nodes[0].Y, nodes[0].X+nodes[0].Width, nodes[0].Y+nodes[0].Height
	for _, n := range nodes {
		if n.ParentID == -1 {
			root.ChildIDs = append(root.ChildIDs, n.ID)
		}
		x, y = min(x, n.X), min(y, n.Y)
		right, bottom = max(right, n.X+n.Width), max(bottom, n.Y+n.Height)
	}
	if len(root.ChildIDs) == 1 {
		return nodes, nil
	}
	if len(root.ChildIDs) == 0 || len(nodes) >= 4096 {
		return nil, fmt.Errorf("ability: invalid accessibility roots")
	}
	root.X, root.Y, root.Width, root.Height = x, y, right-x, bottom-y
	out := make([]AccessibilityNode, 1, len(nodes)+1)
	out[0] = root
	for _, n := range nodes {
		if n.ParentID == -1 {
			n.ParentID = 0
		}
		out = append(out, n)
	}
	return out, nil
}
