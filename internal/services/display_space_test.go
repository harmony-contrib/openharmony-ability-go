package services

import (
	"math"
	"testing"
)

func TestDisplaySpaceMixedScaleAndNegativeOrigins(t *testing.T) {
	for _, tc := range []struct {
		name     string
		displays []Display
		bounds   []Bounds
	}{
		{"mixed right", []Display{{ID: 1, Width: 2560, Height: 1440, Scale: 1}, {ID: 2, X: 2560, Width: 3840, Height: 2160, Scale: 2}}, []Bounds{{Width: 2560, Height: 1440}, {X: 2560, Width: 1920, Height: 1080}}},
		{"left", []Display{{ID: 1, Width: 3840, Height: 2160, Scale: 2}, {ID: 2, X: -2560, Width: 2560, Height: 1440, Scale: 1}}, []Bounds{{Width: 1920, Height: 1080}, {X: -2560, Width: 2560, Height: 1440}}},
		{"last pixel rounds outside", []Display{{ID: 1, Width: 3841, Height: 2161, Scale: 2.5}}, []Bounds{{Width: 1536, Height: 864}}},
		{"fractional", []Display{{ID: 1, Width: 3840, Height: 2160, Scale: 2}, {ID: 2, X: 3840, Y: -647, Width: 2560, Height: 1600, Scale: 1.75}}, []Bounds{{Width: 1920, Height: 1080}, {X: 2194, Y: -370, Width: 1463, Height: 914}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			space := NewDisplaySpace(tc.displays)
			for i, d := range tc.displays {
				b, work, scale, ok := space.DisplayBounds(d.ID)
				if !ok || b != tc.bounds[i] || work != b || scale != d.Scale {
					t.Fatal(i, b, work, scale, ok)
				}
				for _, p := range []PointerLocation{{DisplayID: d.ID}, {DisplayID: d.ID, X: float64(d.Width - 1), Y: float64(d.Height - 1)}} {
					x, y, ok := space.Pointer(p)
					if !ok || x < b.X || x >= b.X+b.Width || y < b.Y || y >= b.Y+b.Height {
						t.Fatal("edge pixel escaped its display", p, x, y, b)
					}
				}
			}
		})
	}
}

func TestDisplaySpaceWorkAreaAndNewSnapshots(t *testing.T) {
	d := []Display{{ID: 1, X: -2000, Y: 200, Width: 2000, Height: 1200, Scale: 2, WorkArea: Bounds{X: 20, Y: 40, Width: 1960, Height: 1120}}}
	old := NewDisplaySpace(d)
	b, work, _, _ := old.DisplayBounds(1)
	if b != (Bounds{X: -1000, Y: 100, Width: 1000, Height: 600}) || work != (Bounds{X: -990, Y: 120, Width: 980, Height: 560}) {
		t.Fatal(b, work)
	}
	d[0].X, d[0].Scale = 0, 1
	b, _, _, _ = NewDisplaySpace(d).DisplayBounds(1)
	if b.X != 0 || b.Width != 2000 {
		t.Fatal("changed layout remained stale", b)
	}
	x, y, ok := old.Pointer(PointerLocation{DisplayID: 1, X: 100, Y: 200})
	if !ok || x != -950 || y != 200 {
		t.Fatal("old snapshot mutated", x, y, ok)
	}
	if _, _, ok := old.Pointer(PointerLocation{DisplayID: 99}); ok {
		t.Fatal("missing display accepted")
	}
	if _, _, ok := old.Pointer(PointerLocation{DisplayID: 1, X: math.NaN()}); ok {
		t.Fatal("NaN accepted")
	}
}

func TestDisplaySpaceWindowPlacementAndNativeRestoration(t *testing.T) {
	space := NewDisplaySpace([]Display{{ID: 1, Width: 1920, Height: 1080, Scale: 1},
		{ID: 2, X: -3840, Y: 200, Width: 3840, Height: 2160, Scale: 2}})
	logical := Bounds{X: -3790, Y: 240, Width: 600, Height: 400}
	id, local, ok := space.Place(logical, false)
	if !ok || id != 2 || local != (Bounds{X: 100, Y: 80, Width: 1200, Height: 800}) {
		t.Fatal(id, local, ok)
	}
	if restored, ok := space.RectOnDisplay(id, local); !ok || restored != logical {
		t.Fatal(restored, ok)
	}
	physical, ok := space.PhysicalRect(id, local)
	if !ok || physical != (Bounds{X: -3740, Y: 280, Width: 1200, Height: 800}) {
		t.Fatal(physical, ok)
	}
	if target, r, ok := space.Place(physical, true); !ok || target != id || r != local {
		t.Fatal(target, r, ok)
	}
	// A narrow gap rectangle is assigned to the nearer display rather than to
	// the first screen in the list, while a spanning one uses largest overlap.
	if target, _, ok := space.Place(Bounds{X: -2000, Y: 300, Width: 20, Height: 30}, false); !ok || target != 2 {
		t.Fatal(target, ok)
	}
	if target, _, ok := space.Place(Bounds{X: -100, Y: 100, Width: 800, Height: 300}, false); !ok || target != 1 {
		t.Fatal(target, ok)
	}
	if _, _, ok := space.Place(Bounds{}, false); ok {
		t.Fatal("zero-sized window accepted")
	}
	if _, ok := space.PhysicalRect(99, local); ok {
		t.Fatal("unknown display accepted")
	}
}
