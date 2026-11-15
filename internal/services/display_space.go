package services

import "math"

// DisplaySpace uses the same mixed-DPI convention as MyGo's desktop backend:
// display origins use the minimum display scale; coordinates within a display
// use its own scale. Scaling each origin independently would overlap displays.
// The layout is a snapshot; take a new one after display configuration changes.
type DisplaySpace struct {
	displays []Display
	minScale float64
}

func NewDisplaySpace(displays []Display) DisplaySpace {
	s := DisplaySpace{displays: append([]Display(nil), displays...)}
	for i := range s.displays {
		d := &s.displays[i]
		if d.Scale <= 0 || math.IsNaN(d.Scale) || math.IsInf(d.Scale, 0) {
			d.Scale = 1
		}
		if i == 0 || d.Scale < s.minScale {
			s.minScale = d.Scale
		}
	}
	if len(s.displays) == 0 {
		s.minScale = 1
	}
	return s
}

func displayRound(v float64) int { return int(math.Floor(v + .5)) }

// DisplayBounds returns screen-global DIPs for the bounds and work area.
// WorkArea in Display is display-local, in physical pixels, as the display manager reports it.
func (s DisplaySpace) DisplayBounds(id int64) (bounds, work Bounds, scale float64, ok bool) {
	for _, d := range s.displays {
		if d.ID != id {
			continue
		}
		bounds = Bounds{X: displayRound(float64(d.X) / s.minScale), Y: displayRound(float64(d.Y) / s.minScale), Width: displayRound(float64(d.Width) / d.Scale), Height: displayRound(float64(d.Height) / d.Scale)}
		work = bounds
		if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			work.X += displayRound(float64(d.WorkArea.X) / d.Scale)
			work.Y += displayRound(float64(d.WorkArea.Y) / d.Scale)
			work.Width, work.Height = displayRound(float64(d.WorkArea.Width)/d.Scale), displayRound(float64(d.WorkArea.Height)/d.Scale)
		}
		return bounds, work, d.Scale, true
	}
	return Bounds{}, Bounds{}, 1, false
}

// Pointer converts display-local physical pixels into the desktop DIP space.
// Keep an in-display point inside the rounded logical bounds, including scales
// where rounding the display size down would put its last pixel on the edge.
func (s DisplaySpace) Pointer(p PointerLocation) (x, y int, ok bool) {
	if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
		return 0, 0, false
	}
	b, _, scale, ok := s.DisplayBounds(p.DisplayID)
	if !ok {
		return 0, 0, false
	}
	x, y = int(math.Floor(p.X/scale)), int(math.Floor(p.Y/scale))
	for _, d := range s.displays {
		if d.ID == p.DisplayID {
			if p.X >= 0 && p.X < float64(d.Width) && b.Width > 0 {
				x = min(x, b.Width-1)
			}
			if p.Y >= 0 && p.Y < float64(d.Height) && b.Height > 0 {
				y = min(y, b.Height-1)
			}
			break
		}
	}
	return b.X + x, b.Y + y, true
}

// RectOnDisplay converts a display-local physical rectangle to desktop DIPs.
func (s DisplaySpace) RectOnDisplay(id int64, local Bounds) (Bounds, bool) {
	origin, _, scale, ok := s.DisplayBounds(id)
	if !ok {
		return Bounds{}, false
	}
	return Bounds{X: origin.X + displayRound(float64(local.X)/scale),
		Y:     origin.Y + displayRound(float64(local.Y)/scale),
		Width: displayRound(float64(local.Width) / scale), Height: displayRound(float64(local.Height) / scale)}, true
}

func (s DisplaySpace) PhysicalRect(id int64, local Bounds) (Bounds, bool) {
	for _, d := range s.displays {
		if d.ID == id {
			local.X += d.X
			local.Y += d.Y
			return local, true
		}
	}
	return Bounds{}, false
}

func (s DisplaySpace) GlobalPointer(px, py float64) (x, y int, ok bool) {
	if math.IsNaN(px) || math.IsNaN(py) || math.IsInf(px, 0) || math.IsInf(py, 0) {
		return 0, 0, false
	}
	id, _, ok := s.Place(Bounds{X: int(math.Floor(px)), Y: int(math.Floor(py)), Width: 1, Height: 1}, true)
	if !ok {
		return 0, 0, false
	}
	for _, d := range s.displays {
		if d.ID == id {
			return s.Pointer(PointerLocation{DisplayID: id, X: px - float64(d.X), Y: py - float64(d.Y)})
		}
	}
	return 0, 0, false
}

// Place selects the display containing the largest part of a desktop rectangle,
// or the nearest display for a rectangle in the gap between mixed-DPI screens.
// It returns physical pixels relative to that display. physical indicates a
// saved native rectangle, which must not be scaled again during restoration.
func (s DisplaySpace) Place(rect Bounds, physical bool) (id int64, local Bounds, ok bool) {
	if len(s.displays) == 0 || rect.Width <= 0 || rect.Height <= 0 {
		return 0, Bounds{}, false
	}
	chosen, bestArea, bestDistance := 0, -1.0, math.Inf(1)
	for i, d := range s.displays {
		b, _, _, _ := s.DisplayBounds(d.ID)
		if physical {
			b = Bounds{X: d.X, Y: d.Y, Width: d.Width, Height: d.Height}
		}
		left, top := math.Max(float64(rect.X), float64(b.X)), math.Max(float64(rect.Y), float64(b.Y))
		right := math.Min(float64(rect.X)+float64(rect.Width), float64(b.X)+float64(b.Width))
		bottom := math.Min(float64(rect.Y)+float64(rect.Height), float64(b.Y)+float64(b.Height))
		area := math.Max(0, right-left) * math.Max(0, bottom-top)
		dx, dy := math.Max(0, left-right), math.Max(0, top-bottom)
		distance := dx*dx + dy*dy
		if area > bestArea || (area == bestArea && distance < bestDistance) {
			chosen, bestArea, bestDistance = i, area, distance
		}
	}
	d := s.displays[chosen]
	if physical {
		return d.ID, Bounds{X: rect.X - d.X, Y: rect.Y - d.Y, Width: rect.Width, Height: rect.Height}, true
	}
	b, _, scale, _ := s.DisplayBounds(d.ID)
	return d.ID, Bounds{X: displayRound(float64(rect.X-b.X) * scale), Y: displayRound(float64(rect.Y-b.Y) * scale),
		Width: max(1, displayRound(float64(rect.Width)*scale)), Height: max(1, displayRound(float64(rect.Height)*scale))}, true
}
