package host

import (
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxPosts = 1024

// Session is one native module's application. Dispatch, Pump, Attach and Close
// belong to its one executor. Post and RequestFrame are goroutine-safe.
type Session struct {
	modifiers             Modifiers
	modifierKeys          map[string]Modifiers
	clicks                map[uint8]clickState
	activeClicks          map[int32]map[uint8]int
	windowBounds          Bounds
	hasWindowBounds       bool
	platform              Platform
	handler               Handler
	surfaceMu             sync.RWMutex
	subSurfaces           map[int]Surface
	subGenerations        map[int]uint64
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
	return &Session{subSurfaces: make(map[int]Surface), subGenerations: make(map[int]uint64), platform: platform, active: true, postReady: make(chan struct{}, 1), done: make(chan struct{})}
}
func (s *Session) Platform() Platform { return s.platform }
func (s *Session) Surface() Surface   { return s.SurfaceFor(0) }
func (s *Session) SurfaceFor(windowID int) Surface {
	s.surfaceMu.RLock()
	defer s.surfaceMu.RUnlock()
	if windowID == 0 {
		return s.surface
	}
	return s.subSurfaces[windowID]
}

// Surfaces returns a snapshot ordered by window ID, with the main window first.
func (s *Session) Surfaces() []Surface {
	s.surfaceMu.RLock()
	defer s.surfaceMu.RUnlock()
	var out []Surface
	if s.surface.Valid() {
		out = append(out, s.surface)
	}
	for _, surface := range s.subSurfaces {
		if surface.Valid() {
			out = append(out, surface)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WindowID < out[j].WindowID })
	return out
}
func (s *Session) hasValidSurface() bool {
	s.surfaceMu.RLock()
	defer s.surfaceMu.RUnlock()
	if s.surface.Valid() {
		return true
	}
	for _, surface := range s.subSurfaces {
		if surface.Valid() {
			return true
		}
	}
	return false
}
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
	if s.hasValidSurface() {
		return s.signal()
	}
	return nil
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
	s.normalizeInput(&e)
	switch e.Kind {
	case SurfaceCreated, SurfaceChanged, SurfaceMoved, SurfaceDestroyed, WindowClosed:
		if err := s.updateSurface(&e); err != nil {
			return err
		}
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
	if s.dirty.Load() && s.active && s.hasValidSurface() {
		return s.signal()
	}
	return nil
}

// updateSurface runs on the executor; the lock also protects concurrent frame requests.
func (s *Session) updateSurface(e *Event) error {
	s.surfaceMu.Lock()
	defer s.surfaceMu.Unlock()
	if e.WindowID < 0 {
		return ErrSurfaceLost
	}
	surface := s.surface
	if e.WindowID > 0 {
		surface = s.subSurfaces[e.WindowID]
	}
	switch e.Kind {
	case SurfaceCreated, SurfaceChanged:
		generation := surface.Generation
		if e.WindowID == 0 {
			generation = s.generation.Add(1)
		} else if e.Kind == SurfaceCreated {
			s.subGenerations[e.WindowID]++
			generation = s.subGenerations[e.WindowID]
		}
		surface = e.Surface
		surface.WindowID, surface.Generation = e.WindowID, generation
		s.dirty.Store(true)
	case SurfaceMoved:
		if math.IsNaN(e.Surface.OriginX) || math.IsInf(e.Surface.OriginX, 0) || math.IsNaN(e.Surface.OriginY) || math.IsInf(e.Surface.OriginY, 0) {
			return ErrSurfaceLost
		}
		surface.WindowID = e.WindowID
		surface.OriginX, surface.OriginY = e.Surface.OriginX, e.Surface.OriginY
	case SurfaceDestroyed, WindowClosed:
		if e.WindowID > 0 {
			delete(s.subSurfaces, e.WindowID)
			e.Surface = Surface{WindowID: e.WindowID, Generation: surface.Generation}
			return nil
		}
		surface = Surface{Generation: s.generation.Add(1)}
	}
	if e.WindowID == 0 {
		s.surface = surface
	} else {
		s.subSurfaces[e.WindowID] = surface
	}
	e.Surface = surface
	if (e.Kind == SurfaceCreated || e.Kind == SurfaceChanged) && !surface.Valid() {
		return ErrSurfaceLost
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
	if !s.active || !s.hasValidSurface() || !s.dirty.Swap(false) || s.handler == nil {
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
	if current := s.SurfaceFor(surface.WindowID); !current.Valid() || surface != current {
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
	s.surfaceMu.Lock()
	s.surface = Surface{}
	clear(s.subSurfaces)
	s.surfaceMu.Unlock()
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

// Step processes one host event or posted work item on the application
// executor. Platforms implementing Stepper pump native events (including
// wakes and frames) during nested waits; others fall back to StepPosted.
func (s *Session) Step() error {
	if s.closed.Load() {
		return ErrClosed
	}
	s.queueMu.Lock()
	hasPosts := len(s.posts) > 0
	s.queueMu.Unlock()
	if hasPosts {
		s.drainPosts()
		return nil
	}
	if stepper, ok := s.platform.(Stepper); ok {
		return stepper.StepEvent()
	}
	return s.StepPosted()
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

// SetWindowBounds updates the logical screen origin on the application executor.
func (s *Session) SetWindowBounds(bounds Bounds) {
	s.windowBounds, s.hasWindowBounds = bounds, bounds.Width > 0 && bounds.Height > 0
}

type clickState struct {
	when  time.Time
	x, y  float64
	count int
}

func modifier(k Key) Modifiers {
	switch k.Code {
	case 2047, 2048:
		return ModShift
	case 2072, 2073:
		return ModCtrl
	case 2045, 2046:
		return ModAlt
	case 2076, 2077:
		return ModSuper
	}
	switch strings.ToLower(k.Name) {
	case "shift", "shiftleft", "shiftright":
		return ModShift
	case "control", "ctrl", "controlleft", "controlright":
		return ModCtrl
	case "alt", "altleft", "altright", "altgraph":
		return ModAlt
	case "super", "meta", "metaleft", "metaright", "command":
		return ModSuper
	}
	return 0
}
func (s *Session) normalizeInput(e *Event) {
	if e.Kind == Background || e.Kind == SurfaceDestroyed || (e.Kind == FocusChanged && !e.Focused) {
		s.modifiers = 0
		clear(s.modifierKeys)
		clear(s.activeClicks)
		clear(s.clicks)
	}
	if e.Kind == KeyInput {
		if m := modifier(e.Key); m != 0 {
			if s.modifierKeys == nil {
				s.modifierKeys = make(map[string]Modifiers)
			}
			identity := strings.ToLower(e.Key.Name)
			if e.Key.Code != 0 {
				identity = string(rune(e.Key.Code))
			}
			if e.Key.Down {
				s.modifierKeys[identity] = m
			} else {
				delete(s.modifierKeys, identity)
			}
			s.modifiers = 0
			for _, v := range s.modifierKeys {
				s.modifiers |= v
			}
		}
		if e.Modifiers == 0 {
			e.Modifiers = s.modifiers
		}
	}
	if e.Kind != PointerInput && e.Kind != ScrollInput {
		return
	}
	if e.Modifiers == 0 {
		e.Modifiers = s.modifiers
	}
	if e.Pointer.ScreenX == 0 && e.Pointer.ScreenY == 0 {
		if p, ok := s.platform.(WindowBoundsProvider); ok {
			if bounds, err := p.WindowBounds(); err == nil {
				s.SetWindowBounds(bounds)
			}
		}
		if s.hasWindowBounds {
			e.Pointer.ScreenX = float64(s.windowBounds.X) + e.Pointer.X
			e.Pointer.ScreenY = float64(s.windowBounds.Y) + e.Pointer.Y
		}
	}
	if e.Kind != PointerInput {
		return
	}
	p := e.Pointer
	if s.clicks == nil {
		s.clicks = make(map[uint8]clickState)
	}
	if s.activeClicks == nil {
		s.activeClicks = make(map[int32]map[uint8]int)
	}
	switch p.Action {
	case PointerDown:
		when := e.Time
		if when.IsZero() {
			when = time.Now()
		}
		previous := s.clicks[p.Button]
		if e.ClickCount <= 0 {
			e.ClickCount = 1
			elapsed := when.Sub(previous.when)
			if previous.count > 0 && elapsed >= 0 && elapsed <= 400*time.Millisecond && math.Hypot(p.X-previous.x, p.Y-previous.y) <= 6 {
				e.ClickCount = previous.count + 1
			}
		}
		s.clicks[p.Button] = clickState{when, p.X, p.Y, e.ClickCount}
		if s.activeClicks[p.ID] == nil {
			s.activeClicks[p.ID] = make(map[uint8]int)
		}
		s.activeClicks[p.ID][p.Button] = e.ClickCount
	case PointerMove, PointerUp:
		active := s.activeClicks[p.ID]
		if e.ClickCount <= 0 {
			e.ClickCount = active[p.Button]
			// Native move events may omit the pressed button.
			if p.Button == 0 && len(active) == 1 {
				for _, n := range active {
					e.ClickCount = n
				}
			}
		}
		if p.Action == PointerUp {
			if p.Button == 0 && len(active) == 1 {
				clear(active)
			}
			delete(active, p.Button)
			if len(active) == 0 {
				delete(s.activeClicks, p.ID)
			}
		}
	case PointerCancel, PointerLeave:
		delete(s.activeClicks, p.ID)
	}
}
