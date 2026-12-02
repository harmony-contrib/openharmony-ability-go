package viva

import (
	"errors"
	"fmt"
	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	backend "github.com/vivaui/viva/host"
	"github.com/vivaui/viva/host/render"
	"image"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func serviceAdapter() (*Adapter, *testsupport.Platform) {
	p := testsupport.New()
	return &Adapter{session: host.New(p), visible: true}, p
}
func pump(t *testing.T, a *Adapter) {
	t.Helper()
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
}
func TestServiceDiscoveryAndPreferences(t *testing.T) {
	a, p := serviceAdapter()
	p.Config = host.Configuration{Known: true, Dark: true, Language: "zh-CN", AccessibilityEnabled: true, HighContrast: true, ReduceMotion: true}
	s := a.Services()
	if s.OpenURL == nil || s.Appearance() == app.AppearanceUnknown || !s.HighContrast() || !s.ReduceMotion() || !reflect.DeepEqual(s.PreferredLanguages(), []string{"zh-CN"}) {
		t.Fatal("system services were not exposed")
	}
	if err := s.SetAutostart(app.Autostart{Args: []string{"--hidden"}}, true); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
	if err := s.SetAutostart(app.Autostart{}, true); err != nil {
		t.Fatal(err)
	}
	if on, err := s.AutostartEnabled("app"); err != nil || !on {
		t.Fatal(on, err)
	}
	p.Err = host.ErrUnsupported
	if err := s.SetAutostart(app.Autostart{}, false); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
	a.session = host.New(&testsupport.Base{})
	s = a.Services()
	if err := s.SetAutostart(app.Autostart{}, true); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := s.AutostartEnabled(""); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
}
func TestOpenURLsQueuedOnceAndHandlerReplacement(t *testing.T) {
	a, p := serviceAdapter()
	p.Initial = "demo://initial"
	var got []string
	a.SetOpenURLHandler(func(v string) { got = append(got, v) })
	if len(got) != 0 {
		t.Fatal("inline launch callback")
	}
	p.URLWatch("demo://next")
	pump(t, a)
	if !reflect.DeepEqual(got, []string{"demo://initial", "demo://next"}) {
		t.Fatal(got)
	}
	a.SetOpenURLHandler(func(v string) { got = append(got, "new:"+v) })
	pump(t, a)
	if p.InitialReads != 1 {
		t.Fatal("initial URL replayed")
	}
	p.URLWatch("stale")
	a.SetOpenURLHandler(nil)
	pump(t, a)
	if len(got) != 2 || p.URLWatch != nil {
		t.Fatal(got)
	}
}
func TestStatusLifecycleAndDisabledMenu(t *testing.T) {
	a, p := serviceAdapter()
	clicked, selected := 0, 0
	s, err := a.AddStatusItem(backend.StatusItemConfig{Tooltip: "tip", Icon: backend.StatusIcon{Size: 1, RGBA: []byte{1, 2, 3, 255}}, OnClick: func(backend.StatusClick) { clicked++ }, Menu: func() []backend.MenuItem {
		return []backend.MenuItem{{Title: "Open", OnSelect: func() { selected++ }}, {Title: "Disabled", Disabled: true, OnSelect: func() { selected += 100 }}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	id := s.(*statusItem).id
	p.StatusClick(id)
	p.StatusMenu(id, "1")
	p.StatusMenu(id, "2")
	if clicked != 0 || selected != 0 {
		t.Fatal("inline callback")
	}
	pump(t, a)
	if clicked != 1 || selected != 1 {
		t.Fatal(clicked, selected)
	}
	if err = s.SetIcon(backend.StatusIcon{Size: 1, RGBA: []byte{4, 5, 6, 255}}); err != nil {
		t.Fatal(err)
	}
	s.SetTooltip("changed")
	if p.Status[id].Tooltip != "changed" || p.Status[id].IconRGBA[0] != 4 {
		t.Fatal(p.Status)
	}
	p.StatusClick(id)
	s.Remove()
	s.Remove()
	pump(t, a)
	if len(p.Status) != 0 || clicked != 1 {
		t.Fatal("removed item received queued click")
	}
	if err = s.SetIcon(backend.StatusIcon{Size: 1, RGBA: make([]byte, 4)}); !errors.Is(err, host.ErrClosed) {
		t.Fatal(err)
	}
}
func TestDefaultWindowSkipsBridgeCalls(t *testing.T) {
	for _, withSystem := range []bool{true, false} {
		t.Run(fmt.Sprintf("system=%t", withSystem), func(t *testing.T) {
			a, p := serviceAdapter()
			p.Err = errors.New("unexpected window bridge call")
			if !withSystem {
				a.session = host.New(&testsupport.Base{})
			}
			if _, err := a.OpenWindow(backend.Config{}); err != nil {
				t.Fatal(err)
			}
			pump(t, a)
			if len(p.Requests) != 0 || a.serviceError != nil {
				t.Fatalf("default window: requests=%+v error=%v", p.Requests, a.serviceError)
			}
		})
	}
}

func TestInitialWindowOptionalSettings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		config backend.Config
		want   services.WindowRequest
	}{
		{"title", backend.Config{Title: "Window"}, services.WindowRequest{Action: services.WindowTitle, Text: "Window"}},
		{"minimum width", backend.Config{MinWidth: 120}, services.WindowRequest{Action: services.WindowLimits, A: 120}},
		{"minimum height", backend.Config{MinHeight: 80}, services.WindowRequest{Action: services.WindowLimits, B: 80}},
		{"explicit origin", backend.Config{HasOrigin: true}, services.WindowRequest{Action: services.WindowMove}},
		{"frameless", backend.Config{WindowMode: backend.WindowFrameless}, services.WindowRequest{Action: services.WindowDecorations}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, p := serviceAdapter()
			if _, err := a.OpenWindow(tt.config); err != nil {
				t.Fatal(err)
			}
			pump(t, a)
			if !reflect.DeepEqual(p.Requests, []services.WindowRequest{tt.want}) || a.serviceError != nil {
				t.Fatalf("requests=%+v error=%v, want %+v", p.Requests, a.serviceError, tt.want)
			}
		})
	}
}

func TestInitialWindowOptionsAndDrag(t *testing.T) {
	a, p := serviceAdapter()
	a.text = newTextEngine(offscreenFont{})
	c := backend.Config{Title: "hello", MinWidth: 120, MinHeight: 80, HasOrigin: true, Origin: gfx.Point{X: 12, Y: 30}, WindowMode: backend.WindowCustomTitlebar, Icon: backend.WindowIcon{Size: 1, RGBA: []byte{1, 2, 3, 255}}, PressAt: func(float32, float32) backend.PressKind { return backend.PressMove }}
	if _, err := a.OpenWindow(c); err != nil {
		t.Fatal(err)
	}
	pump(t, a)
	want := []services.WindowRequest{{Action: services.WindowTitle, Text: "hello"}, {Action: services.WindowLimits, A: 120, B: 80}, {Action: services.WindowMove, A: 12, B: 30}, {Action: services.WindowHeaderVisible}, {Action: services.WindowTitlebarButtonsVisible, On: true}}
	if !reflect.DeepEqual(p.Requests, want) || !reflect.DeepEqual(p.Icon, c.Icon.RGBA) {
		t.Fatalf("requests=%+v icon=%v", p.Requests, p.Icon)
	}
	if err := a.Event(a.session, host.Event{Kind: host.PointerInput, Pointer: host.Pointer{Action: host.PointerDown, Button: 1}}); err != nil {
		t.Fatal(err)
	}
	pump(t, a)
	if p.Requests[len(p.Requests)-1].Action != services.WindowStartDrag {
		t.Fatal("no drag")
	}
	if a.Services().DrawsWindowControls() {
		t.Fatal("system already draws buttons")
	}
	if l, r := a.Services().TitlebarInsets(); l != 0 || r <= 0 {
		t.Fatal(l, r)
	}
}

type offscreenFont struct{}

func (offscreenFont) Measure(string, typography.Style) (typography.Metrics, error) {
	return typography.Metrics{Width: 1}, nil
}
func (offscreenFont) Rasterize(string, typography.Style, float64) (typography.Image, error) {
	// A subimage with a padded row verifies stride and Rect.Min handling.
	full := image.NewRGBA(image.Rect(0, 0, 4, 3))
	im := full.SubImage(image.Rect(1, 1, 3, 2)).(*image.RGBA)
	copy(im.Pix, []byte{10, 20, 30, 128, 40, 50, 60, 255})
	return typography.Image{Pixels: im, Baseline: 1}, nil
}
func TestOffscreenPremultipliedBGRAAndPlacement(t *testing.T) {
	a := &Adapter{text: newTextEngine(offscreenFont{})}
	l := backend.TextLabel{Value: "a", Width: 3, Height: 3, FontSize: 1, Color: backend.Color{Alpha: 1}, OriginX: 1}
	b, err := a.rasterizeOffscreenLabel(l, 1, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 36 || !reflect.DeepEqual(b[12:20], []byte{30, 20, 10, 128, 60, 50, 40, 255}) || b[0] != 0 {
		t.Fatal(b)
	}
	off, err := a.NewOffscreen(backend.OffscreenConfig{Width: 6, Height: 4, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer off.Close()
	if err = off.Set(backend.Frame{TextLabels: []backend.TextLabel{l}}); err != nil {
		t.Fatal(err)
	}
	im, err := off.Image()
	if err != nil {
		t.Fatal(err)
	}
	if im.RGBAAt(1, 1).R != 10 || im.RGBAAt(0, 1).A != 0 {
		t.Fatal("origin applied incorrectly", im.Pix)
	}
	l.Mono = true
	l.CellWidth = 1
	l.Width = 3
	l.Height = 3
	l.Runs = []gfx.TextRun{{Bytes: 1, Cells: 1, Color: gfx.Color{Alpha: 1}}}
	if b, err = a.rasterizeOffscreenLabel(l, 1, 3, 3); err != nil || len(b) != 36 {
		t.Fatal(len(b), err)
	}
	l.Runs[0].Bytes = 2
	if _, err = a.rasterizeOffscreenLabel(l, 1, 3, 3); err == nil {
		t.Fatal("invalid runs accepted")
	}
}
func TestWebHostPlacementCallbacksAndClose(t *testing.T) {
	a, p := serviceAdapter()
	ready := 0
	h := &backend.WebHost{Ready: func() { ready++ }}
	a.config = &backend.Config{Web: h}
	a.bindWeb(h)
	pump(t, a)
	if ready != 1 || h.Open == nil {
		t.Fatal("host not ready")
	}
	var loads []backend.WebLoadPhase
	v, err := h.Open(backend.WebViewConfig{ID: 7, URL: "https://example.test", OnLoad: func(l backend.WebLoad) { loads = append(loads, l.Phase) }})
	if err != nil {
		t.Fatal(err)
	}
	id := v.(*webView).id
	_, err = a.apply(backend.Frame{NativeViews: []backend.NativeView{{ID: 7, Bounds: gfx.Rect{X: 2, Y: 4, Width: 80, Height: 40}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := p.Web[id]; !s.Visible || !s.Underlay || p.Viewport.Frame.Width != 80 || p.Viewport.Frame.X != 2 {
		t.Fatal(s, p.Viewport)
	}
	if len(p.Web[id].InitializationScripts) != 1 || !strings.Contains(p.Web[id].InitializationScripts[0], "window.viva.deliver") {
		t.Fatalf("missing window.viva bridge without OnMessage: %v", p.Web[id].InitializationScripts)
	}
	p.WebCallbacks[id].PageBegin("a")
	p.WebCallbacks[id].PageEnd("a")
	if len(loads) != 0 {
		t.Fatal("inline callback")
	}
	pump(t, a)
	if len(loads) != 3 {
		t.Fatal(loads)
	}
	p.Calls = nil
	v.Load("https://other.test")
	v.LoadHTML("<b>Hi</b>", "https://base.test/?x=\"")
	v.Reload()
	v.Eval("1+1")
	v.Back()
	v.Forward()
	v.PostMessage("\"test")
	v.Focus()
	if len(p.Calls) != 8 || !strings.Contains(p.Calls[1].Text, "&#34;") || !strings.Contains(p.Calls[6].Text, "window.viva.deliver(\"\\\"test\")") || !strings.Contains(p.Calls[6].Text, "{data:\"\\\"test\"}") {
		t.Fatal(p.Calls)
	}
	_, err = a.apply(backend.Frame{NativeViews: []backend.NativeView{}}, nil)
	if err != nil || p.Web[id].Visible {
		t.Fatal(err, p.Web[id])
	}
	p.WebCallbacks[id].PageBegin("late")
	v.Close()
	v.Close()
	pump(t, a)
	if len(loads) != 3 || len(p.Web) != 0 || p.WebCallbacks[id].PageBegin != nil {
		t.Fatal("close failed")
	}
}
func TestWebSchemeAndUnsupportedCapabilities(t *testing.T) {
	a, p := serviceAdapter()
	v, err := a.openWebView(backend.WebViewConfig{ID: 1, Scheme: &backend.WebScheme{Name: "test", Serve: func(path string) (string, []byte, bool) {
		if path == "missing" {
			return "", nil, false
		}
		return "text/plain", []byte(path), true
	}}})
	if err != nil {
		t.Fatal(err)
	}
	response, err := p.Protocols[v.(*webView).id+":test"](services.WebViewProtocolRequest{URL: "test://app/hello?q=1", Method: "GET"})
	if err != nil || response.Status != 200 || string(response.Body) != "hello" {
		t.Fatal(response, err)
	}
	notFound, err := p.Protocols[v.(*webView).id+":test"](services.WebViewProtocolRequest{URL: "test://app/missing", Method: "GET"})
	if err != nil || notFound.Status != 404 || notFound.MIMEType != "text/plain" {
		t.Fatal(notFound, err)
	}
	var message string
	messages, err := a.openWebView(backend.WebViewConfig{ID: 2, BridgeMainFrameOnly: true, OnMessage: func(s string) { message = s }})
	if err != nil {
		t.Fatal(err)
	}
	id := messages.(*webView).id
	if len(p.Web[id].InitializationScripts) != 1 || !strings.Contains(p.Web[id].InitializationScripts[0], "if(window!==top)return;") {
		t.Fatal("missing page bridge")
	}
	_, err = p.Protocols[id+":viva-message"](services.WebViewProtocolRequest{URL: "viva-message://" + id + "/?message=hello%20world", Method: "GET"})
	if err != nil || message != "hello world" {
		t.Fatal(message, err)
	}
	a.session = host.New(&testsupport.Base{})
	if _, err = a.openWebView(backend.WebViewConfig{ID: 3}); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
}

type fakeProtocolStream struct {
	mu       sync.Mutex
	status   int
	header   map[string][]string
	body     []byte
	finished bool
	failed   bool
	done     chan struct{}
}

func (s *fakeProtocolStream) Respond(status int, header map[string][]string) error {
	s.mu.Lock()
	s.status = status
	s.header = header
	s.mu.Unlock()
	return nil
}
func (s *fakeProtocolStream) Write(p []byte) error {
	s.mu.Lock()
	s.body = append(s.body, p...)
	s.mu.Unlock()
	return nil
}
func (s *fakeProtocolStream) Finish() error {
	s.mu.Lock()
	s.finished = true
	s.mu.Unlock()
	close(s.done)
	return nil
}
func (s *fakeProtocolStream) Fail() error {
	s.mu.Lock()
	s.failed = true
	s.mu.Unlock()
	return nil
}

func TestWebSchemeServeAsyncStreamsWithoutBlocking(t *testing.T) {
	a, p := serviceAdapter()
	release := make(chan struct{})
	v, err := a.openWebView(backend.WebViewConfig{
		ID: 1,
		Scheme: &backend.WebScheme{
			Name: "async",
			ServeAsync: func(req backend.WebRequest, respond func(backend.WebResponse)) {
				go func() {
					<-release
					respond(backend.WebResponse{
						Status: 200,
						MIME:   "text/html; charset=utf-8",
						Data:   []byte("stream:" + req.Path),
					})
				}()
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	stream := &fakeProtocolStream{done: make(chan struct{})}
	resp, err := p.Protocols[v.(*webView).id+":async"](services.WebViewProtocolRequest{
		URL:    "async://page/index.html",
		Method: "GET",
		Stream: stream,
	})
	if err != nil || !resp.Handled {
		t.Fatalf("expected Handled streaming response immediately, got (%+v, %v)", resp, err)
	}
	close(release)
	<-stream.done
	if !stream.finished || stream.failed || stream.status != 200 || string(stream.body) != "stream:index.html" {
		t.Fatalf("stream = status=%d body=%q finished=%v failed=%v", stream.status, stream.body, stream.finished, stream.failed)
	}
	if ct := stream.header["Content-Type"]; len(ct) != 1 || ct[0] != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %v", ct)
	}
}

type holeDevice struct {
	pictureDevice
	order []string
}

func (d *holeDevice) DrawGLES(p []gpu.Primitive) error {
	for _, v := range p {
		d.order = append(d.order, fmt.Sprint("draw:", v.Layer))
	}
	return nil
}
func (d *holeDevice) ClearRegionGLES(r gpu.Rect) error { d.order = append(d.order, "hole"); return nil }
func TestNativeViewsRespectCompositingLayers(t *testing.T) {
	d := &holeDevice{}
	a := &Adapter{device: d, rectangles: []render.Rectangle{{Layer: 3}, {Layer: 1}}, nativeViews: []backend.NativeView{{ID: 1, Layer: 2, Bounds: gfx.Rect{Width: 20, Height: 10}}}, webViews: map[uint32]*webView{1: {}}}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.order, []string{"draw:1", "hole", "draw:3"}) {
		t.Fatal(d.order)
	}
}
func TestCloseUnregistersWatchersAndDropsQueuedEvents(t *testing.T) {
	a, p := serviceAdapter()
	a.device = &pictureDevice{}
	calls := 0
	a.SetOpenURLHandler(func(string) { calls++ })
	s, err := a.AddStatusItem(backend.StatusItemConfig{Icon: backend.StatusIcon{Size: 1, RGBA: make([]byte, 4)}, OnClick: func(backend.StatusClick) { calls++ }})
	if err != nil {
		t.Fatal(err)
	}
	p.URLWatch("late")
	p.StatusClick(s.(*statusItem).id)
	a.Close(a.session)
	a.Close(a.session)
	pump(t, a)
	if calls != 0 || p.URLWatch != nil || p.StatusClick != nil || len(p.Status) != 0 {
		t.Fatal("callbacks survived close")
	}
}

func TestInitialURLPrecedesPendingNativeLinks(t *testing.T) {
	a, p := serviceAdapter()
	p.Initial = "initial"
	p.PendingURLs = []string{"pending"}
	var got []string
	a.SetOpenURLHandler(func(v string) { got = append(got, v) })
	pump(t, a)
	if !reflect.DeepEqual(got, []string{"initial", "pending"}) {
		t.Fatal(got)
	}
}

func TestSecretsSoundClipboardAndWatchers(t *testing.T) {
	a, p := serviceAdapter()
	p.Config = host.Configuration{FontScale: 1, TextScale: 1}
	s := a.Services()
	if err := s.StoreSecret("svc", "account", []byte{0, 255, 1}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadSecret("svc", "account")
	if err != nil || !reflect.DeepEqual(got, []byte{0, 255, 1}) {
		t.Fatal(got, err)
	}
	got[0] = 33
	got, _ = s.LoadSecret("svc", "account")
	if got[0] != 0 {
		t.Fatal("borrowed secret bytes")
	}
	if err := s.DeleteSecret("svc", "account"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadSecret("svc", "account"); !errors.Is(err, app.ErrSecretNotFound) {
		t.Fatal(err)
	}
	if err := s.DeleteSecret("svc", "account"); err != nil {
		t.Fatal(err)
	}
	if err := s.PlaySystemSound(app.SoundWarning); err != nil || p.Sound != int(app.SoundWarning) {
		t.Fatal(p.Sound, err)
	}
	s.WatchAppearance()
	var settings []backend.DesktopSetting
	stop := s.WatchSettings(func(v backend.DesktopSetting) { settings = append(settings, v) })
	changed := host.Configuration{FontScale: 1.5, TextScale: 1, ReduceMotion: true}
	_ = a.Event(a.session, host.Event{Kind: host.ConfigurationChanged, Configuration: changed})
	_ = a.Event(a.session, host.Event{Kind: host.ConfigurationChanged, Configuration: changed})
	if !reflect.DeepEqual(settings, []backend.DesktopSetting{backend.SettingFonts | backend.SettingMotion}) {
		t.Fatal(settings)
	}
	stop()
	stop()
	changed.TextScale = 2
	_ = a.Event(a.session, host.Event{Kind: host.ConfigurationChanged, Configuration: changed})
	if len(settings) != 1 {
		t.Fatal("stopped watcher fired")
	}
	failure := errors.New("clipboard unavailable")
	imageCalls := 0
	s = a.systemServices(backend.Services{ClipboardImagePNG: func() ([]byte, error) { return []byte{1, 2}, failure }})
	s.RequestClipboardImage(func(b []byte, err error) {
		imageCalls++
		if !reflect.DeepEqual(b, []byte{1, 2}) || !errors.Is(err, failure) {
			t.Fatal(b, err)
		}
	})
	if imageCalls != 1 {
		t.Fatal(imageCalls)
	}
	p.Err = host.ErrUnsupported
	if err := s.StoreSecret("s", "a", nil); !errors.Is(err, app.ErrSecretStoreUnavailable) {
		t.Fatal(err)
	}
	if _, err := s.LoadSecret("s", "a"); !errors.Is(err, app.ErrSecretStoreUnavailable) {
		t.Fatal(err)
	}
	if err := s.DeleteSecret("s", "a"); !errors.Is(err, app.ErrSecretStoreUnavailable) {
		t.Fatal(err)
	}
	a.session = host.New(&testsupport.Base{})
	s = a.Services()
	if _, err := s.LoadSecret("s", "a"); !errors.Is(err, app.ErrSecretStoreUnavailable) {
		t.Fatal(err)
	}
	if err := s.PlaySystemSound(app.SoundDefault); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestFileDropAndAccessibilityLifecycle(t *testing.T) {
	a, p := serviceAdapter()
	first, second := gfx.IDFromBits(1<<63|13), gfx.IDFromBits(1<<62|14)
	nodes := []backend.AccessibilityNode{
		{ID: first, Role: backend.A11yRoleButton, Label: "Run", Width: 100, Height: 40, Focusable: true},
		{ID: second, Role: backend.A11yRoleText, Label: "Ready", X: 10, Y: 45, Width: 50, Height: 20, Live: gfx.LiveAssertive},
	}
	var drops []backend.FileDropEvent
	var actions []backend.AccessibilityRequest
	_, err := a.OpenWindow(backend.Config{Accessibility: nodes,
		OnFileDrop: func(e backend.FileDropEvent) (backend.Frame, bool, error) {
			drops = append(drops, e)
			return backend.Frame{}, true, nil
		},
		OnAccessibility: func(r backend.AccessibilityRequest, present func(backend.Frame) error) (bool, error) {
			actions = append(actions, r)
			return true, present(backend.Frame{})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !p.DropEnabled || len(p.AccessNodes) != 3 || p.AccessNodes[0].ParentID != -1 || len(p.AccessNodes[0].ChildIDs) != 2 {
		t.Fatal(p.DropEnabled, p.AccessNodes)
	}
	nativeID := p.AccessNodes[1].ID
	if nativeID < 0 || nativeID > 1<<31-1 || p.AccessNodes[1].Actions&services.AccessClick == 0 {
		t.Fatal(p.AccessNodes[1])
	}
	for _, kind := range []host.EventKind{host.DragEnter, host.DragMove, host.DragLeave, host.DragDrop} {
		err := a.Event(a.session, host.Event{Kind: kind, Drag: host.Drag{X: 10, Y: 20, URIs: []string{"file:///tmp/a%20b", "/tmp/local", "https://example.test", "file://remote/tmp/no"}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(drops) != 4 || drops[0].Phase != backend.FileDropOver || drops[2].Phase != backend.FileDropLeave || !reflect.DeepEqual(drops[3].Paths, []string{"/tmp/a b", "/tmp/local"}) || drops[3].X != 10 || p.DropOperation != 0 {
		t.Fatal(drops)
	}
	if err := a.Event(a.session, host.Event{Kind: host.AccessibilityAction, AccessAction: host.AccessAction{NodeID: nativeID, Action: int32(services.AccessClick)}}); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Node != first || actions[0].Action != backend.AccessibilityPress {
		t.Fatal(actions)
	}
	nodes[1].Label = "Finished"
	if _, err := a.apply(backend.Frame{Accessibility: nodes}, nil); err != nil {
		t.Fatal(err)
	}
	if p.AccessNodes[1].ID != nativeID || !reflect.DeepEqual(p.Announcements, []string{"Finished"}) || !p.Assertive[0] {
		t.Fatal(p.AccessNodes, p.Announcements)
	}
	if _, err := a.apply(backend.Frame{Accessibility: []backend.AccessibilityNode{}}, nil); err != nil {
		t.Fatal(err)
	}
	_ = a.Event(a.session, host.Event{Kind: host.AccessibilityAction, AccessAction: host.AccessAction{NodeID: nativeID, Action: int32(services.AccessClick)}})
	if len(actions) != 1 || len(p.AccessNodes) != 0 {
		t.Fatal("stale action or uncleared tree")
	}
	a.closeWindow()
	if p.DropEnabled {
		t.Fatal("drop survived window close")
	}
}

func TestNativeWebNavigation(t *testing.T) {
	a, p := serviceAdapter()
	v := &webView{a: a, native: p, id: "history"}
	v.Back()
	v.Forward()
	if len(p.Calls) != 2 || p.Calls[0].Name != "back" || p.Calls[1].Name != "forward" || p.Calls[0].ID != "history" {
		t.Fatal(p.Calls)
	}
	p.Err = errors.New("webview gone")
	v.Back()
	if !errors.Is(a.serviceError, p.Err) {
		t.Fatal(a.serviceError)
	}
	v.closed = true
	v.Forward()
	if len(p.Calls) != 3 {
		t.Fatal("closed view navigated")
	}
}

func TestTemplateStatusIcons(t *testing.T) {
	a, p := serviceAdapter()
	icon := backend.StatusIcon{Size: 1, RGBA: []byte{1, 2, 3, 255}, Template: true}
	s, err := a.AddStatusItem(backend.StatusItemConfig{Icon: icon})
	if err != nil {
		t.Fatal(err)
	}
	icon.RGBA = []byte{4, 5, 6, 255}
	if err = s.SetIcon(icon); err != nil {
		t.Fatal(err)
	}
	if got := p.Status[s.(*statusItem).id].IconRGBA; !reflect.DeepEqual(got, icon.RGBA) {
		t.Fatal(got)
	}
}
