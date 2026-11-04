package host

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const maxPosts = 1024

// Session is one native module's application. Dispatch, Pump, Attach and Close
// belong to its one executor. Post and RequestFrame are goroutine-safe.
type Session struct {
	platform              Platform
	handler               Handler
	surface               Surface
	active, attached      bool
	closed                atomic.Bool
	dirty, pending        atomic.Bool
	exiting               atomic.Bool
	queueMu               sync.Mutex
	posts                 []func()
	postReady             chan struct{}
	done                  chan struct{}
	events, frames, wakes atomic.Uint64
	generation            atomic.Uint64
	detail                atomic.Value
}

func New(platform Platform) *Session {
	return &Session{platform: platform, active: true, postReady: make(chan struct{}, 1), done: make(chan struct{})}
}
func (s *Session) Platform() Platform         { return s.platform }
func (s *Session) Surface() Surface           { return s.surface }
func (s *Session) Capabilities() Capabilities { return s.platform.Capabilities() }
func (s *Session) Attach(h Handler) error {
	if s.closed.Load() {
		return ErrClosed
	}
	if s.attached || h == nil {
		return ErrUnsupported
	}
	s.handler, s.attached = h, true
	return nil
}
func (s *Session) signal() error {
	if s.closed.Load() {
		return ErrClosed
	}
	if s.pending.CompareAndSwap(false, true) {
		if err := s.platform.Wake(); err != nil {
			s.pending.Store(false)
			return err
		}
		s.wakes.Add(1)
	}
	return nil
}
func (s *Session) RequestFrame() error {
	if s.closed.Load() {
		return ErrClosed
	}
	s.dirty.Store(true)
	return s.signal()
}
func (s *Session) Post(fn func()) error {
	if fn == nil {
		return nil
	}
	s.queueMu.Lock()
	if s.closed.Load() {
		s.queueMu.Unlock()
		return ErrClosed
	}
	if len(s.posts) >= maxPosts {
		s.queueMu.Unlock()
		return ErrQueueFull
	}
	s.posts = append(s.posts, fn)
	s.queueMu.Unlock()
	select {
	case s.postReady <- struct{}{}:
	default:
	}
	return s.signal()
}
func (s *Session) Dispatch(e Event) error {
	if s.closed.Load() {
		return ErrClosed
	}
	s.events.Add(1)
	switch e.Kind {
	case SurfaceCreated, SurfaceChanged:
		e.Surface.Generation = s.generation.Add(1)
		if !e.Surface.Valid() {
			s.surface = Surface{Generation: e.Surface.Generation}
			return ErrSurfaceLost
		}
		s.surface = e.Surface
		s.dirty.Store(true)
	case SurfaceMoved:
		if math.IsNaN(e.Surface.OriginX) || math.IsInf(e.Surface.OriginX, 0) || math.IsNaN(e.Surface.OriginY) || math.IsInf(e.Surface.OriginY, 0) {
			return ErrSurfaceLost
		}
		s.surface.OriginX, s.surface.OriginY = e.Surface.OriginX, e.Surface.OriginY
		e.Surface = s.surface
	case SurfaceDestroyed:
		s.surface = Surface{Generation: s.generation.Add(1)}
		e.Surface = s.surface
	case Foreground:
		s.active = true
		s.dirty.Store(true)
	case Background:
		s.active = false
	}
	if s.handler != nil && e.Kind != Wake {
		if err := s.handler.Event(s, e); err != nil {
			return err
		}
	}
	s.publishDetail()
	if e.Kind == Wake {
		return s.Pump()
	}
	if s.dirty.Load() && s.active && s.surface.Valid() {
		return s.signal()
	}
	return nil
}
func (s *Session) Pump() error {
	if s.closed.Load() {
		return ErrClosed
	}
	s.pending.Store(false)
	s.drainPosts()
	if s.closed.Load() {
		return ErrClosed
	}
	if !s.active || !s.surface.Valid() || !s.dirty.Swap(false) || s.handler == nil {
		return nil
	}
	if err := s.handler.Frame(s, Frame{Surface: s.surface, Time: time.Now()}); err != nil {
		return err
	}
	s.publishDetail()
	s.frames.Add(1)
	return nil
}

// ValidateSurface rejects buffers or leases from an earlier attachment.
func (s *Session) ValidateSurface(surface Surface) error {
	if s.closed.Load() {
		return ErrClosed
	}
	if !s.surface.Valid() || surface != s.surface {
		return ErrSurfaceLost
	}
	return nil
}
func (s *Session) publishDetail() {
	if h, ok := s.handler.(Diagnostics); ok {
		s.detail.Store(h.Diagnostics())
	}
}
func (s *Session) Stats() Stats {
	detail, _ := s.detail.Load().(string)
	return Stats{Detail: detail, Events: s.events.Load(), Frames: s.frames.Load(), Wakes: s.wakes.Load(), SurfaceGeneration: s.generation.Load()}
}
func (s *Session) Close() {
	if s.closed.Swap(true) {
		return
	}
	close(s.done)
	s.queueMu.Lock()
	clear(s.posts)
	s.posts = nil
	s.queueMu.Unlock()
	if s.handler != nil {
		s.handler.Close(s)
	}
	s.handler = nil
	s.surface = Surface{}
}

func (s *Session) drainPosts() {
	select {
	case <-s.postReady:
	default:
	}
	s.queueMu.Lock()
	work := s.posts
	s.posts = nil
	s.queueMu.Unlock()
	for i, fn := range work {
		work[i] = nil
		if !s.closed.Load() {
			fn()
		}
	}
}

// StepPosted waits for posted Go work and executes it serially, without
// submitting a nested frame. Only the application executor may call it.
func (s *Session) StepPosted() error {
	if s.closed.Load() {
		return ErrClosed
	}
	select {
	case <-s.done:
		return ErrClosed
	case <-s.postReady:
	}
	s.drainPosts()
	return nil
}

// Closed is safe to query from any goroutine.
func (s *Session) Closed() bool { return s.closed.Load() }

// Exit closes Go resources and asks the native Ability host to finish. Close
// alone is for teardown or switching applications inside a diagnostic host.
func (s *Session) Exit() error {
	if !s.exiting.CompareAndSwap(false, true) {
		return nil
	}
	s.Close()
	if p, ok := s.platform.(Terminator); ok {
		return p.Terminate()
	}
	return ErrUnsupported
}
