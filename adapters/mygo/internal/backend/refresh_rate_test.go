//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"math"
	"testing"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type ratePlatform struct {
	*desktopPlatform
	queries int
	ids     map[int]int64
}

func (p *ratePlatform) Displays() ([]services.Display, error) {
	p.queries++
	return p.desktopPlatform.Displays()
}
func (p *ratePlatform) WindowGeometry(id int) (services.WindowGeometry, error) {
	return services.WindowGeometry{DisplayID: p.ids[id]}, p.Err
}

type displayEvents struct {
	backend.AppHandler
	changed func()
}

func (h displayEvents) DisplaysChanged() { h.changed() }

type rateWindowEvents struct{ windowEvents }

func (*rateWindowEvents) Moved() {}

func TestRefreshRateTracksWindowMonitorAndDisplayChanges(t *testing.T) {
	a, base, w := desktopAdapter()
	p := &ratePlatform{desktopPlatform: base, ids: map[int]int64{0: 2, 7: 1}}
	a.session = host.New(p)
	w.surface = host.Surface{Generation: 1, Width: 100, Height: 100, Scale: 1}
	w.handler = &rateWindowEvents{}
	sub := &window{a: a, id: 7, surface: w.surface}
	a.windows = append(a.windows, sub)
	p.displays[0].RefreshRate, p.displays[1].RefreshRate = 60, 119.88
	for range 20 {
		if w.RefreshRate() != 119.88 || sub.RefreshRate() != 60 {
			t.Fatal("window must use its own monitor's frequency")
		}
	}
	if p.queries != 2 {
		t.Fatalf("per-frame IPC: %d queries", p.queries)
	}
	// Invalidate before notifying the framework: it may read immediately.
	p.displays[1].RefreshRate = 90
	called := 0
	a.handler = displayEvents{changed: func() {
		called++
		if w.RefreshRate() != 90 || sub.RefreshRate() != 60 {
			t.Fatal("stale display event")
		}
	}}
	if err := a.Event(a.session, host.Event{Kind: host.DisplaysChanged}); err != nil {
		t.Fatal(err)
	}
	if called != 1 || p.queries != 4 {
		t.Fatal(called, p.queries)
	}
	// Moving the main window to the other monitor invalidates only its cache.
	p.ids[0] = 1
	if err := a.Event(a.session, host.Event{Kind: host.SurfaceMoved, Surface: w.surface}); err != nil {
		t.Fatal(err)
	}
	if w.RefreshRate() != 60 || sub.RefreshRate() != 60 || p.queries != 5 {
		t.Fatal(p.queries)
	}
	// Removal must not preserve the disconnected monitor's old rate.
	p.displays = p.displays[1:]
	a.handler = nil
	_ = a.Event(a.session, host.Event{Kind: host.DisplaysChanged})
	if w.RefreshRate() != 0 || sub.RefreshRate() != 0 {
		t.Fatal("disconnected display retained")
	}
}

func TestRefreshRateUnknownDoesNotInvent60Hz(t *testing.T) {
	a, p, w := desktopAdapter()
	if w.RefreshRate() != 0 {
		t.Fatal("detached surface")
	}
	w.surface = host.Surface{Generation: 1, Width: 100, Height: 100, Scale: 1}
	for _, hz := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		p.displays[1].RefreshRate = hz
		w.refreshRateKnown = false
		if w.RefreshRate() != 0 {
			t.Fatal(hz)
		}
	}
	p.Err = errors.New("query failed")
	w.refreshRateKnown = false
	if w.RefreshRate() != 0 || !errors.Is(a.serviceError, p.Err) {
		t.Fatal(a.serviceError)
	}
	p.Err = nil
	p.displays[1].RefreshRate = 144
	_ = a.Event(a.session, host.Event{Kind: host.DisplaysChanged})
	if w.RefreshRate() != 144 {
		t.Fatal("did not recover")
	}
	w.closed = true
	if w.RefreshRate() != 0 {
		t.Fatal("closed window")
	}
}
