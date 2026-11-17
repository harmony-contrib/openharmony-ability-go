package viva

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type extraVivaPlatform struct {
	*testsupport.Platform
	displays     []services.Display
	geometry     services.WindowGeometry
	placed       []services.WindowGeometry
	subConfigs   []services.SubWindowConfig
	destroyedIDs []int
	nextSub      int
	localeInfo   services.LocaleRegionInfo
	iconBytes    []byte
	iconPaths    []string
	titleRect    services.Bounds
	blurRadii    []float64
}

func newExtraVivaPlatform() *extraVivaPlatform {
	return &extraVivaPlatform{
		Platform: testsupport.New(),
		displays: []services.Display{{
			ID: 1, Width: 2560, Height: 1600, Scale: 2, Primary: true,
			WorkArea: services.Bounds{X: 0, Y: 0, Width: 2560, Height: 1520},
		}},
		geometry: services.WindowGeometry{
			DisplayID:     1,
			Bounds:        services.Bounds{X: 20, Y: 20, Width: 420, Height: 340},
			ContentBounds: services.Bounds{X: 20, Y: 60, Width: 420, Height: 300},
		},
		localeInfo: services.LocaleRegionInfo{Locale: "ja-JP", PreferredLanguage: "ja"},
		titleRect:  services.Bounds{X: 12, Y: 8, Width: 88, Height: 28},
		iconBytes:  []byte{0x89, 'P', 'N', 'G'},
	}
}

func (p *extraVivaPlatform) Displays() ([]services.Display, error) { return p.displays, p.Err }
func (p *extraVivaPlatform) WindowGeometry(int) (services.WindowGeometry, error) {
	return p.geometry, p.Err
}
func (p *extraVivaPlatform) SetWindowBoundsOnDisplay(_ int, id int64, r services.Bounds) error {
	p.placed = append(p.placed, services.WindowGeometry{DisplayID: id, Bounds: r})
	return p.Err
}
func (p *extraVivaPlatform) CreateSubWindow(cfg services.SubWindowConfig) (int, error) {
	p.subConfigs = append(p.subConfigs, cfg)
	p.nextSub++
	return 6 + p.nextSub, p.Err
}
func (p *extraVivaPlatform) DestroySubWindow(id int) error {
	p.destroyedIDs = append(p.destroyedIDs, id)
	return nil
}
func (*extraVivaPlatform) WindowStateFor(int, bool) (bool, error)    { return false, nil }
func (*extraVivaPlatform) SubWindowSurface(int) (host.Surface, bool) { return host.Surface{}, false }

func (p *extraVivaPlatform) PreferredLanguages() ([]string, error) { return []string{"en-US"}, p.Err }
func (p *extraVivaPlatform) LocaleRegion() (services.LocaleRegionInfo, error) {
	return p.localeInfo, p.Err
}
func (p *extraVivaPlatform) SetAppPreferredLanguage(string) (bool, error) { return false, nil }
func (p *extraVivaPlatform) PackageInfo() (services.PackageMetadata, error) {
	return services.PackageMetadata{}, nil
}
func (p *extraVivaPlatform) NetworkStatus() (services.NetworkStatusInfo, error) {
	return services.NetworkStatusInfo{}, nil
}
func (p *extraVivaPlatform) PowerStatus() (services.PowerStatusInfo, error) {
	return services.PowerStatusInfo{}, nil
}
func (p *extraVivaPlatform) RequestSuspendDelay(string) (int, error)     { return 0, nil }
func (p *extraVivaPlatform) CancelSuspendDelay(int) error                { return nil }
func (p *extraVivaPlatform) SetNowPlaying(services.NowPlayingSpec) error { return nil }
func (p *extraVivaPlatform) WatchSystemEvents(services.SystemEventCallbacks) {
}

func (p *extraVivaPlatform) TrashItem(path string) (string, error) { return "", nil }
func (p *extraVivaPlatform) FileIcon(path, ext string, sizePx int) ([]byte, error) {
	p.iconPaths = append(p.iconPaths, path)
	return append([]byte(nil), p.iconBytes...), p.Err
}

func (p *extraVivaPlatform) SetWindowPrivacyMode(int, bool) error     { return nil }
func (p *extraVivaPlatform) SetWindowShadow(int, bool, float64) error { return nil }
func (p *extraVivaPlatform) WindowTitleButtonRect(int) (services.Bounds, error) {
	return p.titleRect, p.Err
}
func (p *extraVivaPlatform) SetWindowInputRegion(int, []services.Bounds, bool) error { return nil }
func (p *extraVivaPlatform) SetWindowBlur(_ int, radius float64) error {
	p.blurRadii = append(p.blurRadii, radius)
	return p.Err
}

func (p *extraVivaPlatform) RefreshRate() float64 { return 60 }

func TestVivaCapabilitiesFileIconLanguagesInsetsAndWindowOps(t *testing.T) {
	p := newExtraVivaPlatform()
	a := &Adapter{session: host.New(p), visible: true, config: &app.BackendConfig{WindowMode: app.BackendWindowCustomTitlebar}}
	caps := a.Services().Capabilities()
	for _, c := range []app.Capability{app.CapabilityPageVisibility, app.CapabilityFileDrop} {
		if !caps.Has(c) {
			t.Fatalf("missing capability %v", c)
		}
	}
	s := a.Services()
	icon, err := s.FileIcon("/tmp/a.txt", 32)
	if err != nil || !bytes.Equal(icon, p.iconBytes) || !reflect.DeepEqual(p.iconPaths, []string{"/tmp/a.txt"}) {
		t.Fatalf("FileIcon=%v err=%v", icon, err)
	}
	if langs := s.PreferredLanguages(); !reflect.DeepEqual(langs, []string{"ja-JP", "ja", "en-US"}) {
		t.Fatalf("PreferredLanguages=%v", langs)
	}
	leading, trailing := s.TitlebarInsets()
	if leading != 0 || trailing != 100 {
		t.Fatalf("TitlebarInsets=(%v,%v) want (0,100)", leading, trailing)
	}

	w := window{a}
	if err := w.SetAlwaysOnTop(true); err != nil {
		t.Fatal(err)
	}
	w.MoveTo(gfx.Point{X: 100, Y: 120})
	if err := w.SetSize(500, 360); err != nil {
		t.Fatal(err)
	}
	pump(t, a)
	if len(p.Requests) == 0 || p.Requests[0].Action != services.WindowTopmost || !p.Requests[0].On {
		t.Fatal(p.Requests)
	}
	if len(p.placed) != 2 {
		t.Fatalf("expected MoveTo and SetSize placements, got %d", len(p.placed))
	}

	// Non-desktop fallback
	simple := testsupport.New()
	sa := &Adapter{session: host.New(simple), visible: true, config: &app.BackendConfig{}}
	sw := window{sa}
	sw.MoveTo(gfx.Point{X: 50, Y: 60})
	if err := sw.SetSize(300, 200); err != nil {
		t.Fatal(err)
	}
	pump(t, sa)
	if len(simple.Requests) != 2 || simple.Requests[0].Action != services.WindowMove || simple.Requests[1].Action != services.WindowResize {
		t.Fatal(simple.Requests)
	}
}

func TestVivaHandlersMenuBarPanelPreviewAndBackdrop(t *testing.T) {
	p := newExtraVivaPlatform()
	a := &Adapter{session: host.New(p), device: new(multiDevice), text: newTextEngine(offscreenFont{}), visible: true}
	a.SupportsDragPreview()

	var files, urls []string
	p.Initial = "file:///tmp/boot%20file.txt"
	a.SetOpenURLHandler(func(u string) { urls = append(urls, u) })
	p.URLWatch("https://example.com")
	p.URLWatch("/tmp/direct.txt")
	pump(t, a)
	if len(urls) != 1 || urls[0] != "https://example.com" {
		t.Fatalf("urls=%v", urls)
	}
	a.SetOpenFileHandler(func(f string) { files = append(files, f) })
	pump(t, a)
	if !reflect.DeepEqual(files, []string{"/tmp/boot file.txt", "/tmp/direct.txt"}) {
		t.Fatalf("files=%v", files)
	}

	quitCalled, reopenCalled, selected := 0, 0, 0
	a.SetQuitRequestHandler(func() { quitCalled++ })
	a.SetReopenHandler(func() { reopenCalled++ })
	a.config = &app.BackendConfig{}
	// First Foreground is startup; reopen only fires on subsequent Background -> Foreground.
	_ = a.Event(a.session, host.Event{Kind: host.Foreground})
	_ = a.Event(a.session, host.Event{Kind: host.Background})
	_ = a.Event(a.session, host.Event{Kind: host.Foreground})
	_ = a.Event(a.session, host.Event{Kind: host.CloseRequested})
	if reopenCalled != 1 || quitCalled != 1 {
		t.Fatalf("reopen=%d quit=%d", reopenCalled, quitCalled)
	}

	err := a.SetMenuBar([]app.BackendMenuBarMenu{{
		Title: "File",
		Items: []app.BackendMenuBarItem{{
			Title: "Save", Key: "s", Modifiers: (1 << 20) | (1 << 17), OnSelect: func() { selected++ },
		}},
	}})
	if err != nil || !p.MenuVisible || len(p.Menubar) != 1 || p.Menubar[0].Children[0].Shortcut != "Shift+Super+S" {
		t.Fatalf("menubar err=%v visible=%t menu=%+v", err, p.MenuVisible, p.Menubar)
	}
	p.MenuClick(p.Menubar[0].Children[0].ID)
	pump(t, a)
	if selected != 1 {
		t.Fatal("menubar click did not fire")
	}
	noMenu := &Adapter{session: host.New(&testsupport.Base{})}
	if err := noMenu.SetMenuBar(nil); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}

	// Panel positioning, status click PanelDismissed, Preview mode.
	var clicks []app.BackendStatusClick
	si, err := a.AddStatusItem(app.BackendStatusItemConfig{
		Icon:    app.BackendStatusIcon{Size: 1, RGBA: []byte{1, 2, 3, 255}},
		OnClick: func(c app.BackendStatusClick) { clicks = append(clicks, c) },
	})
	if err != nil {
		t.Fatal(err)
	}
	surf := host.Surface{WindowID: 0, Generation: 1, Width: 2560, Height: 1600, Scale: 2}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Dispatch(host.Event{Kind: host.SurfaceCreated, Surface: surf}); err != nil {
		t.Fatal(err)
	}
	panelClosed := 0
	panelCfg := app.BackendConfig{
		WindowMode: app.BackendWindowPanel, Width: 200, Height: 120,
		HasAnchor: true,
		OnClosed:  func() { panelClosed++ },
	}
	panelCfg.Anchor.X, panelCfg.Anchor.Y, panelCfg.Anchor.Width, panelCfg.Anchor.Height = 1100, 0, 30, 24
	_, err = a.OpenWindow(panelCfg)
	if err != nil || len(p.subConfigs) != 1 || p.subConfigs[0].Decorations || !p.subConfigs[0].Transparent {
		t.Fatalf("panel cfg err=%v cfg=%+v", err, p.subConfigs)
	}
	_ = a.Event(a.session, host.Event{WindowID: 7, Kind: host.FocusChanged, Focused: false})
	p.StatusClick(si.(*statusItem).id)
	pump(t, a)
	if panelClosed != 1 || len(clicks) != 1 || !clicks[0].PanelDismissed {
		t.Fatalf("panelClosed=%d clicks=%+v", panelClosed, clicks)
	}

	_, err = a.OpenWindow(app.BackendConfig{WindowMode: app.BackendWindowPreview, Width: 120, Height: 60})
	if err != nil || len(p.subConfigs) != 2 || p.subConfigs[1].Focus {
		t.Fatalf("preview err=%v cfg=%+v", err, p.subConfigs)
	}

	// Backdrop & OnVisibility & OnActivate
	var vis, bd []bool
	activated := 0
	a.config = &app.BackendConfig{
		OnVisibility:     func(v bool) { vis = append(vis, v) },
		OnActivate:       func() { activated++ },
		WindowBackdrop:   func() app.BackendBackdropStyle { return app.BackendBackdropStyle{Kind: app.BackendBackdropAcrylic} },
		OnBackdropChange: func(on bool) { bd = append(bd, on) },
	}
	a.syncBackdrop()
	_ = a.Event(a.session, host.Event{Kind: host.SurfaceCreated, Surface: surf})
	_ = a.Event(a.session, host.Event{Kind: host.FocusChanged, Focused: true})
	_ = a.Event(a.session, host.Event{Kind: host.Background})
	if activated != 1 || !reflect.DeepEqual(vis, []bool{true, false}) || !reflect.DeepEqual(bd, []bool{true}) {
		t.Fatalf("activated=%d vis=%v bd=%v blur=%v", activated, vis, bd, p.blurRadii)
	}
}

func TestVivaPointerPressMoveOnDragCancelAndInputModes(t *testing.T) {
	a, p := serviceAdapter()
	var ptrs []app.BackendPointerEvent
	var keys []app.BackendKeyEvent
	ti := &app.BackendTextInput{NavigationKeys: true}
	a.config = &app.BackendConfig{
		PressAt: func(x, y float32) app.BackendPressKind {
			return app.BackendPressMoveOnDrag
		},
		OnPointer: func(e app.BackendPointerEvent) (app.BackendFrame, error) {
			ptrs = append(ptrs, e)
			return app.BackendFrame{}, nil
		},
		OnKey: func(e app.BackendKeyEvent) (app.BackendFrame, error) {
			keys = append(keys, e)
			return app.BackendFrame{}, nil
		},
		ModifierTaps: true,
		TextInput:    ti,
	}
	a.input = ti

	t0 := time.Unix(200, 0)
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Time: t0, Pointer: host.Pointer{Action: host.PointerDown, X: 10, Y: 10, ScreenX: 110, ScreenY: 210, Button: 1}})
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Time: t0.Add(100 * time.Millisecond), Pointer: host.Pointer{Action: host.PointerDown, X: 11, Y: 10, ScreenX: 111, ScreenY: 210, Button: 1}})
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Pointer: host.Pointer{Action: host.PointerMove, X: 30, Y: 10, ScreenX: 130, ScreenY: 210, Button: 1}})
	pump(t, a)
	if len(ptrs) != 3 || ptrs[1].ClickCount != 2 || ptrs[1].ScreenX != 111 || ptrs[2].Kind != app.BackendPointerCancel {
		t.Fatalf("ptrs=%+v", ptrs)
	}
	if len(p.Requests) == 0 || p.Requests[len(p.Requests)-1].Action != services.WindowStartDrag {
		t.Fatal(p.Requests)
	}

	// NavigationKeys, Placed (Meta+Left vs plain Left), AltSendsEscape, KeyReleases, ModifierTaps
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2012, Down: true}}) // Up with NavigationKeys
	ti.NavigationKeys = false
	ti.Placed = true
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2081, Down: true}})                           // Home with Placed
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Modifiers: host.ModSuper, Key: host.Key{Code: 2014, Down: true}}) // Cmd+Left with Placed
	ti.Placed = false
	ti.Terminal, ti.AltSendsEscape, ti.KeyReleases = true, true, true
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Modifiers: host.ModAlt, Key: host.Key{Code: 2017, Rune: 'å', Down: true}})
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2017, Rune: 'a', Down: false}})
	_ = a.Event(a.session, host.Event{Kind: host.KeyInput, Key: host.Key{Code: 2047, Down: true}}) // Shift modifier tap
	if len(keys) != 6 {
		t.Fatalf("keys len=%d got %+v", len(keys), keys)
	}
	if keys[0].Key != gfx.KeyUp || keys[1].Key != gfx.KeyHome || keys[2].Key != gfx.KeyLeft {
		t.Fatalf("nav/placed=%+v", keys[:3])
	}
	if keys[3].Text != "a" || keys[4].Release != true || keys[4].Typed != "" || keys[5].Key != gfx.KeyShiftLeft {
		t.Fatalf("term/mod=%+v", keys[3:])
	}
}
