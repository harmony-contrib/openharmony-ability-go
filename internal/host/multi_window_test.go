package host

import (
	"errors"
	"sync"
	"testing"
)

func TestIndependentWindowSurfaces(t *testing.T) {
	s, _, h := ready(t)
	main := s.Surface()
	for _, id := range []int{7, 11} {
		if err := s.Dispatch(Event{WindowID: id, Kind: SurfaceCreated, Surface: Surface{Width: 200, Height: 100, Scale: 2}}); err != nil {
			t.Fatal(err)
		}
	}
	old := s.SurfaceFor(7)
	if old.WindowID != 7 || old.Generation != 1 || s.Surface() != main {
		t.Fatal(s.Surfaces())
	}
	if err := s.Dispatch(Event{WindowID: 7, Kind: SurfaceChanged, Surface: Surface{Width: 400, Height: 100, Scale: 2}}); err != nil {
		t.Fatal(err)
	}
	resized := s.SurfaceFor(7)
	if resized.Generation != old.Generation || resized.Width != 400 || !errors.Is(s.ValidateSurface(old), ErrSurfaceLost) {
		t.Fatal(resized)
	}
	if err := s.Dispatch(Event{WindowID: 7, Kind: SurfaceMoved, Surface: Surface{OriginX: 40, OriginY: 50}}); err != nil {
		t.Fatal(err)
	}
	moved := s.SurfaceFor(7)
	if moved.Generation != old.Generation || moved.Width != 400 || moved.OriginX != 40 {
		t.Fatal(moved)
	}
	if err := s.Dispatch(Event{Kind: SurfaceDestroyed}); err != nil {
		t.Fatal(err)
	}
	before := h.frames
	_ = s.RequestFrame()
	if err := s.Pump(); err != nil || h.frames != before+1 {
		t.Fatal("sub-windows stopped with main detached", err)
	}
	for _, kind := range []EventKind{SurfaceDestroyed, WindowClosed} {
		old = s.SurfaceFor(7)
		_ = s.Dispatch(Event{WindowID: 7, Kind: kind})
		if s.SurfaceFor(7).Valid() || !errors.Is(s.ValidateSurface(old), ErrSurfaceLost) {
			t.Fatal("retained closed surface")
		}
		_ = s.Dispatch(Event{WindowID: 7, Kind: SurfaceCreated, Surface: Surface{Width: old.Width, Height: old.Height, Scale: old.Scale}})
		if s.SurfaceFor(7).Generation <= old.Generation {
			t.Fatal("reused detached generation")
		}
	}
	surfaces := s.Surfaces()
	if len(surfaces) != 2 || surfaces[0].WindowID != 7 || surfaces[1].WindowID != 11 {
		t.Fatal(surfaces)
	}
	surfaces[0].Width = 1
	if s.SurfaceFor(7).Width == 1 {
		t.Fatal("borrowed session state")
	}
	s.Close()
	if len(s.Surfaces()) != 0 {
		t.Fatal("retained surfaces on close")
	}
}

func TestConcurrentFrameRequestsDuringWindowLifecycle(t *testing.T) {
	p := new(platformTest)
	s := New(p)
	h := new(handlerTest)
	_ = s.Attach(h)
	_ = s.RequestFrame()
	if p.wakes.Load() != 0 {
		t.Fatal("empty session woke for drawing")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				_ = s.RequestFrame()
			}
		})
	}
	for range 100 {
		_ = s.Dispatch(Event{WindowID: 1, Kind: SurfaceCreated, Surface: Surface{Width: 10, Height: 10, Scale: 1}})
		_ = s.Pump()
		_ = s.Dispatch(Event{WindowID: 1, Kind: WindowClosed})
	}
	wg.Wait()
	_ = s.Pump()
	before := p.wakes.Load()
	for range 100 {
		_ = s.RequestFrame()
		_ = s.Pump()
	}
	if p.wakes.Load() != before {
		t.Fatal("closed windows kept waking")
	}
	if WindowClosed != 30 {
		t.Fatal("native event ABI changed")
	}
}
