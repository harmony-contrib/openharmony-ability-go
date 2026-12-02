package viva

import (
	backend "github.com/vivaui/viva/host"
	"github.com/vivaui/viva/text"
	"testing"
)

func TestNativeDeletionDoesNotSplitSurrogateOrDeleteNeighbour(t *testing.T) {
	for _, test := range []struct {
		forward                  bool
		caret, units, start, end int
	}{
		{false, 3, 1, 2, 3}, {false, 3, 2, 2, 3}, {false, 3, 3, 1, 3},
		{true, 2, 1, 2, 3}, {true, 2, 2, 2, 3},
	} {
		var event backend.TextEvent
		state := backend.TextState{Value: "你好😊", Selection: text.Range{Start: test.caret, End: test.caret}}
		a := &Adapter{input: &backend.TextInput{State: state, OnEvent: func(e backend.TextEvent) (backend.TextState, error) { event = e; return state, nil }}}
		if err := a.deleteNativeText(test.forward, test.units); err != nil {
			t.Fatal(err)
		}
		if !event.HasReplacement || event.Replacement != (text.Range{Start: test.start, End: test.end}) {
			t.Fatalf("%+v: %+v", test, event)
		}
	}
}
