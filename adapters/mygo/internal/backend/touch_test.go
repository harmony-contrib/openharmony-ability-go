//go:build mygo_host && !js

package mygo

import (
	"math"
	"testing"
	"time"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type touchRecorder struct {
	surfaceEventRecorder
}

func (*touchRecorder) Blurred() {}
func (*touchRecorder) Focused() {}

func touchTestWindow(t *testing.T) (*Adapter, *touchRecorder) {
	t.Helper()
	a, _, _ := adapterServices()
	rec := &touchRecorder{}
	if _, err := a.NewWindow(&backend.WindowOptions{Title: "Touch", Surface: true}, rec); err != nil {
		t.Fatal(err)
	}
	drain(t, a)
	rec.recorded = nil
	return a, rec
}

func TestTouchMultiFingerPinchRotationAndRawTouches(t *testing.T) {
	a, h := touchTestWindow(t)
	now := time.Unix(200, 0)

	send := func(dt time.Duration, p host.Pointer) {
		p.Touch = true
		p.Button = 1
		if err := a.Event(a.session, host.Event{Kind: host.PointerInput, Time: now.Add(dt), Pointer: p}); err != nil {
			t.Fatal(err)
		}
	}

	// Single-finger tap sequence emits raw touches and pointer press/move/up/leave.
	send(0, host.Pointer{Action: host.PointerDown, ID: 1, X: 100, Y: 100, Pressure: 0.6})
	send(16*time.Millisecond, host.Pointer{Action: host.PointerMove, ID: 1, X: 102, Y: 104, Pressure: 0.7})
	send(32*time.Millisecond, host.Pointer{Action: host.PointerUp, ID: 1, X: 102, Y: 104, Pressure: 0.2})

	wantSingle := []backend.SurfaceEventKind{
		backend.TouchDown, backend.PointerDown,
		backend.TouchMove, backend.PointerMove,
		backend.TouchUp, backend.PointerUp, backend.PointerLeave,
	}
	if len(h.recorded) != len(wantSingle) {
		t.Fatalf("single-finger events = %d, want %d: %+v", len(h.recorded), len(wantSingle), h.recorded)
	}
	for i, want := range wantSingle {
		if h.recorded[i].Kind != want {
			t.Fatalf("event[%d].Kind = %v, want %v", i, h.recorded[i].Kind, want)
		}
	}
	if !h.recorded[1].Touch || h.recorded[1].Pointer != backend.PointerTouch || h.recorded[1].Pressure != 0.6 {
		t.Fatalf("PointerDown metadata = %+v", h.recorded[1])
	}
	if h.recorded[0].ID != 1 || h.recorded[0].Pressure != 0.6 {
		t.Fatalf("TouchDown metadata = %+v", h.recorded[0])
	}

	// Two-finger pinch: second finger cancels primary press, simultaneous moves zoom and rotate.
	h.recorded = nil
	send(100*time.Millisecond, host.Pointer{Action: host.PointerDown, ID: 10, X: 100, Y: 200})
	send(116*time.Millisecond, host.Pointer{Action: host.PointerDown, ID: 11, X: 200, Y: 200})

	// Second finger must NOT emit a second PointerDown; it cancels finger 10's press.
	pointerDowns, pointerCancels, touchDowns := 0, 0, 0
	for _, ev := range h.recorded {
		switch ev.Kind {
		case backend.PointerDown:
			pointerDowns++
		case backend.PointerCancel:
			pointerCancels++
		case backend.TouchDown:
			touchDowns++
		}
	}
	if touchDowns != 2 || pointerDowns != 1 || pointerCancels != 1 {
		t.Fatalf("pinch start: touchDowns=%d pointerDowns=%d pointerCancels=%d events=%+v", touchDowns, pointerDowns, pointerCancels, h.recorded)
	}

	// Spread from distance 100 (horizontal) to distance 200 (vertical, rotated +90° clockwise around midpoint (150, 200)).
	h.recorded = nil
	send(132*time.Millisecond, host.Pointer{Action: host.PointerMove, ID: 10, X: 150, Y: 100})
	send(132*time.Millisecond, host.Pointer{Action: host.PointerMove, ID: 11, X: 150, Y: 300})

	totalScale := 1.0
	totalRot := 0.0
	touchMoves := 0
	var lastZoom backend.SurfaceEvent
	for _, ev := range h.recorded {
		switch ev.Kind {
		case backend.TouchMove:
			touchMoves++
		case backend.PointerZoom:
			totalScale *= ev.Scale
			totalRot += ev.Rotation
			lastZoom = ev
		}
	}
	if touchMoves != 2 {
		t.Fatalf("touchMoves = %d, want 2", touchMoves)
	}
	if math.Abs(totalScale-2.0) > 1e-6 {
		t.Fatalf("total pinch scale = %v, want 2.0", totalScale)
	}
	if math.Abs(totalRot-math.Pi/2) > 1e-6 {
		t.Fatalf("total pinch rotation = %v, want %v", totalRot, math.Pi/2)
	}
	if math.Abs(lastZoom.X-150) > 1e-6 || math.Abs(lastZoom.Y-200) > 1e-6 || !lastZoom.Touch {
		t.Fatalf("lastZoom = %+v, want center (150,200) with Touch=true", lastZoom)
	}

	// Lifting fingers after a pinch emits raw TouchUp only (no spurious PointerUp click).
	h.recorded = nil
	send(148*time.Millisecond, host.Pointer{Action: host.PointerUp, ID: 11, X: 150, Y: 300})
	send(164*time.Millisecond, host.Pointer{Action: host.PointerUp, ID: 10, X: 150, Y: 100})
	touchUps, pointerUps := 0, 0
	for _, ev := range h.recorded {
		if ev.Kind == backend.TouchUp {
			touchUps++
		}
		if ev.Kind == backend.PointerUp {
			pointerUps++
		}
	}
	if touchUps != 2 || pointerUps != 0 {
		t.Fatalf("after pinch lift: touchUps=%d pointerUps=%d events=%+v", touchUps, pointerUps, h.recorded)
	}
}

func TestTouchThirdFingerReanchorAndFocusLossCancel(t *testing.T) {
	a, h := touchTestWindow(t)
	now := time.Unix(300, 0)
	send := func(dt time.Duration, p host.Pointer) {
		p.Touch = true
		p.Button = 1
		if err := a.Event(a.session, host.Event{Kind: host.PointerInput, Time: now.Add(dt), Pointer: p}); err != nil {
			t.Fatal(err)
		}
	}

	// Three fingers down; lift 3rd finger -> pinch re-anchors without jump; blur cancels remaining touches.
	send(0, host.Pointer{Action: host.PointerDown, ID: 1, X: 100, Y: 100})
	send(10*time.Millisecond, host.Pointer{Action: host.PointerDown, ID: 2, X: 200, Y: 100})
	send(20*time.Millisecond, host.Pointer{Action: host.PointerDown, ID: 3, X: 150, Y: 250})
	send(30*time.Millisecond, host.Pointer{Action: host.PointerUp, ID: 3, X: 150, Y: 250})

	h.recorded = nil
	if err := a.Event(a.session, host.Event{Kind: host.FocusChanged, Focused: false}); err != nil {
		t.Fatal(err)
	}
	cancels := 0
	for _, ev := range h.recorded {
		if ev.Kind == backend.TouchCancel {
			cancels++
		}
	}
	if cancels != 2 {
		t.Fatalf("focus loss TouchCancel count = %d, want 2: %+v", cancels, h.recorded)
	}

	// After focus loss clears touches, a fresh single-finger tap emits PointerDown cleanly.
	h.recorded = nil
	send(200*time.Millisecond, host.Pointer{Action: host.PointerDown, ID: 1, X: 50, Y: 50})
	sawDown := false
	for _, ev := range h.recorded {
		if ev.Kind == backend.PointerDown && ev.Touch {
			sawDown = true
		}
	}
	if !sawDown {
		t.Fatalf("expected fresh single-finger PointerDown after focus loss, got %+v", h.recorded)
	}
}
