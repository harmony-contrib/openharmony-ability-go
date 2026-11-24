//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"reflect"
	"testing"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type multiPlatform struct {
	*testsupport.Platform
	*leaseDevice
	configs            []services.SubWindowConfig
	destroyed, queried []int
	bindings           []host.Surface
	next               int
	createErr          error
}

func (p *multiPlatform) CreateSubWindow(cfg services.SubWindowConfig) (int, error) {
	p.configs = append(p.configs, cfg)
	if p.createErr != nil {
		return 0, p.createErr
	}
	p.next += 7
	return p.next, nil
}
func (p *multiPlatform) DestroySubWindow(id int) error {
	p.destroyed = append(p.destroyed, id)
	return nil
}
func (p *multiPlatform) WindowStateFor(id int, maximized bool) (bool, error) {
	p.queried = append(p.queried, id)
	return maximized, nil
}
func (p *multiPlatform) SubWindowSurface(int) (host.Surface, bool) { return host.Surface{}, false }
func (p *multiPlatform) BeginGLES(surface host.Surface) error {
	if !surface.Valid() {
		return host.ErrSurfaceLost
	}
	p.bindings = append(p.bindings, surface)
	return p.leaseDevice.BeginGLES(surface)
}

type multiEvents struct {
	backend.WindowHandler
	events                         []backend.SurfaceEvent
	frames, closes, resized, moved int
	frame                          func()
}

func (h *multiEvents) SurfaceEvent(e backend.SurfaceEvent) bool {
	h.events = append(h.events, e)
	if e.Kind == backend.SurfaceFrame {
		h.frames++
		if h.frame != nil {
			h.frame()
		}
	}
	return true
}
func (*multiEvents) Focused()           {}
func (*multiEvents) Blurred()           {}
func (*multiEvents) Minimized()         {}
func (*multiEvents) Maximized()         {}
func (*multiEvents) Unmaximized()       {}
func (*multiEvents) Restored()          {}
func (*multiEvents) EnteredFullScreen() {}
func (*multiEvents) LeftFullScreen()    {}
func (h *multiEvents) Resized()         { h.resized++ }
func (h *multiEvents) Moved()           { h.moved++ }
func (*multiEvents) ShouldClose() bool  { return true }
func (h *multiEvents) Closed()          { h.closes++ }

func multiAdapter(t *testing.T) (*Adapter, *multiPlatform) {
	t.Helper()
	p := &multiPlatform{Platform: testsupport.New(), leaseDevice: &leaseDevice{t: t}}
	a := &Adapter{session: host.New(p), device: p}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	return a, p
}
func addWindow(t *testing.T, a *Adapter) (*window, *multiEvents) {
	t.Helper()
	opts := defaultWindowOptions()
	opts.Title, opts.Width, opts.Height = "Test", 240, 160
	h := new(multiEvents)
	value, err := a.NewWindow(&opts, h)
	if err != nil {
		t.Fatal(err)
	}
	return value.(*window), h
}
func dispatchSurface(t *testing.T, a *Adapter, id int, kind host.EventKind) {
	t.Helper()
	err := a.session.Dispatch(host.Event{WindowID: id, Kind: kind, Surface: host.Surface{Width: 480, Height: 320, Scale: 2}})
	if err != nil {
		t.Fatal(err)
	}
}
func TestMultiWindowCreationAndConfiguration(t *testing.T) {
	a, p := multiAdapter(t)
	main, _ := addWindow(t, a)
	sub, _ := addWindow(t, a)
	if main.id != 0 || sub.id >= 0 || len(p.configs) != 0 {
		t.Fatal("native window created before main surface")
	}
	sub.opts.X, sub.opts.Y = 20, 30
	sub.ShowInactive()
	handle := sub.Handle()
	drain(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	drain(t, a)
	if sub.id != 7 || !sub.created || sub.Handle() != handle || len(p.configs) != 1 {
		t.Fatal(sub.id, p.configs)
	}
	cfg := p.configs[0]
	if cfg.Name != "Test" || cfg.Width != 480 || cfg.Height != 320 || !cfg.Decorations || !cfg.Show || cfg.Focus {
		t.Fatal(cfg)
	}
	if !sub.visible || sub.focused {
		t.Fatal("lost deferred inactive show")
	}
	for _, r := range p.Requests {
		if r.WindowID == sub.id && r.Action == services.WindowMove && (r.A != 40 || r.B != 60) {
			t.Fatal("deferred bounds used stale density", r)
		}
	}
	p.Requests = nil
	sub.SetTitle("Sub")
	drain(t, a)
	if len(p.Requests) != 1 || p.Requests[0].WindowID != 7 {
		t.Fatal(p.Requests)
	}
	if state, err := sub.queryState(true); err != nil || !state || !reflect.DeepEqual(p.queried, []int{7}) {
		t.Fatal(state, err, p.queried)
	}
	other, _ := addWindow(t, a)
	if other.id != 14 {
		t.Fatal("second native window not created", other.id)
	}
	sub.Close()
	sub.Close()
	if a.windowByID(7) != nil || len(a.windows) != 2 || !reflect.DeepEqual(p.destroyed, []int{7}) {
		t.Fatal(p.destroyed, a.windows)
	}
}
func TestEachWindowOwnsItsGLESBinding(t *testing.T) {
	a, p := multiAdapter(t)
	main, mh := addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub, sh := addWindow(t, a)
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	for _, item := range []struct {
		w *window
		h *multiEvents
	}{{main, mh}, {sub, sh}} {
		target := &leaseTarget{d: p.leaseDevice}
		renderer, err := newLeasedRenderer(item.w, func() (render.Renderer, error) { return target, nil })
		if err != nil {
			t.Fatal(err)
		}
		defer renderer.Release()
		item.h.frame = func() {
			if err := renderer.Render(&render.Scene{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.bindings = nil
	drain(t, a)
	if len(p.bindings) != 2 || p.bindings[0].WindowID != 0 || p.bindings[1].WindowID != sub.id || p.presents != 2 {
		t.Fatal(p.bindings, p.presents)
	}
	p.bindings = nil
	dispatchSurface(t, a, 0, host.SurfaceDestroyed)
	sub.RequestFrame()
	drain(t, a)
	if len(p.bindings) != 1 || p.bindings[0].WindowID != sub.id {
		t.Fatal("main detach affected sub-window", p.bindings)
	}
}
func TestWindowEventsAndNativeCloseStayWithTheirWindow(t *testing.T) {
	a, p := multiAdapter(t)
	_, mh := addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub, sh := addWindow(t, a)
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	drain(t, a)
	mh.events, sh.events = nil, nil
	for _, kind := range []host.EventKind{host.PointerInput, host.ScrollInput, host.KeyInput, host.TextInput, host.DeleteBackward, host.Enter, host.TextPreedit, host.TextPreeditEnd, host.DeleteForward, host.MoveCaret, host.TextCommand, host.FocusChanged} {
		if err := a.session.Dispatch(host.Event{WindowID: sub.id, Kind: kind, Focused: true, Text: "sub", Key: host.Key{Code: 2017, Down: true}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(mh.events) != 0 || len(sh.events) != 12 {
		t.Fatal(len(mh.events), len(sh.events))
	}
	_ = a.session.Dispatch(host.Event{WindowID: 999, Kind: host.TextInput, Text: "unknown"})
	if len(mh.events) != 0 {
		t.Fatal("unknown event fell back to main")
	}
	dispatchSurface(t, a, sub.id, host.SurfaceChanged)
	_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.SurfaceMoved, Surface: host.Surface{OriginX: 50, OriginY: 60}})
	_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.WindowStateChanged, Count: 2, Command: sub.id})
	if sh.resized != 2 || sh.moved != 1 || !sub.maximized || mh.resized != 1 {
		t.Fatal("geometry/state routed to wrong window")
	}
	_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.WindowClosed})
	_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.WindowClosed})
	if !sub.closed || sh.closes != 1 || mh.closes != 0 || len(a.windows) != 1 || a.session.SurfaceFor(sub.id).Valid() || len(p.destroyed) != 0 {
		t.Fatal("native close affected sibling or destroyed twice")
	}
}
func TestSyntheticIDsAndCreationFailure(t *testing.T) {
	a, _, _ := adapterServices()
	_, _ = addWindow(t, a)
	first, _ := addWindow(t, a)
	first.Close()
	second, _ := addWindow(t, a)
	if first.id != 1 || second.id != 2 {
		t.Fatal(first.id, second.id)
	}
	native, p := multiAdapter(t)
	_, _ = addWindow(t, native)
	dispatchSurface(t, native, 0, host.SurfaceCreated)
	p.createErr = errors.New("creation failed")
	opts := defaultWindowOptions()
	if _, err := native.NewWindow(&opts, new(multiEvents)); !errors.Is(err, p.createErr) || len(native.windows) != 1 {
		t.Fatal(err, native.windows)
	}
}

func TestFrameSnapshotSurvivesWindowClose(t *testing.T) {
	a, _ := multiAdapter(t)
	main, mh := addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub, sh := addWindow(t, a)
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	mh.frame = func() { main.Close() }
	drain(t, a)
	if mh.closes != 1 || sh.frames != 1 || len(a.windows) != 1 || a.windows[0] != sub {
		t.Fatal("closing main skipped sibling frame")
	}
}

func TestSubWindowOptionsUseMainDensityBeforeSurfaceArrives(t *testing.T) {
	a, p := multiAdapter(t)
	_, _ = addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	opts := defaultWindowOptions()
	opts.Title, opts.Width, opts.Height, opts.X, opts.Y = "Floating", 240, 160, 20, 30
	opts.Frameless, opts.Transparent, opts.AlwaysOnTop, opts.FullScreen, opts.Modal = true, true, true, true, true
	opts.BackgroundColor = &backend.Color{A: 128, R: 1, G: 2, B: 3}
	value, err := a.NewWindow(&opts, new(multiEvents))
	if err != nil {
		t.Fatal(err)
	}
	w := value.(*window)
	drain(t, a)
	cfg := p.configs[0]
	if cfg.Name != "Floating" || cfg.Decorations || !cfg.Transparent || !cfg.Modal || !cfg.HasBackground || cfg.BackgroundARGB != 0x80010203 || cfg.X != 40 || cfg.Y != 60 {
		t.Fatal(cfg)
	}
	actions := map[services.WindowAction]services.WindowRequest{}
	for _, r := range p.Requests {
		if r.WindowID == w.id {
			actions[r.Action] = r
		}
	}
	if actions[services.WindowMove].A != 40 || actions[services.WindowMove].B != 60 || !actions[services.WindowTopmost].On || !actions[services.WindowFullscreen].On {
		t.Fatal(actions)
	}
	if !w.IsMaximized() || w.IsMinimized() || !reflect.DeepEqual(p.queried, []int{w.id, w.id}) {
		t.Fatal(p.queried)
	}
}

type menuMultiPlatform struct {
	*multiPlatform
	menuIDs    []int
	visibleIDs []int
}

func (p *menuMultiPlatform) SetMenubarItems(id int, items []services.MenuItem) error {
	p.menuIDs = append(p.menuIDs, id)
	return p.Platform.SetMenubarItems(id, items)
}

func (p *menuMultiPlatform) SetMenubarVisible(id int, on bool) error {
	p.visibleIDs = append(p.visibleIDs, id)
	return p.Platform.SetMenubarVisible(id, on)
}

func TestSubWindowDefersInitialMenuUntilSurfaceCreated(t *testing.T) {
	base := &multiPlatform{Platform: testsupport.New(), leaseDevice: &leaseDevice{t: t}}
	p := &menuMultiPlatform{multiPlatform: base}
	a := &Adapter{session: host.New(p), device: p}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	_, _ = addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	a.SetApplicationMenu(&backend.Menu{Items: []*backend.MenuItem{{ID: 1, Label: "App", Visible: true, Enabled: true}}})
	p.menuIDs, p.visibleIDs = nil, nil

	opts := defaultWindowOptions()
	opts.Title, opts.Width, opts.Height = "Settings", 640, 480
	opts.AutoHideMenu = true
	value, err := a.NewWindow(&opts, new(multiEvents))
	if err != nil {
		t.Fatal(err)
	}
	sub := value.(*window)
	drain(t, a)
	if len(p.menuIDs) != 0 || len(p.visibleIDs) != 0 {
		t.Fatalf("sub-window called menu plugin before surface created: menu=%v visible=%v", p.menuIDs, p.visibleIDs)
	}
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	if !reflect.DeepEqual(p.menuIDs, []int{sub.id}) || !reflect.DeepEqual(p.visibleIDs, []int{sub.id}) {
		t.Fatalf("expected deferred sub-window menu sync on SurfaceCreated, got menu=%v visible=%v", p.menuIDs, p.visibleIDs)
	}
}

func TestSubWindowFirstFramePresentsSynchronouslyBeforeMenuSync(t *testing.T) {
	base := &multiPlatform{Platform: testsupport.New(), leaseDevice: &leaseDevice{t: t}}
	p := &menuMultiPlatform{multiPlatform: base}
	a := &Adapter{session: host.New(p), device: p}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	_, _ = addWindow(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	a.SetApplicationMenu(&backend.Menu{Items: []*backend.MenuItem{{ID: 1, Label: "App", Visible: true, Enabled: true}}})
	p.menuIDs, p.visibleIDs = nil, nil

	opts := defaultWindowOptions()
	opts.Surface = true
	opts.Title, opts.Width, opts.Height = "Settings", 780, 640
	opts.TitleBarStyle = "hidden"
	opts.AutoHideMenu = true
	h := new(multiEvents)
	value, err := a.NewWindow(&opts, h)
	if err != nil {
		t.Fatal(err)
	}
	sub := value.(*window)
	if p.leaseDevice.resources != 1 {
		t.Fatalf("expected NewWindow to pre-warm sub-window renderer on retained resource context, got resources=%d", p.leaseDevice.resources)
	}
	if tb := sub.TitleBar(); tb != (backend.TitleBar{}) {
		t.Fatalf("sub-window FloatPage should not report overlay TitleBar insets: %+v", tb)
	}
	target := &leaseTarget{d: p.leaseDevice}
	r, err := newLeasedRenderer(sub, func() (render.Renderer, error) { return target, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer r.Release()
	if p.leaseDevice.resources != 2 {
		t.Fatalf("expected newLeasedRenderer to pre-warm on retained resource context, got resources=%d", p.leaseDevice.resources)
	}
	h.frame = func() {
		if h.frames == 1 {
			if h.resized != 0 {
				t.Fatalf("Resized ran before sub-window first frame (may trigger StateKey geometry IPC): resized=%d", h.resized)
			}
			if len(p.menuIDs) != 0 || len(p.visibleIDs) != 0 {
				t.Fatalf("menu IPC ran before sub-window first frame: menu=%v visible=%v", p.menuIDs, p.visibleIDs)
			}
		}
		if err := r.Render(&render.Scene{}); err != nil {
			t.Fatal(err)
		}
	}
	sub.seedDisplay(1, []services.Display{{ID: 1, RefreshRate: 120}})
	// Simulate an available-area / DisplaysChanged event emitted while the
	// sub-window is still hidden before Show() runs.
	_ = a.Event(a.session, host.Event{Kind: host.DisplaysChanged})
	if sub.displaySeeded || sub.refreshRateKnown || sub.colorKnown {
		t.Fatalf("DisplaysChanged should invalidate display state: seeded=%t rate=%t color=%t", sub.displaySeeded, sub.refreshRateKnown, sub.colorKnown)
	}
	sub.seedDisplay(1, []services.Display{{ID: 1, RefreshRate: 120}})
	sub.Show()
	drain(t, a)
	// HarmonyOS emits an initial windowRectChange (SurfaceMoved) right after
	// showWindow(), before XComponent's OnSurfaceCreated fires. That initial
	// rect notification must not wipe out the pre-seeded display capabilities
	// before Frame 1 runs.
	_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.SurfaceMoved, Surface: host.Surface{OriginX: 80, OriginY: 40}})
	if !sub.displaySeeded || !sub.colorKnown || !sub.refreshRateKnown || sub.refreshRate != 120 {
		t.Fatalf("initial SurfaceMoved before SurfaceCreated wiped seeded display state: seeded=%t color=%t rate=%t(%.0f)", sub.displaySeeded, sub.colorKnown, sub.refreshRateKnown, sub.refreshRate)
	}
	p.presents = 0
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	if sub.displaySeeded || !sub.colorKnown || !sub.refreshRateKnown {
		t.Fatalf("SurfaceCreated should consume displaySeeded while retaining seeded capabilities: seeded=%t color=%t rate=%t", sub.displaySeeded, sub.colorKnown, sub.refreshRateKnown)
	}
	if h.frames != 1 || p.presents != 1 || h.resized != 1 {
		t.Fatalf("expected synchronous first frame during SurfaceCreated, got frames=%d presents=%d resized=%d", h.frames, p.presents, h.resized)
	}
	if len(p.menuIDs) != 0 || len(p.visibleIDs) != 0 {
		t.Fatalf("menu IPC should be posted after first frame, got menu=%v visible=%v", p.menuIDs, p.visibleIDs)
	}
	drain(t, a)
	if !reflect.DeepEqual(p.menuIDs, []int{sub.id}) || !reflect.DeepEqual(p.visibleIDs, []int{sub.id}) {
		t.Fatalf("expected posted sub-window menu sync after first frame, got menu=%v visible=%v", p.menuIDs, p.visibleIDs)
	}
}
