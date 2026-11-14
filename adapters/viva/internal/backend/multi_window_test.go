package viva

import (
	"errors"
	"reflect"
	"testing"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type multiPlatform struct {
	*testsupport.Platform
	configs            []services.SubWindowConfig
	destroyed, queried []int
	next               int
	createErr          error
}

func (p *multiPlatform) CreateSubWindow(c services.SubWindowConfig) (int, error) {
	p.configs = append(p.configs, c)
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
func (*multiPlatform) SubWindowSurface(int) (host.Surface, bool) { return host.Surface{}, false }

type multiDevice struct {
	pictureDevice
	active   bool
	bindings []host.Surface
	presents []bool
	clearErr error
}

func (d *multiDevice) BeginGLES(s host.Surface) error {
	if d.active {
		return errors.New("overlapping GLES leases")
	}
	if !s.Valid() {
		return host.ErrSurfaceLost
	}
	d.active = true
	d.bindings = append(d.bindings, s)
	return nil
}
func (d *multiDevice) EndGLES(present bool) error {
	if !d.active {
		return errors.New("GLES lease already ended")
	}
	d.active = false
	d.presents = append(d.presents, present)
	return nil
}
func (d *multiDevice) ClearGLES(gpu.Color) error { return d.clearErr }
func multiAdapter(t *testing.T) (*Adapter, *multiPlatform, *multiDevice) {
	t.Helper()
	p := &multiPlatform{Platform: testsupport.New()}
	d := new(multiDevice)
	a := &Adapter{session: host.New(p), device: d, text: newTextEngine(offscreenFont{}), visible: true}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	return a, p, d
}
func addWindow(t *testing.T, a *Adapter, c app.BackendConfig) window {
	t.Helper()
	if c.Width == 0 {
		c.Width, c.Height = 240, 160
	}
	w, err := a.OpenWindow(c)
	if err != nil {
		t.Fatal(err)
	}
	return w.(window)
}
func dispatchSurface(t *testing.T, a *Adapter, id int, kind host.EventKind) {
	t.Helper()
	if err := a.session.Dispatch(host.Event{WindowID: id, Kind: kind, Surface: host.Surface{Width: 480, Height: 320, Scale: 2}}); err != nil {
		t.Fatal(err)
	}
}
func TestSubWindowCreationImmediateAndDeferred(t *testing.T) {
	for _, deferred := range []bool{false, true} {
		t.Run(map[bool]string{false: "immediate", true: "deferred"}[deferred], func(t *testing.T) {
			a, p, _ := multiAdapter(t)
			addWindow(t, a, app.BackendConfig{})
			if !deferred {
				dispatchSurface(t, a, 0, host.SurfaceCreated)
			}
			actions := new(app.BackendWindowActions)
			ready := 0
			web := &app.BackendWebHost{Ready: func() { ready++ }}
			sub := addWindow(t, a, app.BackendConfig{Title: "Sub", Width: 240, Height: 160, MinWidth: 80, HasOrigin: true, Origin: gfx.Point{X: 20, Y: 30}, Actions: actions, Web: web})
			if deferred {
				if sub.id >= 0 || len(p.configs) != 0 {
					t.Fatal("created before main surface")
				}
				pump(t, a)
				if ready != 0 {
					t.Fatal("web host ready before window exists")
				}
				dispatchSurface(t, a, 0, host.SurfaceCreated)
			}
			pump(t, a)
			if sub.id != 7 || !sub.created || len(p.configs) != 1 || ready != 1 {
				t.Fatal(sub.id, p.configs, ready)
			}
			c := p.configs[0]
			if c.Name != "Sub" || c.Width != 480 || c.Height != 320 || c.X != 40 || c.Y != 60 || !c.Show {
				t.Fatal(c)
			}
			for _, r := range p.Requests {
				if r.WindowID != 7 {
					t.Fatal("sub-window option targeted main", r)
				}
			}
			p.Requests = nil
			actions.Minimize()
			actions.ToggleMaximize()
			pump(t, a)
			if len(p.Requests) != 2 || p.Requests[0].WindowID != 7 || p.Requests[1].Action != services.WindowRestore || !reflect.DeepEqual(p.queried, []int{7}) {
				t.Fatal(p.Requests, p.queried)
			}
			if err := sub.SetFullscreen(true); err != nil || !sub.Fullscreen() || a.fullscreen {
				t.Fatal(err)
			}
			if p.Requests[len(p.Requests)-1].WindowID != 7 {
				t.Fatal(p.Requests)
			}
			v, err := web.Open(app.BackendWebViewConfig{ID: 1})
			if err != nil {
				t.Fatal(err)
			}
			if p.Web[v.(*webView).id].WindowID != 7 {
				t.Fatal(p.Web)
			}
		})
	}
}
func TestMultiWindowIndependentGLESLeases(t *testing.T) {
	a, _, d := multiAdapter(t)
	addWindow(t, a, app.BackendConfig{})
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub := addWindow(t, a, app.BackendConfig{})
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	if err := a.Frame(a.session, host.Frame{Surface: a.session.Surface()}); err != nil {
		t.Fatal(err)
	}
	if len(d.bindings) != 2 || d.bindings[0].WindowID != 0 || d.bindings[1].WindowID != sub.id || !reflect.DeepEqual(d.presents, []bool{true, true}) || d.active {
		t.Fatal(d)
	}
	d.bindings, d.presents = nil, nil
	dispatchSurface(t, a, 0, host.SurfaceDestroyed)
	if err := a.Frame(a.session, host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if len(d.bindings) != 1 || d.bindings[0].WindowID != sub.id {
		t.Fatal(d.bindings)
	}
	d.clearErr = errors.New("draw failure")
	if err := a.Frame(a.session, host.Frame{}); !errors.Is(err, d.clearErr) || d.active || d.presents[len(d.presents)-1] {
		t.Fatal("failed frame leaked or presented", err, d)
	}
}
func TestMultiWindowEventRouting(t *testing.T) {
	a, _, _ := multiAdapter(t)
	mainEvents, subEvents := map[string]int{}, map[string]int{}
	config := func(events map[string]int) app.BackendConfig {
		return app.BackendConfig{
			OnPointer: func(app.BackendPointerEvent) (app.BackendFrame, error) {
				events["pointer"]++
				return app.BackendFrame{}, nil
			},
			OnScroll: func(app.BackendScrollEvent) (app.BackendFrame, error) {
				events["scroll"]++
				return app.BackendFrame{}, nil
			},
			OnKey:         func(app.BackendKeyEvent) (app.BackendFrame, error) { events["key"]++; return app.BackendFrame{}, nil },
			OnFocusLost:   func() (app.BackendFrame, error) { events["blur"]++; return app.BackendFrame{}, nil },
			OnResize:      func(app.BackendSize) (app.BackendFrame, error) { events["resize"]++; return app.BackendFrame{}, nil },
			OnFrameChange: func(gfx.Rect) { events["move"]++ },
			OnFileDrop: func(app.BackendFileDropEvent) (app.BackendFrame, bool, error) {
				events["drag"]++
				return app.BackendFrame{}, true, nil
			},
			TextInput: &app.BackendTextInput{Placed: true, State: app.BackendTextState{Value: "abc"}, OnEvent: func(app.BackendTextEvent) (app.BackendTextState, error) {
				events["text"]++
				return app.BackendTextState{Value: "abc"}, nil
			}},
			Accessibility: []app.BackendAccessibilityNode{{ID: gfx.IDFromBits(1), Role: app.BackendA11yRoleButton}},
			OnAccessibility: func(app.BackendAccessibilityRequest, func(app.BackendFrame) error) (bool, error) {
				events["access"]++
				return true, nil
			},
		}
	}
	addWindow(t, a, config(mainEvents))
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub := addWindow(t, a, config(subEvents))
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	clear(mainEvents)
	clear(subEvents)
	for _, kind := range []host.EventKind{host.PointerInput, host.ScrollInput, host.KeyInput, host.TextInput, host.DeleteBackward, host.DeleteForward, host.Enter, host.TextPreedit, host.TextPreeditEnd, host.TextSelection, host.MoveCaret, host.TextCommand, host.DragEnter, host.DragMove, host.DragLeave, host.DragDrop, host.DragEnd, host.AccessibilityAction, host.FocusChanged, host.SurfaceChanged, host.SurfaceMoved, host.WindowStateChanged} {
		e := host.Event{WindowID: sub.id, Kind: kind, Text: "a", Count: 2, Surface: host.Surface{Width: 240, Height: 160, Scale: 1}, AccessAction: host.AccessAction{NodeID: 1, Action: int32(services.AccessClick)}}
		if kind == host.MoveCaret {
			e.Command = 3
		}
		if err := a.session.Dispatch(e); err != nil {
			t.Fatal(kind, err)
		}
	}
	if len(mainEvents) != 0 || subEvents["pointer"] != 1 || subEvents["scroll"] != 1 || subEvents["key"] != 1 || subEvents["text"] != 9 || subEvents["drag"] != 4 || subEvents["access"] != 1 || subEvents["blur"] != 1 || subEvents["resize"] != 1 || subEvents["move"] != 1 || !sub.maximized || a.maximized {
		t.Fatal(mainEvents, subEvents)
	}
	_ = a.session.Dispatch(host.Event{WindowID: 999, Kind: host.TextInput, Text: "unknown"})
	if len(mainEvents) != 0 {
		t.Fatal(mainEvents)
	}
	if b, ok := sub.Frame(); !ok || b.Width != 240 || a.bounds.Width != 240 {
		t.Fatal(b, ok)
	}
	dispatchSurface(t, a, sub.id, host.SurfaceDestroyed)
	if sub.currentSurface().Valid() || !a.session.Surface().Valid() {
		t.Fatal("detach affected main")
	}
}
func TestSubWindowCloseAndNativeClose(t *testing.T) {
	for _, mode := range []string{"backend", "request", "native"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := multiAdapter(t)
			mainClosed, subClosed := 0, 0
			drop := func(app.BackendFileDropEvent) (app.BackendFrame, bool, error) { return app.BackendFrame{}, true, nil }
			addWindow(t, a, app.BackendConfig{OnClosed: func() { mainClosed++ }, OnFileDrop: drop})
			dispatchSurface(t, a, 0, host.SurfaceCreated)
			var confirm func()
			sub := addWindow(t, a, app.BackendConfig{OnClosed: func() { subClosed++ }, OnCloseRequest: func(f func()) { confirm = f }, OnFileDrop: drop})
			dispatchSurface(t, a, sub.id, host.SurfaceCreated)
			if mode == "native" {
				_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.WindowClosed})
			} else {
				if mode == "request" {
					_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.CloseRequested})
				} else {
					sub.Close()
				}
				pump(t, a)
				if confirm == nil || sub.closed || len(p.destroyed) != 0 {
					t.Fatal("close was not confirmable")
				}
				confirm()
				confirm()
				pump(t, a)
			}
			_ = a.session.Dispatch(host.Event{WindowID: sub.id, Kind: host.WindowClosed})
			sub.Close()
			pump(t, a)
			if subClosed != 1 || mainClosed != 0 || a.closed || a.config == nil || a.session.Closed() || len(a.subWindows) != 0 || !p.DropEnabled {
				t.Fatal("sub close affected main")
			}
			want := []int{7}
			if mode == "native" {
				want = nil
			}
			if !reflect.DeepEqual(p.destroyed, want) {
				t.Fatal(p.destroyed)
			}
		})
	}
}
func TestSubWindowUnsupportedFailureAndDeferredClose(t *testing.T) {
	a, _ := serviceAdapter()
	addWindow(t, a, app.BackendConfig{})
	if _, err := a.OpenWindow(app.BackendConfig{}); !errors.Is(err, host.ErrUnsupported) {
		t.Fatal(err)
	}
	a, p, _ := multiAdapter(t)
	addWindow(t, a, app.BackendConfig{})
	sub := addWindow(t, a, app.BackendConfig{})
	sub.Close()
	pump(t, a)
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	if len(p.configs) != 0 || len(a.subWindows) != 0 {
		t.Fatal("closed deferred window created")
	}
	p.createErr = errors.New("creation failed")
	if _, err := a.OpenWindow(app.BackendConfig{}); !errors.Is(err, p.createErr) || len(a.subWindows) != 0 {
		t.Fatal(err)
	}
}

func TestDeferredCreationFailureDoesNotBlockMainAndCanRetry(t *testing.T) {
	a, p, _ := multiAdapter(t)
	resized := 0
	addWindow(t, a, app.BackendConfig{OnResize: func(app.BackendSize) (app.BackendFrame, error) { resized++; return app.BackendFrame{}, nil }})
	sub := addWindow(t, a, app.BackendConfig{})
	p.createErr = errors.New("temporarily unavailable")
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	if resized != 1 || sub.id >= 0 || !errors.Is(a.serviceError, p.createErr) {
		t.Fatal(resized, sub.id, a.serviceError)
	}
	p.createErr = nil
	dispatchSurface(t, a, 0, host.SurfaceChanged)
	if !sub.created || sub.id != 7 || resized != 2 {
		t.Fatal(sub.id, resized)
	}
}
func TestWindowWakersAndWebIDsStayIndependent(t *testing.T) {
	a, p, _ := multiAdapter(t)
	mainWake, subWake := new(app.BackendWaker), new(app.BackendWaker)
	mainDraws, subDraws := 0, 0
	main := addWindow(t, a, app.BackendConfig{Waker: mainWake, OnRedraw: func() (app.BackendFrame, error) { mainDraws++; return app.BackendFrame{}, nil }})
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub := addWindow(t, a, app.BackendConfig{Waker: subWake, OnRedraw: func() (app.BackendFrame, error) {
		subDraws++
		return app.BackendFrame{Rectangles: []app.BackendRectangle{{}}}, nil
	}})
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	pump(t, a)
	subWake.Wake()
	subWake.Wake()
	pump(t, a)
	if mainDraws != 0 || subDraws != 1 || len(a.rectangles) != 0 || len(sub.rectangles) != 1 {
		t.Fatal(mainDraws, subDraws)
	}
	mainWeb, err := main.openWebView(app.BackendWebViewConfig{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	subWeb, err := sub.openWebView(app.BackendWebViewConfig{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if mainWeb.(*webView).id == subWeb.(*webView).id || len(p.Web) != 2 {
		t.Fatal(p.Web)
	}
	sub.Close()
	pump(t, a)
	subWake.Wake()
	pump(t, a)
	if subDraws != 1 || len(p.Web) != 1 || mainWeb.(*webView).closed {
		t.Fatal(subDraws, p.Web)
	}
}

func TestFrameQueriesConcurrentWithWindowClose(t *testing.T) {
	a, _, _ := multiAdapter(t)
	addWindow(t, a, app.BackendConfig{})
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	sub := addWindow(t, a, app.BackendConfig{})
	dispatchSurface(t, a, sub.id, host.SurfaceCreated)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				sub.Frame()
			}
		}
	}()
	defer func() { close(stop); <-done }()
	for range 10 {
		dispatchSurface(t, a, sub.id, host.SurfaceChanged)
	}
	sub.Close()
	pump(t, a)
	if _, ok := sub.Frame(); ok {
		t.Fatal("closed window has a live frame")
	}
}
func TestInvalidSubWindowContentDestroysBeforeOnClosed(t *testing.T) {
	a, p, _ := multiAdapter(t)
	addWindow(t, a, app.BackendConfig{})
	dispatchSurface(t, a, 0, host.SurfaceCreated)
	closed := 0
	_, err := a.OpenWindow(app.BackendConfig{TextLabels: []app.BackendTextLabel{{Width: 1, Height: 1, BitmapID: 1, BitmapWidth: 1, BitmapHeight: 1}}, OnClosed: func() {
		closed++
		if !reflect.DeepEqual(p.destroyed, []int{7}) {
			t.Fatal("OnClosed ran before destroy", p.destroyed)
		}
	}})
	if err == nil || closed != 1 || a.config == nil || len(a.subWindows) != 0 {
		t.Fatal(err, closed)
	}
}
