package host

import (
	"testing"
	"time"
)

type inputHandler struct {
	handlerTest
	events []Event
}

func (h *inputHandler) Event(_ *Session, e Event) error { h.events = append(h.events, e); return nil }
func inputSession(t *testing.T) (*Session, func(Event) Event) {
	t.Helper()
	s := New(new(platformTest))
	h := new(inputHandler)
	if err := s.Attach(h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, func(e Event) Event {
		t.Helper()
		if err := s.Dispatch(e); err != nil {
			t.Fatal(err)
		}
		return h.events[len(h.events)-1]
	}
}
func TestInputModifiers(t *testing.T) {
	_, send := inputSession(t)
	key := func(code int32, down bool) Event {
		return send(Event{Kind: KeyInput, Key: Key{Code: code, Down: down}})
	}
	key(2047, true)
	key(2048, true)
	key(2072, true)
	if e := send(Event{Kind: PointerInput}); e.Modifiers != ModShift|ModCtrl {
		t.Fatal(e.Modifiers)
	}
	key(2047, false) // releasing left Shift must preserve right Shift
	if e := send(Event{Kind: ScrollInput}); e.Modifiers != ModShift|ModCtrl {
		t.Fatal(e.Modifiers)
	}
	if e := send(Event{Kind: PointerInput, Modifiers: ModAlt}); e.Modifiers != ModAlt {
		t.Fatal("overwrote native modifiers")
	}
	key(2048, false)
	key(2072, false)
	if e := send(Event{Kind: ScrollInput}); e.Modifiers != 0 {
		t.Fatal(e.Modifiers)
	}
	for _, tc := range []struct {
		name string
		mod  Modifiers
	}{{"Shift", ModShift}, {"ControlLeft", ModCtrl}, {"AltRight", ModAlt}, {"Meta", ModSuper}} {
		send(Event{Kind: KeyInput, Key: Key{Name: tc.name, Down: true}})
		if e := send(Event{Kind: PointerInput}); e.Modifiers != tc.mod {
			t.Fatalf("%s: %v", tc.name, e.Modifiers)
		}
		send(Event{Kind: KeyInput, Key: Key{Name: tc.name}})
	}
	key(2076, true)
	send(Event{Kind: FocusChanged})
	if e := send(Event{Kind: ScrollInput}); e.Modifiers != 0 {
		t.Fatal("stuck modifier after focus loss")
	}
	key(2045, true)
	send(Event{Kind: Background})
	if e := send(Event{Kind: ScrollInput}); e.Modifiers != 0 {
		t.Fatal("stuck modifier after background")
	}
}
func TestMultiClickAndDrag(t *testing.T) {
	_, send := inputSession(t)
	start := time.Unix(1000, 0)
	pointer := func(action PointerAction, button uint8, ms int, x, y float64, count int) Event {
		return send(Event{Kind: PointerInput, Time: start.Add(time.Duration(ms) * time.Millisecond), ClickCount: count, Pointer: Pointer{Action: action, Button: button, X: x, Y: y}})
	}
	checks := []struct {
		action         PointerAction
		button         uint8
		ms             int
		x, y           float64
		explicit, want int
	}{
		{PointerDown, 1, 0, 10, 10, 0, 1}, {PointerMove, 0, 10, 90, 90, 0, 1}, {PointerUp, 1, 20, 90, 90, 0, 1},
		{PointerMove, 0, 21, 90, 90, 0, 0}, {PointerDown, 1, 400, 16, 10, 0, 2}, {PointerUp, 1, 410, 16, 10, 0, 2},
		{PointerDown, 2, 450, 16, 10, 0, 1}, {PointerUp, 0, 460, 16, 10, 0, 1},
		{PointerMove, 0, 461, 16, 10, 0, 0},
		{PointerDown, 1, 800, 16, 16, 0, 3}, {PointerUp, 1, 810, 16, 16, 0, 3},
		{PointerDown, 1, 1201, 16, 16, 0, 1}, {PointerDown, 1, 1300, 22, 22, 0, 1}, // diagonal > 6
		{PointerDown, 1, 1400, 22, 22, 7, 7}, {PointerMove, 1, 1410, 50, 50, 0, 7}, {PointerUp, 1, 1420, 50, 50, 0, 7},
		{PointerDown, 1, 1390, 22, 22, -1, 1}, // non-monotonic timestamp
	}
	for i, c := range checks {
		if e := pointer(c.action, c.button, c.ms, c.x, c.y, c.explicit); e.ClickCount != c.want {
			t.Fatalf("%d: count=%d want=%d", i, e.ClickCount, c.want)
		}
	}
	pointer(PointerCancel, 1, 1500, 0, 0, 0)
	if e := pointer(PointerMove, 1, 1510, 0, 0, 0); e.ClickCount != 0 {
		t.Fatal("cancel kept drag count")
	}
}
func TestScreenCoordinateFallback(t *testing.T) {
	s, send := inputSession(t)
	input := Event{Kind: PointerInput, Pointer: Pointer{X: 3, Y: 4}}
	if e := send(input); e.Pointer.ScreenX != 0 || e.Pointer.ScreenY != 0 {
		t.Fatal("invented unknown window bounds")
	}
	s.SetWindowBounds(Bounds{X: -10, Y: 20, Width: 100, Height: 100})
	for _, kind := range []EventKind{PointerInput, ScrollInput} {
		input.Kind = kind
		e := send(input)
		if e.Pointer.ScreenX != -7 || e.Pointer.ScreenY != 24 {
			t.Fatal(e.Pointer)
		}
		input.Pointer.ScreenY = 1
		e = send(input)
		if e.Pointer.ScreenX != 0 || e.Pointer.ScreenY != 1 {
			t.Fatal("overwrote explicit screen position")
		}
		input.Pointer.ScreenY = 0
	}
}
