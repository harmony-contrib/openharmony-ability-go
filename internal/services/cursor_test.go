package services

import (
	"errors"
	"testing"
)

type cursorWindow struct {
	calls    []WindowRequest
	rejected WindowAction
	reject   bool
}

func (w *cursorWindow) WindowOperation(r WindowRequest) error {
	w.calls = append(w.calls, r)
	if w.reject && r.Action == w.rejected {
		return errors.New("rejected")
	}
	return nil
}
func TestCursorStyleNeedsNoGlobalVisibility(t *testing.T) {
	w := &cursorWindow{reject: true, rejected: WindowCursorVisible}
	var s CursorState
	for _, style := range []int{0, 26, 26, 19} {
		if err := s.Apply(w, false, style); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.calls) != 3 {
		t.Fatalf("calls=%+v", w.calls)
	}
	for _, r := range w.calls {
		if r.Action != WindowCursor {
			t.Fatalf("ordinary style changed visibility: %+v", r)
		}
	}
}
func TestCursorVisibilityTracksAcceptedTransitions(t *testing.T) {
	w := &cursorWindow{reject: true, rejected: WindowCursorVisible}
	var s CursorState
	if s.Apply(w, true, 0) == nil {
		t.Fatal("hidden cursor must report rejection")
	}
	w.calls = nil
	if err := s.Apply(w, false, 26); err != nil {
		t.Fatal(err)
	}
	if len(w.calls) != 1 || w.calls[0].Action != WindowCursor {
		t.Fatalf("rejected hide changed state: %+v", w.calls)
	}
	w.reject = false
	w.calls = nil
	for _, hidden := range []bool{true, true, false} {
		if err := s.Apply(w, hidden, 26); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.calls) != 2 || w.calls[0].Action != WindowCursorVisible || w.calls[0].On || !w.calls[1].On {
		t.Fatalf("visibility calls=%+v", w.calls)
	}
}
func TestCursorRetriesRejectedStyle(t *testing.T) {
	w := &cursorWindow{reject: true, rejected: WindowCursor}
	var s CursorState
	if s.Apply(w, false, 26) == nil {
		t.Fatal("expected rejected style")
	}
	w.reject = false
	if err := s.Apply(w, false, 26); err != nil {
		t.Fatal(err)
	}
	if len(w.calls) != 2 {
		t.Fatal("rejected style was cached")
	}
}
