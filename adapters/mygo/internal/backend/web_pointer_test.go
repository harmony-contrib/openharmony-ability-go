//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"math"
	"testing"
)

func TestWebViewPointerPlacementAndLifetime(t *testing.T) {
	a, p, _ := adapterServices()
	h := new(capabilityEvents)
	w := &window{a: a, handler: h}
	a.windows = []*window{w}
	// A child without its own page handler must still report to the parent surface.
	first, err := w.createWebView(&backend.WindowOptions{}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.createWebView(&backend.WindowOptions{}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	place := func() {
		w.PlaceWebViews([]backend.WebViewPlacement{
			{WebView: first, Frame: backend.RectF{X: 10.5, Y: 20.25, W: 100, H: 80}, Clip: backend.RectF{X: 10.5, Y: 20.25, W: 100, H: 80}},
			{WebView: second, Frame: backend.RectF{X: 200, Y: 300, W: 50, H: 40}, Clip: backend.RectF{X: 200, Y: 300, W: 50, H: 40}},
		})
	}
	place()
	down := p.WebCallbacks[first.id].PointerDown
	event := services.WebViewPointer{X: 2.25, Y: 3.5, Button: 1, Modifiers: 7}
	down(event)
	p.WebCallbacks[second.id].PointerDown(event)
	if len(h.surface) != 0 {
		t.Fatal("inline callback")
	}
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal(h.surface)
	}
	e := h.surface[0]
	if e.Kind != backend.WebViewPress || e.WebView != first || e.X != 12.75 || e.Y != 23.75 || e.Button != 1 || e.Mods != 7 {
		t.Fatal(e)
	}
	if e = h.surface[1]; e.WebView != second || e.X != 202.25 || e.Y != 303.5 {
		t.Fatal(e)
	}
	for _, bad := range []services.WebViewPointer{{X: math.NaN()}, {Y: math.Inf(1)}, {Button: -1}, {Button: 5}, {Modifiers: 8}} {
		down(bad)
	}
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal("invalid pointer reached handler")
	}
	w.PlaceWebViews(nil)
	down(event)
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal("hidden pointer")
	}
	place()
	w.page = first
	down(event)
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal("whole-window page became embedded input")
	}
	w.page = nil
	down(event)
	first.Close()
	drain(t, a)
	down(event)
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal("closed pointer")
	}
	if p.WebCallbacks[first.id].PointerDown != nil {
		t.Fatal("callback not retired")
	}
	p.WebCallbacks[second.id].PointerDown(event)
	w.closed = true
	drain(t, a)
	if len(h.surface) != 2 {
		t.Fatal("closed parent pointer")
	}
}

type pointerFailurePlatform struct {
	*testsupport.Platform
	failure error
}

func (p *pointerFailurePlatform) SetWebViewPointerEvents(string, bool) error { return p.failure }
func TestWebViewPointerEnableFailureRemovesView(t *testing.T) {
	sentinel := errors.New("pointer subscribe failed")
	p := &pointerFailurePlatform{Platform: testsupport.New(), failure: sentinel}
	a := &Adapter{session: host.New(p)}
	w := &window{a: a}
	a.windows = []*window{w}
	if _, err := w.createWebView(&backend.WindowOptions{}, nil, true); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	if len(p.Web) != 0 || len(w.webViews) != 0 {
		t.Fatal("failed view retained")
	}
	for _, callback := range p.WebCallbacks {
		if callback.PointerDown != nil {
			t.Fatal("callback retained")
		}
	}
}
