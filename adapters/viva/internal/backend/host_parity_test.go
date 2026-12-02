package viva

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/singleinstance"
	"github.com/vivaui/viva/app/systemauth"
	"github.com/vivaui/viva/audio"
	"github.com/vivaui/viva/gfx"
	backend "github.com/vivaui/viva/host"
	"github.com/vivaui/viva/host/filewatch"
	"github.com/vivaui/viva/host/render"
	"github.com/vivaui/viva/ui/video"
)

type styledRecordDevice struct {
	events       []string
	nextTex      uint32
	createdTex   []gpu.Texture
	uploadedFmt  []host.PixelFormat
	deletedTex   []gpu.Texture
	lastRadius   float32
	lastFade     float32
	lastBounds   gpu.Rect
	allowDynamic bool
}

func (*styledRecordDevice) BeginGLES(host.Surface) error { return nil }
func (*styledRecordDevice) EndGLES(bool) error           { return nil }
func (*styledRecordDevice) ClearGLES(gpu.Color) error    { return nil }
func (d *styledRecordDevice) DrawGLES(ps []gpu.Primitive) error {
	for range ps {
		d.events = append(d.events, "rect")
	}
	return nil
}
func (d *styledRecordDevice) UploadGLES(p host.Pixels) (gpu.Texture, error) {
	d.nextTex++
	d.uploadedFmt = append(d.uploadedFmt, p.Format)
	return gpu.Texture(d.nextTex), nil
}
func (d *styledRecordDevice) CreateTextureGLES() (gpu.Texture, error) {
	if !d.allowDynamic {
		return 0, errors.New("dynamic disabled")
	}
	d.nextTex++
	tex := gpu.Texture(d.nextTex)
	d.createdTex = append(d.createdTex, tex)
	return tex, nil
}
func (d *styledRecordDevice) TextureGLES(t gpu.Texture, b, _ gpu.Rect, _ bool) error {
	d.events = append(d.events, "label")
	d.lastBounds = b
	d.lastRadius = 0
	d.lastFade = 0
	return nil
}
func (d *styledRecordDevice) TextureStyledGLES(t gpu.Texture, b, _ gpu.Rect, _ bool, radius, fade float32) error {
	d.events = append(d.events, "styled")
	d.lastBounds = b
	d.lastRadius = radius
	d.lastFade = fade
	return nil
}
func (d *styledRecordDevice) DeleteGLES(t gpu.Texture) { d.deletedTex = append(d.deletedTex, t) }
func (*styledRecordDevice) GLESInfo() gpu.Info         { return gpu.Info{} }

func TestRenderInterleavesShapesBeforeAndPassesStyledTexture(t *testing.T) {
	d := &styledRecordDevice{}
	p := &pictureProvider{}
	a := &Adapter{device: d, text: newTextEngine(p)}
	a.rectangles = []render.Rectangle{
		{Layer: 0},
		{Layer: 0},
		{Layer: 0},
	}
	pix := make([]byte, 2*2*4)
	if err := a.setLabels([]backend.TextLabel{
		{
			Width: 40, Height: 20, Layer: 0, ShapesBefore: 1,
			Bitmap: pix, BitmapWidth: 2, BitmapHeight: 2, BitmapStride: 8, BitmapID: 1, BitmapVersion: 1,
			ImageRadius: 8, ImageFade: 0.25,
		},
		{
			Value: "top", Width: 50, Height: 16, FontSize: 14, Weight: 400, Layer: 0, ShapesBefore: 3,
		},
	}, 2); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"rect", "styled", "rect", "rect", "label"}
	if !slices.Equal(d.events, want) {
		t.Fatalf("draw order = %v, want %v", d.events, want)
	}
	// Verify second render with same state keeps exact interleaving order.
	d.events = nil
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.events, want) {
		t.Fatalf("second render order = %v, want %v", d.events, want)
	}
	// Verify styled image parameters reached TextureStyledGLES.
	d.events = nil
	a.labels = a.labels[:1]
	a.rectangles = nil
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if d.lastRadius != 8 || d.lastFade != 0.25 {
		t.Fatalf("styled params = (radius=%v, fade=%v), want (8, 0.25)", d.lastRadius, d.lastFade)
	}
}

type fontRegistryProvider struct {
	pictureProvider
	registered int
	families   []typography.Family
}

func (p *fontRegistryProvider) RegisterFont(data []byte, family string) (typography.Family, error) {
	p.registered++
	name := family
	if name == "" {
		name = "CustomSans"
	}
	f := typography.Family{Name: name, Registered: true}
	p.families = append(p.families, f)
	return f, nil
}
func (p *fontRegistryProvider) FontFamilies() ([]typography.Family, error) {
	return p.families, nil
}

func TestTextEngineRegisterFontDeduplicatesAndBumpsGeneration(t *testing.T) {
	reg := &fontRegistryProvider{}
	e := newTextEngine(reg)
	fontBytes := []byte("fake-ttf-bytes-for-dedup")

	fam1, unreg1, err := e.RegisterFont(fontBytes)
	if err != nil || fam1 != "CustomSans" {
		t.Fatalf("first RegisterFont = (%q, %v)", fam1, err)
	}
	gen1 := e.FontGeneration()
	if reg.registered != 1 || gen1 == 0 {
		t.Fatalf("registered=%d gen=%d", reg.registered, gen1)
	}

	// Duplicate registration shares the native registration.
	fam2, unreg2, err := e.RegisterFont(fontBytes)
	if err != nil || fam2 != "CustomSans" || reg.registered != 1 {
		t.Fatalf("duplicate RegisterFont = (%q, %v, registered=%d)", fam2, err, reg.registered)
	}

	// First unregister keeps the registration alive; second drops it and bumps generation.
	unreg1()
	unreg1() // idempotent
	if e.FontGeneration() != gen1 {
		t.Fatalf("generation bumped before last unregister")
	}
	unreg2()
	if e.FontGeneration() <= gen1 {
		t.Fatalf("generation did not bump on final unregister")
	}
}

type syncAudioStream struct {
	mu      sync.Mutex
	samples []float32
	closed  bool
	wrote   chan struct{}
}

func (s *syncAudioStream) Write(b []float32) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return host.ErrClosed
	}
	s.samples = append(s.samples, b...)
	s.mu.Unlock()
	select {
	case s.wrote <- struct{}{}:
	default:
	}
	return nil
}

func (s *syncAudioStream) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}

type parityPlatform struct {
	*testsupport.Platform
	clipboardMu  sync.Mutex
	clipboard    []services.Record
	openedFiles  []string
	notifs       []services.Notification
	dismissed    []string
	displays     []services.Display
	audioMu      sync.Mutex
	audioStream  *syncAudioStream
	audioRate    int
	audioCh      int
	audioInFn    func(rate, channels int) (services.AudioInputStream, error)
	authMethod   services.AuthMethod
	authVerifyFn func(context.Context, string) error
	videos       func(services.VideoSource) (services.VideoPlayer, error)
}

func (p *parityPlatform) OpenAudioStream(rate, channels int) (services.AudioStream, error) {
	p.audioMu.Lock()
	defer p.audioMu.Unlock()
	p.audioRate, p.audioCh = rate, channels
	p.audioStream = &syncAudioStream{wrote: make(chan struct{}, 1)}
	return p.audioStream, nil
}

func (p *parityPlatform) OpenAudioInput(rate, channels int) (services.AudioInputStream, error) {
	p.audioMu.Lock()
	fn := p.audioInFn
	p.audioMu.Unlock()
	if fn != nil {
		return fn(rate, channels)
	}
	return nil, host.ErrUnsupported
}

func (p *parityPlatform) AuthMethod() services.AuthMethod {
	return p.authMethod
}

func (p *parityPlatform) VerifyUser(ctx context.Context, reason string) error {
	if p.authVerifyFn != nil {
		return p.authVerifyFn(ctx, reason)
	}
	return services.ErrAuthUnavailable
}

func newParityPlatform() *parityPlatform {
	return &parityPlatform{Platform: testsupport.New()}
}
func (p *parityPlatform) ReadClipboard(formats []string) ([]services.Record, error) {
	p.clipboardMu.Lock()
	defer p.clipboardMu.Unlock()
	return p.clipboard, p.Err
}
func (p *parityPlatform) WriteClipboard(records []services.Record) error {
	p.clipboardMu.Lock()
	defer p.clipboardMu.Unlock()
	p.clipboard = records
	return p.Err
}
func (p *parityPlatform) ClipboardFormats() ([]string, error) {
	p.clipboardMu.Lock()
	defer p.clipboardMu.Unlock()
	var out []string
	for _, r := range p.clipboard {
		for _, rep := range r {
			out = append(out, rep.Format)
		}
	}
	return out, p.Err
}
func (p *parityPlatform) WatchClipboard(func()) error { return p.Err }
func (p *parityPlatform) OpenURL(u string) error {
	p.Calls = append(p.Calls, testsupport.Call{Name: "open-url", Text: u})
	return p.Err
}
func (p *parityPlatform) OpenFile(path string) error {
	p.openedFiles = append(p.openedFiles, path)
	return p.Err
}
func (p *parityPlatform) RevealFile(string) error             { return p.Err }
func (p *parityPlatform) CheckURLScheme(string) (bool, error) { return true, p.Err }
func (p *parityPlatform) ShowNotification(n services.Notification) error {
	p.notifs = append(p.notifs, n)
	return p.Err
}
func (p *parityPlatform) DismissNotification(tag string) error {
	p.dismissed = append(p.dismissed, tag)
	return p.Err
}
func (p *parityPlatform) ParseNotificationResponse(uri string) (string, bool, error) {
	const prefix = "viva-notif-action://"
	if len(uri) > len(prefix) && uri[:len(prefix)] == prefix {
		return uri[len(prefix):], true, nil
	}
	return "", false, nil
}
func (p *parityPlatform) DismissAllNotifications() error          { return p.Err }
func (p *parityPlatform) Displays() ([]services.Display, error)   { return p.displays, p.Err }
func (p *parityPlatform) BundleCodeDir() (string, error)          { return "/bundle", p.Err }
func (p *parityPlatform) SetColorMode(int) error                  { return p.Err }
func (p *parityPlatform) WindowState(bool) (bool, error)          { return false, p.Err }
func (p *parityPlatform) ShowPrompt(services.Prompt) (int, error) { return 0, p.Err }
func (p *parityPlatform) OpenVideo(s services.VideoSource) (services.VideoPlayer, error) {
	if p.videos != nil {
		return p.videos(s)
	}
	return nil, host.ErrUnsupported
}

func TestWindowTitleIconDecorationAndMonitors(t *testing.T) {
	p := newParityPlatform()
	p.displays = []services.Display{
		{ID: 2, X: 1920, Y: 0, Width: 2560, Height: 1440, Scale: 2, Primary: false},
		{ID: 1, X: 0, Y: 0, Width: 1920, Height: 1080, Scale: 2, Primary: true},
	}
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	w, err := a.OpenWindow(backend.Config{Width: 400, Height: 300})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Pump()

	if err := w.(backend.WindowTitle).SetTitle("New Title"); err != nil {
		t.Fatalf("SetTitle: %v", err)
	}
	if err := w.(backend.WindowIconSetter).SetIcon(backend.WindowIcon{Size: 2, RGBA: make([]byte, 16)}); err != nil {
		t.Fatalf("SetIcon: %v", err)
	}
	decoratedDone := false
	if err := w.(backend.WindowDecoration).SetDecorated(false, func(err error) {
		if err != nil {
			t.Errorf("SetDecorated callback: %v", err)
		}
		decoratedDone = true
	}); err != nil {
		t.Fatalf("SetDecorated: %v", err)
	}
	_ = s.Pump()
	if !decoratedDone {
		t.Fatal("SetDecorated callback did not run")
	}
	if p.IconWidth != 2 || p.IconHeight != 2 {
		t.Fatalf("SetIcon dimensions = %dx%d", p.IconWidth, p.IconHeight)
	}
	var sawTitle, sawDeco bool
	for _, r := range p.Requests {
		if r.Action == services.WindowTitle && r.Text == "New Title" {
			sawTitle = true
		}
		if r.Action == services.WindowDecorations && !r.On {
			sawDeco = true
		}
	}
	if !sawTitle || !sawDeco {
		t.Fatalf("window requests missing title/decorations: %+v", p.Requests)
	}

	monitors, err := w.(backend.WindowMonitors).Monitors()
	if err != nil || len(monitors) != 2 || !monitors[0].Primary || monitors[0].Width != 960 || monitors[0].Height != 540 {
		t.Fatalf("Monitors = (%+v, %v), want primary 960x540 first", monitors, err)
	}
	if err := w.(backend.WindowMonitors).SetFullscreenAllMonitors(true); !errors.Is(err, backend.ErrFullscreenAllMonitorsUnsupported) {
		t.Fatalf("SetFullscreenAllMonitors = %v, want ErrFullscreenAllMonitorsUnsupported", err)
	}
}

func TestClipboardImageWriteFileDragOpenInBrowserAndNotifications(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	svc := a.Services()
	caps := svc.Capabilities()
	for _, capBit := range []app.Capability{
		app.CapabilityClipboardImageWrite,
		app.CapabilityClipboardImageWriteAsync,
		app.CapabilityFileDrag,
		app.CapabilityNotificationActivation,
	} {
		if !caps.Has(capBit) {
			t.Fatalf("Capabilities missing %v", capBit)
		}
	}

	// SetClipboardImage
	pngBytes := []byte{0x89, 'P', 'N', 'G'}
	if err := svc.SetClipboardImage(pngBytes); err != nil {
		t.Fatalf("SetClipboardImage: %v", err)
	}
	if len(p.clipboard) != 1 || p.clipboard[0][0].Format != "image/png" || !bytes.Equal(p.clipboard[0][0].Bytes, pngBytes) {
		t.Fatalf("clipboard write = %+v", p.clipboard)
	}

	// StartFileDrag
	if err := svc.StartFileDrag([]string{"/tmp/report.pdf"}, backend.DragEffectCopy); err != nil {
		t.Fatalf("StartFileDrag: %v", err)
	}
	if !slices.Equal(p.Drag.URIs, []string{"file:///tmp/report.pdf"}) {
		t.Fatalf("StartFileDrag URIs = %v", p.Drag.URIs)
	}

	// OpenInBrowser
	if err := svc.OpenInBrowser("/tmp/index.html"); err != nil {
		t.Fatalf("OpenInBrowser: %v", err)
	}
	if !slices.Equal(p.openedFiles, []string{"/tmp/index.html"}) {
		t.Fatalf("OpenInBrowser opened = %v", p.openedFiles)
	}

	// ShowNotification activation & cancellation without hijacking ordinary URLs
	var gotURL string
	a.SetOpenURLHandler(func(u string) { gotURL = u })
	activated := false
	cancel1, err := svc.ShowNotification(app.Notification{Title: "Hi", Body: "Body"}, app.NotificationEvents{
		OnActivate: func() { activated = true },
	})
	if err != nil {
		t.Fatalf("ShowNotification 1: %v", err)
	}
	cancel2, err := svc.ShowNotification(app.Notification{Title: "Second"}, app.NotificationEvents{})
	if err != nil {
		t.Fatalf("ShowNotification 2: %v", err)
	}
	if len(p.notifs) != 2 {
		t.Fatalf("notifications = %+v", p.notifs)
	}
	p.URLWatch("viva-notif-action://" + p.notifs[0].Tag)
	p.URLWatch("https://example.com/ordinary")
	cancel2()
	_ = s.Pump()
	if !activated {
		t.Fatal("notification activation callback did not run")
	}
	if gotURL != "https://example.com/ordinary" {
		t.Fatalf("ordinary URL = %q, want https://example.com/ordinary", gotURL)
	}
	if !slices.Equal(p.dismissed, []string{p.notifs[1].Tag}) {
		t.Fatalf("dismissed = %v, want [%s]", p.dismissed, p.notifs[1].Tag)
	}
	cancel1()
	_ = s.Pump()
	a.Close(s)
}

func TestWebViewDevToolsSchemesCallbacksAndCrashReporting(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	var gotLoad backend.WebLoad
	var gotFailure backend.WebProcessFailure
	var navURL, dlURL string

	wv, err := a.openWebView(backend.WebViewConfig{
		ID:        1,
		URL:       "https://example.com",
		Ephemeral: true,
		Scheme: &backend.WebScheme{
			Name: "app",
			ServeAsync: func(req backend.WebRequest, respond func(backend.WebResponse)) {
				respond(backend.WebResponse{
					Status:  201,
					MIME:    "text/plain",
					Headers: map[string]string{"X-Test": "ok"},
					Data:    []byte("async:" + req.Path),
				})
			},
		},
		OnLoad:          func(l backend.WebLoad) { gotLoad = l },
		OnProcessFailed: func(f backend.WebProcessFailure) { gotFailure = f },
		Navigate: func(n backend.WebNavigation) bool {
			navURL = n.URL
			return n.URL != "https://blocked.test"
		},
		NewWindow: func(u string) bool { return u == "https://external.test" },
		Download: func(u string) bool {
			dlURL = u
			return true
		},
	})
	if err != nil {
		t.Fatalf("openWebView: %v", err)
	}
	if !p.Web["viva-1"].Incognito {
		t.Fatal("Ephemeral did not set Incognito")
	}

	// DevTools
	if err := wv.(backend.WebDevTools).ShowDevTools(); err != nil {
		t.Fatalf("ShowDevTools: %v", err)
	}

	// Async scheme handler runs on session executor
	protoDone := make(chan services.WebViewProtocolResponse, 1)
	go func() {
		resp, err := p.Protocols["viva-1:app"](services.WebViewProtocolRequest{
			URL:     "app://host/hello",
			Context: context.Background(),
		})
		if err != nil {
			t.Errorf("protocol error: %v", err)
			return
		}
		protoDone <- resp
	}()
	deadline := time.Now().Add(2 * time.Second)
	var resp services.WebViewProtocolResponse
	gotProto := false
	for !gotProto && time.Now().Before(deadline) {
		_ = s.Pump()
		select {
		case resp = <-protoDone:
			gotProto = true
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if !gotProto || resp.Status != 201 || string(resp.Body) != "async:/hello" || resp.Header["X-Test"][0] != "ok" {
		t.Fatalf("ServeAsync response = (%v, %+v)", gotProto, resp)
	}

	// Callbacks: Navigate, NewWindow, Download, LoadError, RenderExited
	cb := p.WebCallbacks["viva-1"]
	if cb.WillNavigate("https://blocked.test") || navURL != "https://blocked.test" {
		t.Fatalf("WillNavigate allowed blocked URL")
	}
	if !cb.DownloadStartFull("https://example.com/a.zip", "", "", "") || dlURL != "https://example.com/a.zip" {
		t.Fatalf("DownloadStartFull failed")
	}
	cb.NewWindowFull("https://external.test", false, true)
	cb.LoadError("https://example.com/fail", -7, "ERR_TIMED_OUT")
	cb.RenderExited("crashed", 1)
	_ = s.Pump()

	if gotLoad.Code != backend.WebLoadTimeout || gotLoad.Description != "ERR_TIMED_OUT" {
		t.Fatalf("LoadError = %+v, want timeout", gotLoad)
	}
	if gotFailure != backend.WebProcessCrashed || wv.ProcessFailure() != backend.WebProcessCrashed {
		t.Fatalf("RenderExited failure = (%v, %v)", gotFailure, wv.ProcessFailure())
	}
	wv.Reload()
	if wv.ProcessFailure() != backend.WebProcessNoFailure {
		t.Fatalf("Reload did not clear ProcessFailure")
	}
	var openedExternal bool
	for _, c := range p.Calls {
		if c.Name == "open-url" && c.Text == "https://external.test" {
			openedExternal = true
		}
	}
	if !openedExternal {
		t.Fatal("NewWindow allowed URL was not opened via system.OpenURL")
	}
	wv.Close()
}

func TestInstallAudioStreamsPCMToNativeAudio(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	a.InstallAudio()
	t.Cleanup(func() { a.Close(s) })

	out, err := audio.Open(audio.Format{SampleRate: 48000, Channels: 2})
	if err != nil {
		t.Fatalf("audio.Open: %v", err)
	}
	neg := int16(-16384)
	pcm := make([]byte, 4)
	binary.LittleEndian.PutUint16(pcm[0:2], uint16(16384)) // +0.5
	binary.LittleEndian.PutUint16(pcm[2:4], uint16(neg))   // -0.5
	if _, err := out.Write(pcm); err != nil {
		t.Fatalf("Write: %v", err)
	}
	p.audioMu.Lock()
	stream := p.audioStream
	rate, ch := p.audioRate, p.audioCh
	p.audioMu.Unlock()
	select {
	case <-stream.wrote:
	case <-time.After(2 * time.Second):
		t.Fatal("audio write never reached native stream")
	}
	if err := out.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	stream.mu.Lock()
	samples := slices.Clone(stream.samples)
	closed := stream.closed
	stream.mu.Unlock()
	if rate != 48000 || ch != 2 || !closed {
		t.Fatalf("native audio state: rate=%d ch=%d closed=%v", rate, ch, closed)
	}
	if len(samples) != 2 || math.Abs(float64(samples[0]-0.5)) > 1e-4 || math.Abs(float64(samples[1]+0.5)) > 1e-4 {
		t.Fatalf("converted samples = %v, want [0.5 -0.5]", samples)
	}
}

type stubNativeVideoFrame struct {
	refs     atomic.Int32
	uploaded atomic.Int32
	allowGL  bool
	rgba     []byte
}

func (f *stubNativeVideoFrame) Retain() services.VideoNativeFrame {
	f.refs.Add(1)
	return f
}
func (f *stubNativeVideoFrame) Release() { f.refs.Add(-1) }
func (f *stubNativeVideoFrame) CopyRGBA(dst []byte) []byte {
	return append(dst[:0], f.rgba...)
}
func (f *stubNativeVideoFrame) UploadGL(uint32) bool {
	if !f.allowGL {
		return false
	}
	f.uploaded.Add(1)
	return true
}

type stubServicesVideoPlayer struct {
	mu       sync.Mutex
	frame    services.VideoFrame
	hasFrame bool
	state    services.VideoState
	closed   bool
}

func (p *stubServicesVideoPlayer) SetWake(func()) {}
func (p *stubServicesVideoPlayer) Frame() (services.VideoFrame, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hasFrame {
		return services.VideoFrame{}, false
	}
	f := p.frame
	if f.Native != nil {
		f.Native = f.Native.Retain()
	}
	return f, true
}
func (p *stubServicesVideoPlayer) State() (services.VideoState, error) { return p.state, nil }
func (p *stubServicesVideoPlayer) Size() (int, int)                    { return p.frame.Width, p.frame.Height }
func (p *stubServicesVideoPlayer) Duration() time.Duration             { return 10 * time.Second }
func (p *stubServicesVideoPlayer) Position() time.Duration             { return time.Second }
func (p *stubServicesVideoPlayer) Play()                               {}
func (p *stubServicesVideoPlayer) Pause()                              {}
func (p *stubServicesVideoPlayer) Seek(time.Duration)                  {}
func (p *stubServicesVideoPlayer) SetLoop(bool)                        {}
func (p *stubServicesVideoPlayer) SetRate(float64)                     {}
func (p *stubServicesVideoPlayer) SetVolume(float64)                   {}
func (p *stubServicesVideoPlayer) SetMuted(bool)                       {}
func (p *stubServicesVideoPlayer) Close() error                        { p.closed = true; return nil }

func TestInstallVideoUploadsGPUAndFallbackTextures(t *testing.T) {
	nf := &stubNativeVideoFrame{allowGL: true, rgba: make([]byte, 2*2*4)}
	nf.refs.Store(1)
	player := &stubServicesVideoPlayer{
		frame:    services.VideoFrame{Width: 2, Height: 2, Native: nf, Sequence: 1},
		hasFrame: true,
		state:    services.VideoReady,
	}
	p := newParityPlatform()
	p.videos = func(services.VideoSource) (services.VideoPlayer, error) { return player, nil }

	dev := &styledRecordDevice{allowDynamic: true}
	s := host.New(p)
	a := &Adapter{session: s, device: dev, text: newTextEngine(&pictureProvider{}), visible: true}
	a.InstallVideo()
	t.Cleanup(func() { a.Close(s) })

	vp, err := video.OpenURL("https://example.com/clip.mp4")
	if err != nil {
		t.Fatalf("video.OpenURL: %v", err)
	}
	vp.Play()
	if !vp.Playing() {
		t.Fatal("expected player Playing() == true")
	}

	// Pull frame via internal videoEngine and feed it through Adapter.setLabels + render.
	var eng *videoEngine
	for e := range a.videos.players {
		eng = e
	}
	pic, changed, ok := eng.Frame()
	if !ok || !changed || pic.ID == 0 || pic.Handle == 0 {
		t.Fatalf("Frame() = (%+v, changed=%v, ok=%v)", pic, changed, ok)
	}
	lbl := backend.TextLabel{
		Width: 160, Height: 90,
		TextureID: pic.ID, TextureHandle: pic.Handle, TextureVersion: 1,
		TextureWidth: pic.W, TextureHeight: pic.H,
		ImageRadius: 6, ImageFade: 0.1,
	}
	if err := a.setLabels([]backend.TextLabel{lbl}, 2); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if len(dev.createdTex) != 1 || nf.uploaded.Load() != 1 {
		t.Fatalf("GPU video upload: created=%d uploaded=%d", len(dev.createdTex), nf.uploaded.Load())
	}

	// Second render with identical version reuses GPU texture without re-uploading.
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if nf.uploaded.Load() != 1 {
		t.Fatalf("re-uploaded unchanged video frame: uploaded=%d", nf.uploaded.Load())
	}

	// Next frame falls back to RGBA UploadGLES when UploadGL returns false.
	nf2 := &stubNativeVideoFrame{allowGL: false, rgba: make([]byte, 2*2*4)}
	nf2.refs.Store(1)
	player.mu.Lock()
	player.frame = services.VideoFrame{Width: 2, Height: 2, Native: nf2, Sequence: 2}
	player.mu.Unlock()
	pic2, changed2, ok2 := eng.Frame()
	if !ok2 || !changed2 {
		t.Fatalf("second Frame() = (%+v, %v, %v)", pic2, changed2, ok2)
	}
	lbl.TextureHandle = pic2.Handle
	lbl.TextureVersion = 2
	if err := a.setLabels([]backend.TextLabel{lbl}, 2); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dev.uploadedFmt, []host.PixelFormat{host.RGBA}) {
		t.Fatalf("fallback upload formats = %v, want [RGBA]", dev.uploadedFmt)
	}

	// Closing player + adapter cleans up all video textures and closes native player.
	_ = vp.Close()
	a.Close(s)
	if !player.closed {
		t.Fatal("native VideoPlayer was not closed")
	}
	if len(dev.deletedTex) == 0 {
		t.Fatal("video GLES texture was not deleted on close")
	}
}

func TestInstallSingleInstanceCoordinatesInProcess(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	a.InstallSingleInstance()
	t.Cleanup(func() { a.Close(s) })

	got := make(chan []string, 1)
	claim, primary, err := singleinstance.SingleInstance("ohos.viva.demo", nil, func(args []string) {
		got <- args
	})
	if err != nil || !primary || claim == nil {
		t.Fatalf("first claim = (%v, %v, %v)", claim, primary, err)
	}
	defer claim.Close()

	other, primary2, err := singleinstance.SingleInstance("ohos.viva.demo", []string{"open", "/doc.md"}, func([]string) {})
	if err != nil || primary2 || other != nil {
		t.Fatalf("second claim = (%v, %v, %v)", other, primary2, err)
	}
	select {
	case args := <-got:
		if !slices.Equal(args, []string{"open", "/doc.md"}) {
			t.Fatalf("forwarded args = %v", args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("forwarded args never delivered")
	}
}

type syncAudioInputStream struct {
	chunks   chan []byte
	stopOnce sync.Once
	stopCh   chan struct{}
	stopped  atomic.Bool
	closed   atomic.Bool
}

func newSyncAudioInputStream() *syncAudioInputStream {
	return &syncAudioInputStream{
		chunks: make(chan []byte, 4),
		stopCh: make(chan struct{}),
	}
}

func (s *syncAudioInputStream) Read(pcm []byte) (int, error) {
	select {
	case chunk := <-s.chunks:
		n := copy(pcm, chunk)
		return n, nil
	case <-s.stopCh:
		return 0, io.EOF
	}
}

func (s *syncAudioInputStream) Stop() {
	s.stopped.Store(true)
	s.stopOnce.Do(func() { close(s.stopCh) })
}

func (s *syncAudioInputStream) Close() error {
	s.Stop()
	s.closed.Store(true)
	return nil
}

func TestInstallAudioInputCapturesAndUnblocksOnClose(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	a.InstallAudio()
	t.Cleanup(func() { a.Close(s) })

	// Default stub returns host.ErrUnsupported -> audio.ErrInputUnsupported.
	if _, err := audio.OpenInput(audio.Format{SampleRate: 44100, Channels: 1}); !errors.Is(err, audio.ErrInputUnsupported) {
		t.Fatalf("unsupported OpenInput err = %v, want ErrInputUnsupported", err)
	}

	stream := newSyncAudioInputStream()
	var gotRate, gotCh atomic.Int32
	p.audioMu.Lock()
	p.audioInFn = func(rate, channels int) (services.AudioInputStream, error) {
		gotRate.Store(int32(rate))
		gotCh.Store(int32(channels))
		return stream, nil
	}
	p.audioMu.Unlock()

	in, err := audio.OpenInput(audio.Format{SampleRate: 44100, Channels: 1})
	if err != nil {
		t.Fatalf("audio.OpenInput: %v", err)
	}
	want := []byte{0x12, 0x34, 0x56, 0x78}
	stream.chunks <- want

	buf := make([]byte, 4)
	n, err := in.Read(buf)
	if err != nil || n != 4 || !bytes.Equal(buf, want) {
		t.Fatalf("Read = (%d, %x, %v), want (4, %x, nil)", n, buf, err, want)
	}
	if err := in.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if gotRate.Load() != 44100 || gotCh.Load() != 1 {
		t.Fatalf("native input format = (%d, %d), want (44100, 1)", gotRate.Load(), gotCh.Load())
	}
	if !stream.stopped.Load() || !stream.closed.Load() {
		t.Fatalf("stream lifecycle: stopped=%v closed=%v", stream.stopped.Load(), stream.closed.Load())
	}
}

func TestInstallSystemAuthMapsMethodsErrorsAndCancellation(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	a.InstallSystemAuth()
	t.Cleanup(func() { a.Close(s) })

	p.authMethod = services.AuthBiometric
	if got := systemauth.Method(); got != systemauth.VerificationBiometric {
		t.Fatalf("Method(biometric) = %v, want VerificationBiometric", got)
	}
	p.authMethod = services.AuthDevicePassword
	if got := systemauth.Method(); got != systemauth.VerificationDevicePassword {
		t.Fatalf("Method(password) = %v, want VerificationDevicePassword", got)
	}
	p.authMethod = services.AuthUnavailable
	if got := systemauth.Method(); got != systemauth.VerificationUnavailable {
		t.Fatalf("Method(unavailable) = %v, want VerificationUnavailable", got)
	}

	var gotReason string
	p.authVerifyFn = func(_ context.Context, reason string) error {
		gotReason = reason
		return nil
	}
	if err := systemauth.Verify(context.Background(), "Unlock secret notes"); err != nil {
		t.Fatalf("Verify(ok): %v", err)
	}
	if gotReason != "Unlock secret notes" {
		t.Fatalf("reason = %q, want Unlock secret notes", gotReason)
	}

	cases := []struct {
		name   string
		native error
		want   error
	}{
		{"unavailable", services.ErrAuthUnavailable, systemauth.ErrUnavailable},
		{"canceled", services.ErrAuthCanceled, systemauth.ErrCanceled},
		{"foreground", services.ErrAuthForegroundRequired, systemauth.ErrForegroundRequired},
		{"failed", services.ErrAuthFailed, systemauth.ErrFailed},
	}
	for _, tc := range cases {
		p.authVerifyFn = func(context.Context, string) error { return tc.native }
		if err := systemauth.Verify(context.Background(), "Verify"); !errors.Is(err, tc.want) {
			t.Fatalf("Verify(%s) = %v, want %v", tc.name, err, tc.want)
		}
	}

	// Context cancellation propagates cleanly.
	started := make(chan struct{})
	p.authVerifyFn = func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- systemauth.Verify(ctx, "Cancelable verify")
	}()
	<-started
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Verify(canceled ctx) = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Verify did not return after context cancel")
	}

	// Closing the adapter restores default unavailable method.
	p.authMethod = services.AuthBiometric
	a.Close(s)
	if got := systemauth.Method(); got != systemauth.VerificationUnavailable {
		t.Fatalf("Method after Close = %v, want VerificationUnavailable", got)
	}
}

func TestServicesReportsNativeTexturesCapability(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)

	plain := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	if fn := plain.Services().NativeTextures; fn == nil || fn() {
		t.Fatalf("plain device NativeTextures = %v, want false", fn != nil && fn())
	}

	dyn := &Adapter{session: s, device: &styledRecordDevice{allowDynamic: true}, text: newTextEngine(&pictureProvider{}), visible: true}
	if fn := dyn.Services().NativeTextures; fn == nil || !fn() {
		t.Fatalf("dynamic device NativeTextures = %v, want true", fn != nil && fn())
	}
}

func makeInotifyRecord(wd int32, mask uint32, name string) []byte {
	padded := 0
	if name != "" {
		rawLen := len(name) + 1
		padded = (rawLen + 3) &^ 3
	}
	rec := make([]byte, inotifyEventHeaderSize+padded)
	binary.NativeEndian.PutUint32(rec[0:4], uint32(wd))
	binary.NativeEndian.PutUint32(rec[4:8], mask)
	binary.NativeEndian.PutUint32(rec[12:16], uint32(padded))
	if name != "" {
		copy(rec[inotifyEventHeaderSize:], name)
	}
	return rec
}

func TestParseInotifyBufferAndFileWatchOpener(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	t.Cleanup(func() { a.Close(s) })

	var (
		capturedSink filewatch.Sink
		closed       atomic.Bool
	)
	a.installFileWatchWith(func(dir string, tree bool, skip func(string) bool, sink filewatch.Sink) (func(), error) {
		if dir != "/work" || !tree {
			t.Errorf("opener args = (%q, %v), want (/work, true)", dir, tree)
		}
		capturedSink = sink
		return func() { closed.Store(true) }, nil
	})

	woken := make(chan struct{}, 4)
	w, err := app.WatchTree("/work", func(name string) bool { return name == ".git" }, func() {
		woken <- struct{}{}
	})
	if err != nil {
		t.Fatalf("app.WatchTree: %v", err)
	}

	// Decode inotify events covering root file, nested file, new subdir, and skipped .git dir.
	wds := map[int32]string{1: "", 2: "src"}
	var subDirs []string
	var buf []byte
	buf = append(buf, makeInotifyRecord(1, inotifyMaskCreate, "README.md")...)
	buf = append(buf, makeInotifyRecord(2, inotifyMaskCreate, "main.go")...)
	buf = append(buf, makeInotifyRecord(2, inotifyMaskIsDir|inotifyMaskCreate, "sub")...)
	buf = append(buf, makeInotifyRecord(1, inotifyMaskIsDir|inotifyMaskCreate, ".git")...)
	parseInotifyBuffer(buf, true, func(name string) bool { return name == ".git" }, wds, capturedSink, func(rel string) {
		subDirs = append(subDirs, rel)
	})

	select {
	case <-woken:
	case <-time.After(2 * time.Second):
		t.Fatal("directory watch was not woken")
	}
	pending := w.Changes(nil)
	if pending.Resync {
		t.Fatalf("unexpected Resync: %+v", pending)
	}
	wantNames := []string{"README.md", "src/main.go", "src/sub"}
	if !slices.Equal(pending.Names, wantNames) {
		t.Fatalf("Drain names = %v, want %v", pending.Names, wantNames)
	}
	if !slices.Equal(subDirs, []string{"src/sub"}) {
		t.Fatalf("new subdirs = %v, want [src/sub]", subDirs)
	}

	// Queue overflow and root removal both trigger Resync and drop removed WDs.
	parseInotifyBuffer(makeInotifyRecord(-1, inotifyMaskQOverflow, ""), true, nil, wds, capturedSink, nil)
	if pending := w.Changes(nil); !pending.Resync {
		t.Fatalf("overflow did not trigger Resync")
	}
	parseInotifyBuffer(makeInotifyRecord(2, inotifyMaskIgnored, ""), true, nil, wds, capturedSink, nil)
	if _, ok := wds[2]; ok {
		t.Fatal("IN_IGNORED did not remove subdirectory watch descriptor")
	}
	parseInotifyBuffer(makeInotifyRecord(1, inotifyMaskDeleteSelf, ""), true, nil, wds, capturedSink, nil)
	if pending := w.Changes(nil); !pending.Resync {
		t.Fatal("root IN_DELETE_SELF did not trigger Resync")
	}

	w.Close()
	if !closed.Load() {
		t.Fatal("filewatch close function did not run")
	}
}

func TestTouchPointerForwardsDevicePointerIDAndSkipsMouseOnlyBehaviors(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	a := &Adapter{session: s, device: &pictureDevice{}, text: newTextEngine(&pictureProvider{}), visible: true}
	var (
		gotEvents  []backend.PointerEvent
		pressCalls int
	)
	if _, err := a.OpenWindow(backend.Config{
		Width: 400, Height: 700,
		PressAt: func(float32, float32) backend.PressKind {
			pressCalls++
			return backend.PressMove
		},
		OnPointer: func(e backend.PointerEvent) (backend.Frame, error) {
			gotEvents = append(gotEvents, e)
			return backend.Frame{}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(100, 0)
	// Multi-finger pinch sequence: finger 7 down, finger 9 down, simultaneous
	// batch move for both fingers, multi-finger cancel, and clean follow-up up.
	inputs := []host.Pointer{
		{Action: host.PointerDown, ID: 7, X: 100, Y: 200, ScreenX: 100, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerDown, ID: 9, X: 180, Y: 200, ScreenX: 180, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerMove, ID: 7, X: 80, Y: 200, ScreenX: 80, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerMove, ID: 9, X: 220, Y: 200, ScreenX: 220, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerCancel, ID: 7, X: 80, Y: 200, ScreenX: 80, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerCancel, ID: 9, X: 220, Y: 200, ScreenX: 220, ScreenY: 200, Button: 1, Touch: true},
		{Action: host.PointerDown, ID: 11, X: 120, Y: 210, ScreenX: 120, ScreenY: 210, Button: 1, Touch: true},
		{Action: host.PointerUp, ID: 11, X: 120, Y: 210, ScreenX: 120, ScreenY: 210, Button: 1, Touch: true},
	}
	for i, pt := range inputs {
		if err := a.Event(s, host.Event{Kind: host.PointerInput, Time: now.Add(time.Duration(i) * 16 * time.Millisecond), Pointer: pt}); err != nil {
			t.Fatalf("touch event %d: %v", i, err)
		}
	}
	if pressCalls != 0 {
		t.Fatalf("PressAt called %d times on touch, want 0", pressCalls)
	}
	if len(gotEvents) != len(inputs) {
		t.Fatalf("got %d pointer events, want %d", len(gotEvents), len(inputs))
	}
	wantKinds := []backend.PointerEventKind{
		backend.PointerDown, backend.PointerDown,
		backend.PointerMove, backend.PointerMove,
		backend.PointerCancel, backend.PointerCancel,
		backend.PointerDown, backend.PointerUp,
	}
	wantIDs := []int32{7, 9, 7, 9, 7, 9, 11, 11}
	for i, ev := range gotEvents {
		if ev.Device != gfx.PointerTouch || ev.PointerID != wantIDs[i] || ev.Kind != wantKinds[i] || ev.ClickCount != 0 {
			t.Fatalf("event[%d] = (device=%v id=%d kind=%v clicks=%d), want (PointerTouch, %d, %v, 0)", i, ev.Device, ev.PointerID, ev.Kind, ev.ClickCount, wantIDs[i], wantKinds[i])
		}
	}

	// Mouse press still uses PointerMouse and invokes PressAt.
	if err := a.Event(s, host.Event{Kind: host.PointerInput, Time: now.Add(time.Second), Pointer: host.Pointer{Action: host.PointerDown, ID: 1, X: 10, Y: 10, Button: 1, Touch: false}}); err != nil {
		t.Fatalf("mouse event: %v", err)
	}
	if pressCalls != 1 {
		t.Fatalf("PressAt called %d times on mouse, want 1", pressCalls)
	}
}

func TestFrameWindowNotifiesFramePresentedAfterRedraw(t *testing.T) {
	p := newParityPlatform()
	s := host.New(p)
	dev := &styledRecordDevice{}
	a := &Adapter{session: s, device: dev, text: newTextEngine(&pictureProvider{}), visible: true}
	waker := &backend.Waker{}
	var order []string
	if _, err := a.OpenWindow(backend.Config{
		Width: 300, Height: 400,
		Waker: waker,
		OnRedraw: func() (backend.Frame, error) {
			order = append(order, "redraw")
			return backend.Frame{}, nil
		},
		FramePresented: func() {
			order = append(order, "presented")
		},
	}); err != nil {
		t.Fatal(err)
	}
	waker.Wake()
	if err := a.Frame(s, host.Frame{Surface: host.Surface{Generation: 1, Width: 300, Height: 400, Scale: 1}}); err != nil {
		t.Fatalf("Frame: %v", err)
	}
	want := []string{"redraw", "presented"}
	if !slices.Equal(order, want) {
		t.Fatalf("frame lifecycle order = %v, want %v", order, want)
	}
}
