//go:build mygo_custom_backend && !js

package mygo

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type memoryCookieStore struct {
	cleared int
	cookies []services.WebViewCookie
}

func (m *memoryCookieStore) Cookies(string) ([]services.WebViewCookie, error) {
	return append([]services.WebViewCookie(nil), m.cookies...), nil
}
func (m *memoryCookieStore) SetCookie(_ string, c services.WebViewCookie) error {
	m.cookies = append(m.cookies, c)
	return nil
}
func (m *memoryCookieStore) DeleteCookie(_ string, _ services.WebViewCookie) error { return nil }
func (m *memoryCookieStore) ClearCookies() error {
	m.cleared++
	m.cookies = nil
	return nil
}

type extraMyGoPlatform struct {
	*testsupport.Platform
	displays []services.Display
	geometry services.WindowGeometry

	localeInfo    services.LocaleRegionInfo
	localeCalls   int
	savedLocale   string
	pkgMeta       services.PackageMetadata
	pkgCalls      int
	netStatus     services.NetworkStatusInfo
	powerStatus   services.PowerStatusInfo
	delayID       int
	canceledDelay []int
	nowPlaying    []services.NowPlayingSpec
	sysCallbacks  services.SystemEventCallbacks

	trashed        []string
	fileIcons      []string
	clipboardWatch func()
	privacyCalls   []bool
	shadowCalls    []testsupport.Call
	titleBtnRect   services.Bounds
	inputRegions   [][]services.Bounds
	inputResets    []bool
	blurRadii      []float64
	placements     []services.Bounds
	focusSurfaces  []int

	defCookies         *memoryCookieStore
	ephCookies         *memoryCookieStore
	clearedDefCache    int
	clearedDefStorage  int
	clearedDefHTTPAuth int
	clearedEphStorage  int

	asyncScripts     []string
	asyncResult      string
	reloadNoCache    []string
	serializedState  []byte
	restoredState    []byte
	mutedCalls       []bool
	docOptScripts    []string
	resolvedDownload []testsupport.Call
	resolvedPerm     []testsupport.Call
	resolvedAuth     []testsupport.Call
	resolvedSSL      []testsupport.Call
}

func newExtraMyGoPlatform() *extraMyGoPlatform {
	return &extraMyGoPlatform{
		Platform: testsupport.New(),
		displays: []services.Display{{
			ID: 1, Width: 1920, Height: 1080, Scale: 2, Primary: true,
			WorkArea: services.Bounds{X: 0, Y: 0, Width: 1920, Height: 1000},
		}},
		localeInfo:   services.LocaleRegionInfo{Locale: "zh-CN", PreferredLanguage: "zh-Hans", FirstWeekday: 1, HourCycle: 24},
		pkgMeta:      services.PackageMetadata{Identifier: "dev.ability.go.test", Name: "TestApp", Version: "1.2.3"},
		netStatus:    services.NetworkStatusInfo{Online: true, Metered: false},
		powerStatus:  services.PowerStatusInfo{OnBattery: true, HasBattery: true},
		delayID:      42,
		titleBtnRect: services.Bounds{X: 16, Y: 8, Width: 104, Height: 32},
		defCookies:   &memoryCookieStore{},
		ephCookies:   &memoryCookieStore{},
		asyncResult:  `"ok"`,
	}
}

func (p *extraMyGoPlatform) Displays() ([]services.Display, error) { return p.displays, p.Err }
func (p *extraMyGoPlatform) ClipboardFormats() ([]string, error)   { return nil, p.Err }
func (p *extraMyGoPlatform) ReadClipboard([]string) ([]services.Record, error) {
	return nil, p.Err
}
func (p *extraMyGoPlatform) WriteClipboard([]services.Record) error { return p.Err }
func (p *extraMyGoPlatform) WatchClipboard(fn func()) error {
	p.clipboardWatch = fn
	return p.Err
}
func (p *extraMyGoPlatform) WindowGeometry(int) (services.WindowGeometry, error) {
	return p.geometry, p.Err
}
func (p *extraMyGoPlatform) SetWindowBoundsOnDisplay(_ int, _ int64, r services.Bounds) error {
	p.placements = append(p.placements, r)
	return p.Err
}
func (p *extraMyGoPlatform) CreateSubWindow(services.SubWindowConfig) (int, error) { return 7, p.Err }
func (*extraMyGoPlatform) DestroySubWindow(int) error                              { return nil }
func (*extraMyGoPlatform) WindowStateFor(int, bool) (bool, error)                  { return false, nil }
func (*extraMyGoPlatform) SubWindowSurface(int) (host.Surface, bool)               { return host.Surface{}, false }

func (p *extraMyGoPlatform) LocaleRegion() (services.LocaleRegionInfo, error) {
	p.localeCalls++
	return p.localeInfo, p.Err
}
func (p *extraMyGoPlatform) SetAppPreferredLanguage(tag string) (bool, error) {
	p.savedLocale = tag
	return p.Err == nil, p.Err
}
func (p *extraMyGoPlatform) PackageInfo() (services.PackageMetadata, error) {
	p.pkgCalls++
	return p.pkgMeta, p.Err
}
func (p *extraMyGoPlatform) NetworkStatus() (services.NetworkStatusInfo, error) {
	return p.netStatus, p.Err
}
func (p *extraMyGoPlatform) PowerStatus() (services.PowerStatusInfo, error) {
	return p.powerStatus, p.Err
}
func (p *extraMyGoPlatform) RequestSuspendDelay(string) (int, error) { return p.delayID, p.Err }
func (p *extraMyGoPlatform) CancelSuspendDelay(id int) error {
	p.canceledDelay = append(p.canceledDelay, id)
	return p.Err
}
func (p *extraMyGoPlatform) SetNowPlaying(spec services.NowPlayingSpec) error {
	p.nowPlaying = append(p.nowPlaying, spec)
	return p.Err
}
func (p *extraMyGoPlatform) WatchSystemEvents(cb services.SystemEventCallbacks) {
	p.sysCallbacks = cb
}

func (p *extraMyGoPlatform) TrashItem(path string) (string, error) {
	p.trashed = append(p.trashed, path)
	return "trash://" + path, p.Err
}
func (p *extraMyGoPlatform) FileIcon(path, ext string, sizePx int) ([]byte, error) {
	p.fileIcons = append(p.fileIcons, path+":"+ext)
	return []byte{byte(sizePx)}, p.Err
}

func (p *extraMyGoPlatform) SetWindowPrivacyMode(_ int, enabled bool) error {
	p.privacyCalls = append(p.privacyCalls, enabled)
	return p.Err
}
func (p *extraMyGoPlatform) SetWindowShadow(_ int, enabled bool, radius float64) error {
	p.shadowCalls = append(p.shadowCalls, testsupport.Call{On: enabled, Number: radius})
	return p.Err
}
func (p *extraMyGoPlatform) WindowTitleButtonRect(int) (services.Bounds, error) {
	return p.titleBtnRect, p.Err
}
func (p *extraMyGoPlatform) SetWindowInputRegion(_ int, rects []services.Bounds, reset bool) error {
	p.inputRegions = append(p.inputRegions, rects)
	p.inputResets = append(p.inputResets, reset)
	return p.Err
}
func (p *extraMyGoPlatform) SetWindowBlur(_ int, radius float64) error {
	p.blurRadii = append(p.blurRadii, radius)
	return p.Err
}
func (p *extraMyGoPlatform) FocusSurface(id int) error {
	p.focusSurfaces = append(p.focusSurfaces, id)
	return p.Err
}

func (p *extraMyGoPlatform) DefaultCookieStore() services.CookieStore   { return p.defCookies }
func (p *extraMyGoPlatform) EphemeralCookieStore() services.CookieStore { return p.ephCookies }
func (p *extraMyGoPlatform) ClearDefaultResourceCache() error           { p.clearedDefCache++; return p.Err }
func (p *extraMyGoPlatform) ClearDefaultWebStorage() error              { p.clearedDefStorage++; return p.Err }
func (p *extraMyGoPlatform) ClearDefaultHTTPAuth() error                { p.clearedDefHTTPAuth++; return p.Err }
func (p *extraMyGoPlatform) ClearEphemeralWebStorage() error            { p.clearedEphStorage++; return p.Err }

func (p *extraMyGoPlatform) WebViewEvaluateAsyncScript(_ string, script string) (string, error) {
	p.asyncScripts = append(p.asyncScripts, script)
	return p.asyncResult, p.Err
}
func (p *extraMyGoPlatform) WebViewReloadIgnoreCache(id string) error {
	p.reloadNoCache = append(p.reloadNoCache, id)
	return p.Err
}
func (p *extraMyGoPlatform) WebViewSerializeState(string) ([]byte, error) {
	return p.serializedState, p.Err
}
func (p *extraMyGoPlatform) WebViewRestoreState(_ string, st []byte) (bool, error) {
	p.restoredState = append([]byte(nil), st...)
	return p.Err == nil, p.Err
}
func (p *extraMyGoPlatform) SetWebViewAudioMuted(_ string, muted bool) error {
	p.mutedCalls = append(p.mutedCalls, muted)
	return p.Err
}
func (p *extraMyGoPlatform) UpdateWebViewDocumentOptions(_ string, _ *bool, scripts []string) error {
	p.docOptScripts = append([]string(nil), scripts...)
	return p.Err
}
func (p *extraMyGoPlatform) WebViewResolveDownload(_, did string, allow bool, path string) error {
	p.resolvedDownload = append(p.resolvedDownload, testsupport.Call{ID: did, On: allow, Text: path})
	return p.Err
}
func (p *extraMyGoPlatform) WebViewResolvePermission(_, rid string, allow bool, _ []string) error {
	p.resolvedPerm = append(p.resolvedPerm, testsupport.Call{ID: rid, On: allow})
	return p.Err
}
func (p *extraMyGoPlatform) WebViewResolveHTTPAuth(_, rid, action, user string, _ string) error {
	p.resolvedAuth = append(p.resolvedAuth, testsupport.Call{ID: rid, Name: action, Text: user})
	return p.Err
}
func (p *extraMyGoPlatform) WebViewResolveSSLError(_, rid string, allow bool) error {
	p.resolvedSSL = append(p.resolvedSSL, testsupport.Call{ID: rid, On: allow})
	return p.Err
}

type extraMyGoAppHandler struct {
	appEvents
	becameActive   int
	resignedActive int
	localeChanged  int
	powerEvents    []string
	netChanges     []backend.NetworkStatus
	mediaCommands  []backend.MediaCommand
	mediaPositions []time.Duration
}

func (h *extraMyGoAppHandler) DidBecomeActive()    { h.becameActive++ }
func (h *extraMyGoAppHandler) DidResignActive()    { h.resignedActive++ }
func (h *extraMyGoAppHandler) LocaleChanged()      { h.localeChanged++ }
func (h *extraMyGoAppHandler) PowerEvent(e string) { h.powerEvents = append(h.powerEvents, e) }
func (h *extraMyGoAppHandler) NetworkChanged(s backend.NetworkStatus) {
	h.netChanges = append(h.netChanges, s)
}
func (h *extraMyGoAppHandler) MediaCommand(c backend.MediaCommand, pos time.Duration) {
	h.mediaCommands = append(h.mediaCommands, c)
	h.mediaPositions = append(h.mediaPositions, pos)
}

type extraMyGoWinHandler struct {
	windowEvents
	shouldCloseResp bool
	surfaceEvents   []backend.SurfaceEvent
	willNavigate    bool
	newWindowURLs   []string
	downloadPath    string
	downloadEnded   []string
	permGranted     bool
	authResp        backend.AuthResponse
	sslAllow        bool
	audioChanges    []bool
	loadFailed      []string
	gone            []string
}

func (h *extraMyGoWinHandler) ShouldClose() bool { return h.shouldCloseResp }
func (h *extraMyGoWinHandler) Blurred()          {}
func (h *extraMyGoWinHandler) Focused()          {}
func (h *extraMyGoWinHandler) Closed()           {}
func (h *extraMyGoWinHandler) Unmaximized()      {}
func (h *extraMyGoWinHandler) Restored()         {}
func (h *extraMyGoWinHandler) SurfaceEvent(ev backend.SurfaceEvent) bool {
	h.surfaceEvents = append(h.surfaceEvents, ev)
	return true
}
func (h *extraMyGoWinHandler) WillNavigate(backend.Navigation) bool { return h.willNavigate }
func (h *extraMyGoWinHandler) NewWindow(req backend.NewWindowRequest) backend.Window {
	h.newWindowURLs = append(h.newWindowURLs, req.URL)
	return nil
}
func (h *extraMyGoWinHandler) DownloadStarted(string, string) string { return h.downloadPath }
func (h *extraMyGoWinHandler) DownloadFinished(u, path string, err error) {
	h.downloadEnded = append(h.downloadEnded, u+"|"+path+"|"+func() string {
		if err != nil {
			return err.Error()
		}
		return ""
	}())
}
func (h *extraMyGoWinHandler) PermissionRequested([]string, string) bool { return h.permGranted }
func (h *extraMyGoWinHandler) AuthRequested(backend.AuthRequest) backend.AuthResponse {
	return h.authResp
}
func (h *extraMyGoWinHandler) CertificateError(backend.CertificateError) bool { return h.sslAllow }
func (h *extraMyGoWinHandler) HandlesCertificateErrors() bool                 { return true }
func (h *extraMyGoWinHandler) AudibleChanged(on bool)                         { h.audioChanges = append(h.audioChanges, on) }
func (h *extraMyGoWinHandler) LoadFailed(u string, _ int, d string) {
	h.loadFailed = append(h.loadFailed, u+":"+d)
}
func (h *extraMyGoWinHandler) RenderProcessGone(r string) { h.gone = append(h.gone, r) }

func TestReplaceFileAndClipboardWatchChanges(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "target.txt")
	src := filepath.Join(dir, "next.txt")
	if err := os.WriteFile(dst, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new-content"), 0600); err != nil {
		t.Fatal(err)
	}
	p := newExtraMyGoPlatform()
	a := &Adapter{session: host.New(p)}
	if err := a.ReplaceFile(dst, src); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "new-content" {
		t.Fatalf("dst=%q err=%v", got, err)
	}

	changes := 0
	stop, err := a.Clipboard().WatchChanges(func() { changes++ })
	if err != nil {
		t.Fatal(err)
	}
	p.clipboardWatch()
	if changes != 0 {
		t.Fatal("expected posted clipboard notification")
	}
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("changes=%d want 1", changes)
	}
	stop()
	if p.clipboardWatch != nil {
		t.Fatal("expected WatchClipboard(nil) on stop")
	}
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("changes after stop=%d want 1", changes)
	}
}

func TestMyGoExtraSystemDetailsShellPowerNetworkNowPlaying(t *testing.T) {
	p := newExtraMyGoPlatform()
	h := &extraMyGoAppHandler{}
	a := &Adapter{session: host.New(p), handler: h}

	if err := a.Shell().TrashItem("/tmp/doc.txt"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.trashed, []string{"/tmp/doc.txt"}) {
		t.Fatal(p.trashed)
	}
	if icon, err := a.Shell().FileIcon("/tmp/doc.txt", 32); err != nil || !bytes.Equal(icon, []byte{32}) {
		t.Fatalf("FileIcon=%v err=%v", icon, err)
	}
	if icon, err := a.Shell().TypeIcon(".pdf", 24); err != nil || !bytes.Equal(icon, []byte{24}) {
		t.Fatalf("TypeIcon=%v err=%v", icon, err)
	}

	app := a.App()
	if langs := app.PreferredLanguages(); !reflect.DeepEqual(langs, []string{"zh-CN"}) {
		t.Fatal(langs)
	}
	if reg := app.Region(); reg.Locale != "zh-CN" || reg.FirstWeekday != 1 || reg.HourCycle != 24 {
		t.Fatal(reg)
	}
	if p.localeCalls != 1 {
		t.Fatalf("localeCalls=%d want 1 (cached across PreferredLanguages and Region)", p.localeCalls)
	}
	if !app.SaveLocale("en-US") || p.savedLocale != "en-US" {
		t.Fatal(p.savedLocale)
	}
	if tag, ok := app.SavedLocale(); !ok || tag != "zh-Hans" {
		t.Fatalf("SavedLocale=%q %t", tag, ok)
	}
	if p.localeCalls != 2 {
		t.Fatalf("localeCalls=%d want 2 after SaveLocale invalidation", p.localeCalls)
	}
	if pkg, ok := app.Package(); !ok || pkg.Identifier != "dev.ability.go.test" || pkg.Version != "1.2.3" {
		t.Fatal(pkg, ok)
	}
	if _, ok := app.Package(); !ok || p.pkgCalls != 1 {
		t.Fatalf("pkgCalls=%d want 1 (cached)", p.pkgCalls)
	}

	pwr := a.Power()
	pwr.Watch()
	if !pwr.OnBattery() {
		t.Fatal("expected OnBattery=true")
	}
	releaseDelay := pwr.KeepRunning("sync")
	releaseDelay()
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.canceledDelay, []int{42}) {
		t.Fatal(p.canceledDelay)
	}
	releaseAwake := pwr.KeepAwake(true, "video")
	releaseAwake()
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if len(p.Requests) < 2 || p.Requests[0].Action != services.WindowKeepAwake || !p.Requests[0].On || p.Requests[1].On {
		t.Fatal(p.Requests)
	}

	net := a.Network()
	net.Watch()
	if st := net.Status(); !st.Online || st.Metered {
		t.Fatal(st)
	}

	a.NowPlaying().Set(&backend.NowPlayingInfo{Title: "Song", Artist: "Artist", State: "playing", Duration: time.Second * 10, Position: time.Second * 2})
	if len(p.nowPlaying) != 1 || !p.nowPlaying[0].Active || p.nowPlaying[0].Title != "Song" {
		t.Fatal(p.nowPlaying)
	}
	p.sysCallbacks.StateChanged("locale")
	p.sysCallbacks.StateChanged("network")
	p.sysCallbacks.StateChanged("sleep")
	p.sysCallbacks.StateChanged("wake")
	p.sysCallbacks.MediaCommand("play", 1500)
	if h.localeChanged != 1 || len(h.netChanges) != 1 || !reflect.DeepEqual(h.powerEvents, []string{"suspend", "resume"}) {
		t.Fatalf("events=%+v", h)
	}
	if !reflect.DeepEqual(h.mediaCommands, []backend.MediaCommand{backend.MediaPlay}) || h.mediaPositions[0] != 1500*time.Millisecond {
		t.Fatalf("media=%v %v", h.mediaCommands, h.mediaPositions)
	}
	a.NowPlaying().Set(nil)
	if p.nowPlaying[1].Active {
		t.Fatal("expected NowPlaying deactivated")
	}
}

func TestMyGoWindowControlsTitleBarFlyoutActiveAndInput(t *testing.T) {
	p := newExtraMyGoPlatform()
	ah := &extraMyGoAppHandler{}
	a := &Adapter{session: host.New(p), handler: ah}
	wh := &extraMyGoWinHandler{shouldCloseResp: true}
	opts := defaultWindowOptions()
	opts.TitleBarStyle = "hidden"
	w := &window{a: a, handler: wh, opts: opts, hasShadow: true}
	a.windows = []*window{w}
	w.surface = host.Surface{WindowID: 0, Generation: 1, Width: 800, Height: 600, Scale: 2}

	w.SetContentProtection(true)
	w.SetHasShadow(false)
	w.SetVibrancy("sidebar")
	w.SetInputRegion([]backend.Rect{{X: 1, Y: 2, Width: 30, Height: 40}})
	w.SetInputRegion(nil)
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.privacyCalls, []bool{true}) || w.HasShadow() || w.ShowsMaterial() || len(p.blurRadii) != 1 || p.blurRadii[0] <= 0 {
		t.Fatalf("privacy=%v shadow=%t mat=%t blur=%v", p.privacyCalls, w.HasShadow(), w.ShowsMaterial(), p.blurRadii)
	}
	w.opts.Transparent = true
	w.SetVibrancy("acrylic")
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if !w.ShowsMaterial() {
		t.Fatalf("transparent vibrancy window did not report ShowsMaterial")
	}
	if !reflect.DeepEqual(p.inputResets, []bool{false, true}) || len(p.inputRegions[0]) != 1 {
		t.Fatalf("input regions=%v resets=%v", p.inputRegions, p.inputResets)
	}
	tb := w.TitleBar()
	if tb.Height != 40 || tb.Right != 120 || tb.Bottom != 40 {
		t.Fatalf("TitleBar=%+v", tb)
	}
	// Cached until surface/fullscreen invalidation; sub-windows return zero insets.
	p.titleBtnRect = services.Bounds{X: 99, Y: 99, Width: 99, Height: 99}
	if cached := w.TitleBar(); cached != tb {
		t.Fatalf("TitleBar not cached: got %+v want %+v", cached, tb)
	}
	subTB := (&window{a: a, id: 2, opts: opts}).TitleBar()
	if subTB != (backend.TitleBar{}) {
		t.Fatalf("sub-window TitleBar=%+v, want zero", subTB)
	}
	start, end := a.WindowButtons()
	if len(start) != 0 || !reflect.DeepEqual(end, []string{"minimize", "maximize", "close"}) {
		t.Fatal(start, end)
	}

	// Active/resign tracking and focusable flyout auto-close.
	if err := a.Event(a.session, host.Event{Kind: host.FocusChanged, Focused: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.Event(a.session, host.Event{Kind: host.Background}); err != nil {
		t.Fatal(err)
	}
	if ah.becameActive != 1 || ah.resignedActive != 1 {
		t.Fatalf("active=%d resign=%d", ah.becameActive, ah.resignedActive)
	}

	fly := &window{a: a, id: 7, handler: wh, opts: defaultWindowOptions(), flyout: &backend.Flyout{Anchor: backend.Rect{X: 100, Y: 100, Width: 20, Height: 20}, Focusable: true}}
	a.windows = append(a.windows, fly)
	fly.PlaceFlyout(*fly.flyout, backend.Size{Width: 160, Height: 90})
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if len(p.placements) == 0 {
		t.Fatal("expected PlaceFlyout to position subwindow")
	}
	if err := a.Event(a.session, host.Event{WindowID: 7, Kind: host.FocusChanged, Focused: false}); err != nil {
		t.Fatal(err)
	}
	if !fly.closed {
		t.Fatal("expected focus loss to close focusable flyout")
	}

	// ClickCounter, PointerTouch/Cancel, RawKeyPressed/Released.
	now := time.Unix(100, 0)
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Time: now, Pointer: host.Pointer{Action: host.PointerDown, X: 10, Y: 10, Button: 1, Touch: true}})
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Time: now.Add(100 * time.Millisecond), Pointer: host.Pointer{Action: host.PointerDown, X: 11, Y: 11, Button: 1, Touch: true}})
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Pointer: host.Pointer{Action: host.PointerCancel, X: 11, Y: 11, Button: 1, Touch: true}})
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2074, Down: true}})
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2074, Down: false}})
	sawDouble, sawCancel, sawRawPress, sawRawRelease := false, false, false, false
	for _, ev := range wh.surfaceEvents {
		if ev.Kind == backend.PointerDown && ev.Pointer == backend.PointerTouch && ev.Clicks == 2 {
			sawDouble = true
		}
		if ev.Kind == backend.PointerCancel {
			sawCancel = true
		}
		if ev.Kind == backend.RawKeyPressed && ev.Code == backend.CodeCapsLock {
			sawRawPress = true
		}
		if ev.Kind == backend.RawKeyReleased && ev.Code == backend.CodeCapsLock {
			sawRawRelease = true
		}
	}
	if !sawDouble || !sawCancel || !sawRawPress || !sawRawRelease {
		t.Fatalf("double=%t cancel=%t rawPress=%t rawRelease=%t events=%+v", sawDouble, sawCancel, sawRawPress, sawRawRelease, wh.surfaceEvents)
	}
}

func TestMyGoWebViewDataStoreAndExtendedCallbacks(t *testing.T) {
	p := newExtraMyGoPlatform()
	a := &Adapter{session: host.New(p)}
	wh := &extraMyGoWinHandler{willNavigate: true, downloadPath: "/tmp/file.bin", permGranted: true, authResp: backend.AuthResponse{Username: "u", Password: "p"}, sslAllow: true}
	w := &window{a: a, handler: wh, opts: defaultWindowOptions()}
	a.windows = []*window{w}

	ctrl := a.App()
	if _, err := ctrl.NewDataStore(backend.DataStoreOptions{Ephemeral: false}); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	ds, err := ctrl.NewDataStore(backend.DataStoreOptions{Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.NewDataStore(backend.DataStoreOptions{Ephemeral: true}); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal("expected single ephemeral store guard")
	}

	opts := defaultWindowOptions()
	opts.DataStore = ds
	v, err := w.createWebView(&opts, wh, true)
	if err != nil {
		t.Fatal(err)
	}
	scripts, err := v.scripts(nil)
	if err != nil || len(scripts) != 1 {
		t.Fatalf("scripts=%v err=%v", scripts, err)
	}
	v.SetUserScripts([]backend.UserScript{{Source: "console.log(1)"}})
	if len(p.docOptScripts) != 2 {
		t.Fatalf("SetUserScripts=%v", p.docOptScripts)
	}
	var gotCleared error
	ctrl.ClearBrowsingData(ds, backend.SiteDataCookies|backend.SiteDataLocalStorage|backend.SiteDataIndexedDB, func(err error) { gotCleared = err })
	if gotCleared != nil || p.ephCookies.cleared < 2 || p.clearedEphStorage < 2 {
		t.Fatalf("clear=%v cookies=%d storage=%d", gotCleared, p.ephCookies.cleared, p.clearedEphStorage)
	}

	var asyncGot string
	v.CallAsyncFunction("return 1", func(res string, err error) { asyncGot = res })
	if asyncGot != `"ok"` || len(p.asyncScripts) != 1 || p.asyncScripts[0] != "return 1" {
		t.Fatalf("async=%q scripts=%v", asyncGot, p.asyncScripts)
	}
	v.Reload(true)
	if len(p.reloadNoCache) != 1 {
		t.Fatal(p.reloadNoCache)
	}
	p.serializedState = []byte("state-1")
	if got := v.SessionState(); !bytes.Equal(got, []byte("state-1")) || !v.RestoreSessionState([]byte("state-2")) || !bytes.Equal(p.restoredState, []byte("state-2")) {
		t.Fatal("session state mismatch")
	}
	v.SetAudioMuted(true)
	if !v.IsAudioMuted() {
		t.Fatal("expected IsAudioMuted=true")
	}

	cb := p.WebCallbacks[v.id]
	cb.AudioState(true)
	cb.Drop(1, 2, []string{"/tmp/a.txt"})
	cb.NewWindowFull("https://example.com", false, true)
	cb.DownloadStartFull("https://example.com/a", "/tmp/a", "a.bin", "dl1")
	cb.DownloadEnd("https://example.com/a", "/tmp/file.bin", true)
	cb.PermissionRequest("perm1", "https://example.com", []string{"GEOLOCATION"})
	cb.HTTPAuthRequest("auth1", "example.com", "Realm")
	cb.SSLError(services.WebViewSSLError{RequestID: "ssl1", URL: "https://example.com"})
	cb.LoadError("https://example.com", -2, "failed")
	cb.RenderExited("crashed", 1)
	cb.KeyEvent(services.WebViewKeyEvent{Kind: "tab-out", KeyCode: 2049, Shift: true})
	cb.KeyEvent(services.WebViewKeyEvent{Kind: "key", Key: "a", Code: "KeyA"})
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if !v.IsAudible() || !reflect.DeepEqual(v.DroppedFiles(), []string{"/tmp/a.txt"}) || len(wh.newWindowURLs) != 1 || len(p.resolvedDownload) != 1 || len(p.resolvedPerm) != 1 || len(p.resolvedAuth) != 1 || len(p.resolvedSSL) != 1 || len(p.focusSurfaces) != 1 {
		t.Fatalf("callbacks audible=%t dropped=%v newWin=%v dl=%v perm=%v auth=%v ssl=%v focus=%v", v.IsAudible(), v.DroppedFiles(), wh.newWindowURLs, p.resolvedDownload, p.resolvedPerm, p.resolvedAuth, p.resolvedSSL, p.focusSurfaces)
	}
	ds.Close()
}

type fileDialogPlatform struct {
	*extraMyGoPlatform
	files   []string
	dialogs []services.FileDialog
}

func (p *fileDialogPlatform) ChooseFiles(d services.FileDialog) ([]string, error) {
	p.dialogs = append(p.dialogs, d)
	return append([]string(nil), p.files...), p.Err
}

func TestFileDialogSuffixFiltersAndParentWindow(t *testing.T) {
	got := filters([]backend.FileFilter{
		{Name: "Zip Archive", Extensions: []string{"zip", ".tar", "*.gz"}},
		{Name: "All", Extensions: []string{"*"}},
	})
	want := []services.FileFilter{
		{Name: "Zip Archive", Pattern: ".zip;.tar;.gz"},
		{Name: "All", Pattern: "*"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filters=%+v want %+v", got, want)
	}
	p := &fileDialogPlatform{extraMyGoPlatform: newExtraMyGoPlatform(), files: []string{"/tmp/demo.zip"}}
	a := &Adapter{session: host.New(p)}
	mainWin := &window{a: a, id: 0}
	subWin := &window{a: a, id: 7, focused: true}
	a.windows = []*window{mainWin, subWin}
	a.Dialogs().ShowOpenDialog(nil, &backend.OpenDialogOptions{
		Filters: []backend.FileFilter{{Name: "Zip", Extensions: []string{"zip"}}},
	}, func(paths []string, err error) {
		if err != nil || !reflect.DeepEqual(paths, []string{"/tmp/demo.zip"}) {
			t.Fatalf("paths=%v err=%v", paths, err)
		}
	})
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
	if len(p.dialogs) != 1 {
		t.Fatalf("dialogs=%d want 1", len(p.dialogs))
	}
	gotDialog := p.dialogs[0]
	if !gotDialog.HasParentWindow || gotDialog.ParentWindowID != 7 {
		t.Fatalf("expected focused sub-window parent 7, got %+v", gotDialog)
	}
	if len(gotDialog.Filters) != 1 || gotDialog.Filters[0].Pattern != ".zip" {
		t.Fatalf("filters=%+v want .zip", gotDialog.Filters)
	}
}
