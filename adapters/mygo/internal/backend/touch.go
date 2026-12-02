//go:build mygo_host && !js

package mygo

import (
	"math"
	"slices"
	"time"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type touchFinger struct {
	id   int32
	x, y float64
}

type touchState struct {
	fingers    []touchFinger
	primaryID  int32
	active     bool
	pinchDist  float64
	pinchAngle float64
}

func (t *touchState) find(id int32) int {
	return slices.IndexFunc(t.fingers, func(f touchFinger) bool { return f.id == id })
}

func (t *touchState) anchorPinch() {
	if len(t.fingers) < 2 {
		t.pinchDist, t.pinchAngle = 0, 0
		return
	}
	a, b := t.fingers[0], t.fingers[1]
	t.pinchDist = math.Hypot(b.x-a.x, b.y-a.y)
	t.pinchAngle = math.Atan2(b.y-a.y, b.x-a.x)
}

func wrapRadians(d float64) float64 {
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d <= -math.Pi {
		d += 2 * math.Pi
	}
	return d
}

func (w *window) sendSurface(ev backend.SurfaceEvent) {
	ev.Mods = w.mods
	w.handler.SurfaceEvent(ev)
}

func (w *window) cancelTouches() {
	if len(w.touch.fingers) == 0 && !w.touch.active {
		return
	}
	for _, f := range w.touch.fingers {
		w.sendSurface(backend.SurfaceEvent{
			Kind: backend.TouchCancel,
			ID:   uint64(uint32(f.id)),
			X:    f.x,
			Y:    f.y,
		})
	}
	w.touch = touchState{}
}

// handleTouch translates a touch host.PointerInput into raw multi-touch events
// (TouchDown/TouchMove/TouchUp/TouchCancel) alongside synthesized pointer and
// two-finger pinch-zoom/rotation events (PointerDown/Move/Up/Cancel/Zoom).
func (w *window) handleTouch(e host.Event) {
	p := e.Pointer
	if p.Action != host.PointerLeave && (!w.touch.active || p.ID == w.touch.primaryID) {
		w.a.pointerID = p.ID
	}
	rawID := uint64(uint32(p.ID))
	button := max(0, int(p.Button)-1)

	switch p.Action {
	case host.PointerDown:
		w.sendSurface(backend.SurfaceEvent{
			Kind:     backend.TouchDown,
			ID:       rawID,
			X:        p.X,
			Y:        p.Y,
			Pressure: p.Pressure,
		})
		if i := w.touch.find(p.ID); i >= 0 {
			w.touch.fingers[i] = touchFinger{id: p.ID, x: p.X, y: p.Y}
		} else {
			w.touch.fingers = append(w.touch.fingers, touchFinger{id: p.ID, x: p.X, y: p.Y})
		}
		switch len(w.touch.fingers) {
		case 1:
			w.touch.primaryID = p.ID
			w.touch.active = true
			w.touch.pinchDist, w.touch.pinchAngle = 0, 0
			counted := w.clicks.Press(button, p.X, p.Y, uint32(e.Time.UnixMilli()), backend.DoubleClick{Time: 500 * time.Millisecond, DX: 5, DY: 5})
			if e.ClickCount > counted {
				counted = e.ClickCount
			}
			w.lastClicks = max(1, counted)
			w.sendSurface(backend.SurfaceEvent{
				Kind:     backend.PointerDown,
				X:        p.X,
				Y:        p.Y,
				Button:   button,
				Clicks:   w.lastClicks,
				Pointer:  backend.PointerTouch,
				Pressure: p.Pressure,
				Touch:    true,
			})
		case 2:
			w.touch.anchorPinch()
			if w.touch.active {
				w.touch.active = false
				primary := w.touch.fingers[0]
				w.sendSurface(backend.SurfaceEvent{
					Kind:     backend.PointerCancel,
					X:        primary.x,
					Y:        primary.y,
					Button:   button,
					Pointer:  backend.PointerTouch,
					Touch:    true,
					Canceled: true,
				})
				w.sendSurface(backend.SurfaceEvent{
					Kind:    backend.PointerLeave,
					Pointer: backend.PointerTouch,
					Touch:   true,
				})
			}
		}

	case host.PointerMove:
		w.sendSurface(backend.SurfaceEvent{
			Kind:     backend.TouchMove,
			ID:       rawID,
			X:        p.X,
			Y:        p.Y,
			Pressure: p.Pressure,
		})
		i := w.touch.find(p.ID)
		if i < 0 {
			if len(w.touch.fingers) == 0 {
				w.sendSurface(backend.SurfaceEvent{
					Kind:     backend.PointerMove,
					X:        p.X,
					Y:        p.Y,
					Button:   button,
					Pointer:  backend.PointerTouch,
					Pressure: p.Pressure,
					Touch:    true,
				})
			}
			return
		}
		w.touch.fingers[i].x, w.touch.fingers[i].y = p.X, p.Y
		if len(w.touch.fingers) == 2 {
			a, b := w.touch.fingers[0], w.touch.fingers[1]
			d := math.Hypot(b.x-a.x, b.y-a.y)
			angle := math.Atan2(b.y-a.y, b.x-a.x)
			cx, cy := (a.x+b.x)/2, (a.y+b.y)/2
			if w.touch.pinchDist > 0 && d > 0 {
				scale := d / w.touch.pinchDist
				rot := wrapRadians(angle - w.touch.pinchAngle)
				if scale != 1 || rot != 0 {
					w.sendSurface(backend.SurfaceEvent{
						Kind:    backend.PointerMove,
						X:       cx,
						Y:       cy,
						Pointer: backend.PointerTouch,
						Touch:   true,
					})
					w.sendSurface(backend.SurfaceEvent{
						Kind:     backend.PointerZoom,
						X:        cx,
						Y:        cy,
						Scale:    scale,
						Rotation: rot,
						Pointer:  backend.PointerTouch,
						Touch:    true,
					})
				}
			}
			w.touch.pinchDist = d
			w.touch.pinchAngle = angle
			return
		}
		if w.touch.active && p.ID == w.touch.primaryID {
			w.sendSurface(backend.SurfaceEvent{
				Kind:     backend.PointerMove,
				X:        p.X,
				Y:        p.Y,
				Button:   button,
				Pointer:  backend.PointerTouch,
				Pressure: p.Pressure,
				Touch:    true,
			})
		}

	case host.PointerUp:
		w.sendSurface(backend.SurfaceEvent{
			Kind:     backend.TouchUp,
			ID:       rawID,
			X:        p.X,
			Y:        p.Y,
			Pressure: p.Pressure,
		})
		i := w.touch.find(p.ID)
		had := i >= 0
		if had {
			w.touch.fingers = slices.Delete(w.touch.fingers, i, i+1)
		}
		w.touch.anchorPinch()
		if (w.touch.active && p.ID == w.touch.primaryID) || (!had && !w.touch.active && len(w.touch.fingers) == 0) {
			w.touch.active = false
			w.sendSurface(backend.SurfaceEvent{
				Kind:     backend.PointerUp,
				X:        p.X,
				Y:        p.Y,
				Button:   button,
				Clicks:   max(1, w.lastClicks),
				Pointer:  backend.PointerTouch,
				Pressure: p.Pressure,
				Touch:    true,
			})
			w.sendSurface(backend.SurfaceEvent{
				Kind:    backend.PointerLeave,
				Pointer: backend.PointerTouch,
				Touch:   true,
			})
		}

	case host.PointerCancel:
		w.sendSurface(backend.SurfaceEvent{
			Kind:     backend.TouchCancel,
			ID:       rawID,
			X:        p.X,
			Y:        p.Y,
			Pressure: p.Pressure,
		})
		i := w.touch.find(p.ID)
		had := i >= 0
		if had {
			w.touch.fingers = slices.Delete(w.touch.fingers, i, i+1)
		}
		w.touch.anchorPinch()
		if (w.touch.active && p.ID == w.touch.primaryID) || (!had && !w.touch.active && len(w.touch.fingers) == 0) {
			w.touch.active = false
			w.sendSurface(backend.SurfaceEvent{
				Kind:     backend.PointerCancel,
				X:        p.X,
				Y:        p.Y,
				Button:   button,
				Pointer:  backend.PointerTouch,
				Touch:    true,
				Canceled: true,
			})
			w.sendSurface(backend.SurfaceEvent{
				Kind:    backend.PointerLeave,
				Pointer: backend.PointerTouch,
				Touch:   true,
			})
		}

	case host.PointerLeave:
		w.sendSurface(backend.SurfaceEvent{
			Kind:    backend.PointerLeave,
			X:       p.X,
			Y:       p.Y,
			Button:  button,
			Pointer: backend.PointerTouch,
			Touch:   true,
		})
	}
}
