package services

import (
	"reflect"
	"testing"
)

func TestAccessibilityIdentitiesAndForest(t *testing.T) {
	var mapping AccessibilityIDs
	ids, current, err := mapping.Snapshot([]uint64{1<<63 | 1, 1<<63 | 2})
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := RootAccessibilityNodes([]AccessibilityNode{{ID: ids[0], ParentID: -1, X: 10, Y: 20, Width: 20, Height: 30}, {ID: ids[1], ParentID: -1, X: -2, Width: 3, Height: 8}})
	if err != nil || len(nodes) != 3 || nodes[0].X != -2 || nodes[0].Width != 32 || nodes[0].Height != 50 || !reflect.DeepEqual(nodes[0].ChildIDs, ids) || nodes[1].ParentID != 0 {
		t.Fatal(nodes, err)
	}
	reordered, next, err := current.Snapshot([]uint64{1<<63 | 2, 1<<63 | 1})
	if err != nil || !reflect.DeepEqual(reordered, []int64{ids[1], ids[0]}) {
		t.Fatal(reordered, err)
	}
	_, next, _ = next.Snapshot(nil)
	if _, ok := next.Original(ids[0]); ok {
		t.Fatal("retired ID remained actionable")
	}
	replaced, _, _ := next.Snapshot([]uint64{1<<63 | 1})
	if replaced[0] == ids[0] {
		t.Fatal("retired ID reused")
	}
	if _, _, err := current.Snapshot([]uint64{1, 1}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, ok := current.Original(ids[0]); !ok {
		t.Fatal("failed snapshot mutated mapping")
	}
}

func TestLocalFilePaths(t *testing.T) {
	got := LocalFilePaths([]string{"file:///tmp/a%20b", "/tmp/plain%20name", "file://localhost/tmp/a", "file://server/tmp/b", "https://host/file", "file:///tmp/%00bad", "relative"})
	if !reflect.DeepEqual(got, []string{"/tmp/a b", "/tmp/plain%20name", "/tmp/a"}) {
		t.Fatal(got)
	}
}
