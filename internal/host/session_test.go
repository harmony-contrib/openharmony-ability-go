package host

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

type platformTest struct {
	wakes atomic.Int32
}

func (p *platformTest) Wake() error                { p.wakes.Add(1); return nil }
func (*platformTest) SetTextInput(TextState) error { return nil }
func (*platformTest) Capabilities() Capabilities   { return Capabilities{GLES: true} }

type handlerTest struct {
	frames, closed int
	draw           func(*Session, Frame) error
}

func (*handlerTest) Event(*Session, Event) error { return nil }
func (h *handlerTest) Frame(s *Session, f Frame) error {
	h.frames++
	if h.draw != nil {
		return h.draw(s, f)
	}
	return nil
}
func (h *handlerTest) Close(*Session) { h.closed++ }
func ready(t *testing.T) (*Session, *platformTest, *handlerTest) {
	t.Helper()
	p := new(platformTest)
	s := New(p)
	h := new(handlerTest)
	if err := s.Attach(h); err != nil {
		t.Fatal(err)
	}
	if err := s.Dispatch(Event{Kind: SurfaceCreated, Surface: Surface{Width: 2, Height: 2, Scale: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Pump(); err != nil {
		t.Fatal(err)
	}
	return s, p, h
}
func TestSettledSessionDoesNoWork(t *testing.T) {
	s, p, h := ready(t)
	wakes := p.wakes.Load()
	for range 100 {
		if err := s.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	if h.frames != 1 || p.wakes.Load() != wakes {
		t.Fatal("settled session scheduled work")
	}
}
func TestConcurrentRequestsCoalesce(t *testing.T) {
	s, p, h := ready(t)
	before := p.wakes.Load()
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			for range 100 {
				if err := s.RequestFrame(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if p.wakes.Load() != before+1 {
		t.Fatal("requests did not coalesce")
	}
	if err := s.Pump(); err != nil {
		t.Fatal(err)
	}
	if h.frames != 2 {
		t.Fatal(h.frames)
	}
}
func TestBackgroundDefersPendingFrame(t *testing.T) {
	s, _, h := ready(t)
	_ = s.Dispatch(Event{Kind: Background})
	_ = s.RequestFrame()
	_ = s.Pump()
	if h.frames != 1 {
		t.Fatal("drew in background")
	}
	_ = s.Dispatch(Event{Kind: Foreground})
	_ = s.Pump()
	if h.frames != 2 {
		t.Fatal("lost deferred frame")
	}
}
func TestRecreatedSurfaceRejectsOldLease(t *testing.T) {
	s, _, _ := ready(t)
	old := s.Surface()
	_ = s.Dispatch(Event{Kind: SurfaceDestroyed})
	if !errors.Is(s.ValidateSurface(old), ErrSurfaceLost) {
		t.Fatal("accepted destroyed surface")
	}
	_ = s.Dispatch(Event{Kind: SurfaceCreated, Surface: Surface{Width: 2, Height: 2, Scale: 1}})
	if !errors.Is(s.ValidateSurface(old), ErrSurfaceLost) {
		t.Fatal("accepted reused surface generation")
	}
}
func TestCloseCancelsQueuedWork(t *testing.T) {
	s, _, h := ready(t)
	ran := false
	_ = s.Post(func() { ran = true })
	s.Close()
	s.Close()
	if !errors.Is(s.Pump(), ErrClosed) || ran || h.closed != 1 {
		t.Fatal("invalid teardown")
	}
	if !errors.Is(s.RequestFrame(), ErrClosed) {
		t.Fatal("accepted closed frame request")
	}
}
func TestFrameCanRequestAnotherFrame(t *testing.T) {
	s, _, h := ready(t)
	h.draw = func(s *Session, _ Frame) error { h.draw = nil; return s.RequestFrame() }
	_ = s.RequestFrame()
	_ = s.Pump()
	_ = s.Pump()
	if h.frames != 3 {
		t.Fatal("lost reentrant frame request")
	}
}

func TestPostClosingSessionCancelsCapturedBatch(t *testing.T) {
	s, _, h := ready(t)
	ran := false
	_ = s.Post(func() { s.Close() })
	_ = s.Post(func() { ran = true })
	if err := s.Pump(); !errors.Is(err, ErrClosed) || ran || h.closed != 1 {
		t.Fatalf("close inside posted work: err=%v ran=%v close=%d", err, ran, h.closed)
	}
}
func TestInvalidResizeSupersedesSurface(t *testing.T) {
	s, _, _ := ready(t)
	old := s.Surface()
	if err := s.Dispatch(Event{Kind: SurfaceChanged, Surface: Surface{Width: 0, Height: 2, Scale: 1}}); !errors.Is(err, ErrSurfaceLost) {
		t.Fatal(err)
	}
	if s.Surface().Valid() {
		t.Fatal("kept a drawable surface after zero geometry")
	}
	if err := s.ValidateSurface(old); !errors.Is(err, ErrSurfaceLost) {
		t.Fatal("accepted stale surface", err)
	}
}
func TestNestedStepRunsPostedWorkWithoutReentrantFrame(t *testing.T) {
	s, _, h := ready(t)
	ran := false
	go func() { _ = s.Post(func() { ran = true; _ = s.RequestFrame() }) }()
	if err := s.StepPosted(); err != nil {
		t.Fatal(err)
	}
	if !ran || h.frames != 1 {
		t.Fatal("nested wait submitted a GL frame")
	}
	if err := s.Pump(); err != nil || h.frames != 2 {
		t.Fatal("lost requested outer frame", err, h.frames)
	}
}
func TestNestedStepUnblocksOnClose(t *testing.T) {
	s, _, _ := ready(t)
	s.Close()
	if err := s.StepPosted(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := s.Step(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

type stepperPlatform struct {
	platformTest
	steps int
	fn    func() error
}

func (p *stepperPlatform) StepEvent() error {
	p.steps++
	if p.fn != nil {
		return p.fn()
	}
	return nil
}

func TestSessionStepUsesStepperAndDrainsPendingPosts(t *testing.T) {
	p := &stepperPlatform{}
	s := New(p)
	h := new(handlerTest)
	_ = s.Attach(h)
	p.fn = func() error { return s.Dispatch(Event{Kind: Wake}) }
	ran := false
	_ = s.Post(func() { ran = true })
	// Pending posts run immediately without blocking on StepEvent.
	if err := s.Step(); err != nil || !ran || p.steps != 0 {
		t.Fatalf("pending post step: err=%v ran=%t steps=%d", err, ran, p.steps)
	}
	// Empty post queue delegates to native Stepper.
	if err := s.Step(); err != nil || p.steps != 1 {
		t.Fatalf("native step: err=%v steps=%d", err, p.steps)
	}
}

type terminatingPlatform struct {
	platformTest
	exits int
}

func (p *terminatingPlatform) Terminate() error { p.exits++; return nil }
func TestExitCleansUpBeforeOneNativeTermination(t *testing.T) {
	p := new(terminatingPlatform)
	s := New(p)
	h := new(handlerTest)
	_ = s.Attach(h)
	if err := s.Exit(); err != nil {
		t.Fatal(err)
	}
	_ = s.Exit()
	if !s.Closed() || h.closed != 1 || p.exits != 1 {
		t.Fatal("invalid exit order/count", h.closed, p.exits)
	}
}

func TestMovingSurfacePreservesGenerationAndDoesNotRequestFrame(t *testing.T) {
	s, p, h := ready(t)
	generation := s.Surface().Generation
	wakes := p.wakes.Load()
	if err := s.Dispatch(Event{Kind: SurfaceMoved, Surface: Surface{OriginX: 123, OriginY: 456}}); err != nil {
		t.Fatal(err)
	}
	if s.Surface().Generation != generation || s.Surface().OriginX != 123 || s.Surface().OriginY != 456 {
		t.Fatal("position change lost surface identity", s.Surface())
	}
	if err := s.Pump(); err != nil {
		t.Fatal(err)
	}
	if h.frames != 1 || p.wakes.Load() != wakes {
		t.Fatal("position-only change submitted a frame")
	}
}
