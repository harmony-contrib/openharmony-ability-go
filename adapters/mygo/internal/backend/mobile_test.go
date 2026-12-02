//go:build mygo_host && !js

package mygo

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type surfaceEventRecorder struct {
	windowEvents
	recorded []backend.SurfaceEvent
	takeKey  map[backend.Key]bool
}

func (r *surfaceEventRecorder) SurfaceEvent(ev backend.SurfaceEvent) bool {
	r.recorded = append(r.recorded, ev)
	if ev.Kind == backend.KeyPressed && r.takeKey != nil {
		return r.takeKey[ev.Key]
	}
	return false
}

type quitAppEvents struct {
	appEvents
	quitRequested int
}

func (q *quitAppEvents) QuitRequested() bool {
	q.quitRequested++
	return true
}

func TestAll31CursorsMapped(t *testing.T) {
	a, p, _ := adapterServices()
	wh := &windowEvents{}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Cursors", Surface: true}, wh)
	if err != nil {
		t.Fatal(err)
	}
	w := win.(*window)
	drain(t, a)

	// Verify all 8 newly added system cursors send explicit non-zero OHOS pointer style IDs.
	newlyMapped := map[backend.Cursor]int{
		backend.CursorProgress:  43,
		backend.CursorWait:      42,
		backend.CursorHelp:      20,
		backend.CursorCell:      40,
		backend.CursorZoomIn:    27,
		backend.CursorZoomOut:   28,
		backend.CursorAllScroll: 38,
		backend.CursorNoDrop:    15,
	}
	for c, wantID := range newlyMapped {
		p.Requests = nil
		w.SetCursor(c)
		drain(t, a)
		var got int
		var found bool
		for _, req := range p.Requests {
			if req.Action == services.WindowCursor {
				got = req.A
				found = true
			}
		}
		if !found || got != wantID {
			t.Fatalf("cursor %v: found=%v got=%d want=%d", c, found, got, wantID)
		}
	}

	// Verify custom image cursors and CursorNone also succeed without error.
	for _, c := range []backend.Cursor{backend.CursorAlias, backend.CursorContextMenu, backend.CursorNone, backend.CursorDefault} {
		w.SetCursor(c)
		drain(t, a)
		if a.serviceError != nil {
			t.Fatalf("cursor %v failed: %v", c, a.serviceError)
		}
	}
}

func TestDeviceInfoFormFactor(t *testing.T) {
	a, p, _ := adapterServices()
	p.DeviceKind = "2in1"
	if got := a.DeviceType(); got != "2in1" {
		t.Fatalf("DeviceType = %q, want 2in1", got)
	}
	if !a.IsDesktop() {
		t.Fatal("IsDesktop() = false for 2in1")
	}
	p.DeviceKind = "phone"
	if got := a.DeviceType(); got != "phone" {
		t.Fatalf("DeviceType = %q, want phone", got)
	}
	if a.IsDesktop() {
		t.Fatal("IsDesktop() = true for phone")
	}
}

func TestWebViewPrintCreatesTempPDFAndCleansUpOnError(t *testing.T) {
	a, p, _ := adapterServices()
	wh := &windowEvents{}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Web"}, wh)
	if err != nil {
		t.Fatal(err)
	}

	win.Print()
	var pdfPath string
	for _, c := range p.Calls {
		if c.Name == "print" {
			pdfPath = c.Text
		}
	}
	if pdfPath == "" {
		t.Fatalf("expected print call with temp pdf path, calls=%+v", p.Calls)
	}
	if _, err := os.Stat(pdfPath); err != nil {
		t.Fatalf("expected temp pdf %q to remain for ArkTS spooler: %v", pdfPath, err)
	}
	_ = os.Remove(pdfPath)

	// On print failure, Print must clean up the temporary PDF.
	errPlat := &printFailPlatform{Platform: testsupport.New()}
	a2 := &Adapter{session: host.New(errPlat), handler: &appEvents{}}
	win2, err := a2.NewWindow(&backend.WindowOptions{Title: "Web2"}, wh)
	if err != nil {
		t.Fatal(err)
	}
	win2.Print()
	if errPlat.printedPath == "" {
		t.Fatal("expected print attempt")
	}
	if _, err := os.Stat(errPlat.printedPath); !os.IsNotExist(err) {
		t.Fatalf("expected temp pdf %q to be removed on print failure, stat err=%v", errPlat.printedPath, err)
	}
}

type printFailPlatform struct {
	*testsupport.Platform
	printedPath string
}

func (p *printFailPlatform) WebViewPrint(id, pdfPath string) error {
	p.printedPath = pdfPath
	return errors.New("print failed")
}

func TestInsetSurfaceAndInsetsChanged(t *testing.T) {
	a, p, _ := adapterServices()
	p.DeviceKind = "phone"
	p.WindowInsets[0] = host.Insets{Top: 32, Bottom: 24}

	rec := &surfaceEventRecorder{}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Mobile", Surface: true}, rec)
	if err != nil {
		t.Fatal(err)
	}
	is, ok := win.Surface().(backend.InsetSurface)
	if !ok {
		t.Fatal("surface does not implement backend.InsetSurface")
	}
	if got, want := is.Insets(), (backend.Insets{Top: 32, Bottom: 24}); got != want {
		t.Fatalf("initial Insets = %+v, want %+v", got, want)
	}

	// Simulate keyboard appearing via InsetsChanged.
	if err := a.Event(a.session, host.Event{
		WindowID: 0,
		Kind:     host.InsetsChanged,
		Insets:   host.Insets{Top: 32, Left: 0, Bottom: 320, Right: 0},
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := is.Insets(), (backend.Insets{Top: 32, Bottom: 320}); got != want {
		t.Fatalf("updated Insets = %+v, want %+v", got, want)
	}
	w := win.(*window)
	if !w.requested.Load() {
		t.Fatal("expected RequestFrame after InsetsChanged")
	}
}

func TestTouchSurfaceBackPressAndEditMenu(t *testing.T) {
	p := testsupport.New()
	p.DeviceKind = "phone"
	qh := &quitAppEvents{}
	a := &Adapter{session: host.New(p), handler: qh}

	rec := &surfaceEventRecorder{takeKey: map[backend.Key]bool{backend.KeyBack: true}}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Touch", Surface: true}, rec)
	if err != nil {
		t.Fatal(err)
	}
	ts, ok := win.Surface().(backend.TouchSurface)
	if !ok {
		t.Fatal("surface does not implement backend.TouchSurface")
	}

	// Initial non-desktop sync should leave back interception disabled.
	if p.BackAvailable {
		t.Fatal("expected BackAvailable=false initially on phone")
	}
	ts.SetBackAvailable(true)
	if !p.BackAvailable {
		t.Fatal("expected BackAvailable=true after SetBackAvailable(true)")
	}

	// BackPressed tries KeyEscape first, then KeyBack (taken by recorder).
	if err := a.Event(a.session, host.Event{WindowID: 0, Kind: host.BackPressed}); err != nil {
		t.Fatal(err)
	}
	var keys []backend.Key
	for _, ev := range rec.recorded {
		if ev.Kind == backend.KeyPressed {
			keys = append(keys, ev.Key)
		}
	}
	if len(keys) != 2 || keys[0] != backend.KeyEscape || keys[1] != backend.KeyBack {
		t.Fatalf("expected [KeyEscape, KeyBack] presses, got %v", keys)
	}
	if qh.quitRequested != 0 {
		t.Fatalf("QuitRequested called %d times when KeyBack was taken", qh.quitRequested)
	}

	// When KeyEscape is taken, KeyBack must not be dispatched.
	rec.recorded = nil
	rec.takeKey = map[backend.Key]bool{backend.KeyEscape: true}
	if err := a.Event(a.session, host.Event{WindowID: 0, Kind: host.BackPressed}); err != nil {
		t.Fatal(err)
	}
	keys = nil
	for _, ev := range rec.recorded {
		if ev.Kind == backend.KeyPressed {
			keys = append(keys, ev.Key)
		}
	}
	if len(keys) != 1 || keys[0] != backend.KeyEscape {
		t.Fatalf("expected only [KeyEscape], got %v", keys)
	}

	// ShowEditMenu opens popup and delivers SurfaceCommand on click.
	rec.recorded = nil
	ts.ShowEditMenu(40, 80, []string{"cut", "copy", "paste"})
	if len(p.Popup) != 3 {
		t.Fatalf("expected 3 edit menu items, got %d", len(p.Popup))
	}
	copyID := p.Popup[1].ID
	if !strings.HasPrefix(copyID, "edit:") || !strings.HasSuffix(copyID, ":copy") {
		t.Fatalf("unexpected edit menu item ID: %q", copyID)
	}
	p.MenuClick(copyID)
	drain(t, a)
	foundCopy := false
	for _, ev := range rec.recorded {
		if ev.Kind == backend.SurfaceCommand && ev.Text == "copy" {
			foundCopy = true
		}
	}
	if !foundCopy {
		t.Fatalf("expected SurfaceCommand copy, recorded=%+v", rec.recorded)
	}

	// HideEditMenu invalidates stale menu clicks.
	rec.recorded = nil
	ts.ShowEditMenu(40, 80, []string{"paste"})
	pasteID := p.Popup[0].ID
	ts.HideEditMenu()
	p.MenuClick(pasteID)
	drain(t, a)
	for _, ev := range rec.recorded {
		if ev.Kind == backend.SurfaceCommand {
			t.Fatalf("stale edit menu click should have been ignored: %+v", ev)
		}
	}

	// Magnifier state tracking.
	ts.ShowMagnifier(100, 200)
	if !win.(*window).magnifierVisible {
		t.Fatal("expected magnifierVisible=true")
	}
	ts.HideMagnifier()
	if win.(*window).magnifierVisible {
		t.Fatal("expected magnifierVisible=false")
	}

	// When untaken and backAvailable=false, falls back to QuitRequested.
	rec.recorded = nil
	rec.takeKey = nil
	ts.SetBackAvailable(false)
	if p.BackAvailable {
		t.Fatal("expected BackAvailable=false after SetBackAvailable(false)")
	}
	if err := a.Event(a.session, host.Event{WindowID: 0, Kind: host.BackPressed}); err != nil {
		t.Fatal(err)
	}
	if qh.quitRequested != 1 {
		t.Fatalf("QuitRequested = %d, want 1", qh.quitRequested)
	}
}

var _ services.InsetsProvider = (*testsupport.Platform)(nil)
var _ services.BackController = (*testsupport.Platform)(nil)

func TestMultiWindowAccessibilityIsolation(t *testing.T) {
	a, p, _ := adapterServices()
	h0 := &surfaceEventRecorder{}
	h1 := &surfaceEventRecorder{}
	w0, err := a.NewWindow(&backend.WindowOptions{Title: "Main", Surface: true}, h0)
	if err != nil {
		t.Fatal(err)
	}
	w1, err := a.NewWindow(&backend.WindowOptions{Title: "Sub", Surface: true}, h1)
	if err != nil {
		t.Fatal(err)
	}
	win0 := w0.(*window)
	win1 := w1.(*window)

	win0.UpdateAccessibility(&backend.AccessTree{
		Nodes: []backend.AccessNode{
			{ID: 1, Parent: -1, Role: backend.RoleGroup, Label: "MainRoot"},
			{ID: 2, Parent: 0, Role: backend.RoleButton, Label: "MainBtn", Actions: backend.ActionPress},
		},
	})
	win1.UpdateAccessibility(&backend.AccessTree{
		Nodes: []backend.AccessNode{
			{ID: 10, Parent: -1, Role: backend.RoleGroup, Label: "SubRoot"},
			{ID: 20, Parent: 0, Role: backend.RoleButton, Label: "SubBtn", Actions: backend.ActionPress},
		},
	})

	if len(p.WindowAccessNodes[win0.id]) != 2 || p.WindowAccessNodes[win0.id][1].Label != "MainBtn" {
		t.Fatalf("main window tree = %+v", p.WindowAccessNodes[win0.id])
	}
	if len(p.WindowAccessNodes[win1.id]) != 2 || p.WindowAccessNodes[win1.id][1].Label != "SubBtn" {
		t.Fatalf("sub window tree = %+v", p.WindowAccessNodes[win1.id])
	}

	// Route an accessibility action specifically to sub-window 1.
	subBtnID := p.WindowAccessNodes[win1.id][1].ID
	if err := a.Event(a.session, host.Event{
		WindowID:     win1.id,
		Kind:         host.AccessibilityAction,
		AccessAction: host.AccessAction{NodeID: subBtnID, Action: int32(services.AccessClick)},
	}); err != nil {
		t.Fatal(err)
	}
	if len(h0.recorded) != 0 {
		t.Fatalf("main window unexpectedly received sub-window action: %+v", h0.recorded)
	}
	foundSub := false
	for _, ev := range h1.recorded {
		if ev.Kind == backend.AccessAction && ev.ID == 20 && ev.Action == backend.AccessPress {
			foundSub = true
		}
	}
	if !foundSub {
		t.Fatalf("expected sub-window AccessPress on ID 20, got %+v", h1.recorded)
	}

	// Closing sub-window clears only sub-window's accessibility tree.
	win1.Close()
	if len(p.WindowAccessNodes[win1.id]) != 0 {
		t.Fatalf("expected sub-window tree cleared on close, got %+v", p.WindowAccessNodes[win1.id])
	}
	if len(p.WindowAccessNodes[win0.id]) != 2 {
		t.Fatalf("expected main window tree preserved, got %+v", p.WindowAccessNodes[win0.id])
	}
}

func TestDeviceBackend(t *testing.T) {
	a, p, _ := adapterServices()
	p.DeviceKind = "phone"
	p.Battery = services.BatteryStatus{Level: 0.85, Charging: true, LowPower: false}

	win, err := a.NewWindow(&backend.WindowOptions{Title: "Dev", Surface: true}, &surfaceEventRecorder{})
	if err != nil {
		t.Fatal(err)
	}
	drain(t, a)

	// Haptic via DeviceBackend and TouchSurface.
	a.Haptic("medium")
	win.Surface().(backend.TouchSurface).Haptic("selection")
	if len(p.Haptics) != 2 || p.Haptics[0] != "medium" || p.Haptics[1] != "selection" {
		t.Fatalf("Haptics = %v", p.Haptics)
	}

	// Battery.
	bat := a.Battery()
	if bat.Level != 0.85 || !bat.Charging || bat.LowPower {
		t.Fatalf("Battery = %+v", bat)
	}
	p.BatteryErr = errors.New("unavailable")
	if got := a.Battery(); got.Level >= 0 {
		t.Fatalf("expected negative level on Battery error, got %+v", got)
	}

	// SetSystemBars and SetOrientations.
	a.SetSystemBars("light", true)
	a.SetOrientations(backend.OrientationPortrait | backend.OrientationLandscapeLeft)
	drain(t, a)
	if p.SystemBarCalls != 1 || p.SystemBarStyle != "light" || !p.SystemBarHidden {
		t.Fatalf("SystemBars calls=%d style=%q hidden=%v", p.SystemBarCalls, p.SystemBarStyle, p.SystemBarHidden)
	}
	wantMask := backend.OrientationPortrait | backend.OrientationLandscapeLeft
	if p.OrientationCalls != 1 || p.Orientations != wantMask {
		t.Fatalf("Orientations calls=%d mask=%d want=%d", p.OrientationCalls, p.Orientations, wantMask)
	}

	// Share.
	var shareErr error
	shareCalled := false
	a.Share(backend.ShareRequest{Text: "hello", URL: "https://example.com"}, func(err error) {
		shareCalled = true
		shareErr = err
	})
	drain(t, a)
	if !shareCalled || shareErr != nil || len(p.Shared) != 1 || p.Shared[0].Text != "hello" {
		t.Fatalf("Share called=%v err=%v shared=%+v", shareCalled, shareErr, p.Shared)
	}

	// SaveFile copies source file to selected path.
	tmpDir := t.TempDir()
	src := tmpDir + "/source.txt"
	dst := tmpDir + "/saved.txt"
	if err := os.WriteFile(src, []byte("mygo-ohos"), 0600); err != nil {
		t.Fatal(err)
	}
	p.ChooseFilesResult = []string{dst}
	var savedPath string
	var saveErr error
	a.SaveFile(src, "saved.txt", func(saved string, err error) {
		savedPath, saveErr = saved, err
	})
	drain(t, a)
	if saveErr != nil || savedPath != dst {
		t.Fatalf("SaveFile saved=%q err=%v", savedPath, saveErr)
	}
	copied, err := os.ReadFile(dst)
	if err != nil || string(copied) != "mygo-ohos" {
		t.Fatalf("copied=%q err=%v", string(copied), err)
	}

	// SaveFile cancel returns empty path and nil error.
	p.ChooseFilesResult = nil
	savedPath = "stale"
	a.SaveFile(src, "saved.txt", func(saved string, err error) {
		savedPath, saveErr = saved, err
	})
	drain(t, a)
	if saveErr != nil || savedPath != "" {
		t.Fatalf("cancelled SaveFile saved=%q err=%v", savedPath, saveErr)
	}

	// SetBarItems stores items on window.
	a.SetBarItems(win, []backend.BarItem{{Title: "Done", Symbol: "checkmark"}})
	if got := win.(*window).barItems; len(got) != 1 || got[0].Title != "Done" {
		t.Fatalf("barItems = %+v", got)
	}
}

type fakePluginHandler struct {
	fn func(method string, args []byte) ([]byte, error)
}

func (f fakePluginHandler) Call(method string, args []byte) ([]byte, error) {
	return f.fn(method, args)
}

type fakeCameraGLFrame struct {
	info     services.VideoGLFrameInfo
	released bool
}

func (f *fakeCameraGLFrame) Info() services.VideoGLFrameInfo { return f.info }
func (f *fakeCameraGLFrame) Release() error                  { f.released = true; return nil }

type fakeCameraNativeFrame struct {
	refs     int
	rgba     []byte
	gl       *fakeCameraGLFrame
	w, h     int
}

func (f *fakeCameraNativeFrame) Retain() services.CameraNativeFrame { f.refs++; return f }
func (f *fakeCameraNativeFrame) Release()                           { f.refs-- }
func (f *fakeCameraNativeFrame) Size() (int, int)                   { return f.w, f.h }
func (f *fakeCameraNativeFrame) CopyRGBA(dst []byte) []byte {
	return append(dst[:0], f.rgba...)
}
func (f *fakeCameraNativeFrame) ImportGL() (services.VideoGLFrame, error) {
	return f.gl, nil
}

type fakeCameraSession struct {
	wake      func()
	frame     services.CameraFrame
	hasFrame  bool
	closed    bool
	photoData []byte
	lastPhoto string
}

func (s *fakeCameraSession) SetWake(fn func()) { s.wake = fn }
func (s *fakeCameraSession) Size() (int, int)  { return 1280, 720 }
func (s *fakeCameraSession) Frame() (services.CameraFrame, bool) {
	if !s.hasFrame {
		return services.CameraFrame{}, false
	}
	f := s.frame
	if f.Native != nil {
		f.Native = f.Native.Retain()
	}
	return f, true
}
func (s *fakeCameraSession) TakePhoto(outputPath string) error {
	s.lastPhoto = outputPath
	return os.WriteFile(outputPath, s.photoData, 0600)
}
func (s *fakeCameraSession) Close() error { s.closed = true; return nil }

func TestPluginBackendAndCameraExternalTexture(t *testing.T) {
	a, p, _ := adapterServices()
	p.PluginHandlers = map[string]services.PluginHandler{
		"sensors": fakePluginHandler{fn: func(method string, args []byte) ([]byte, error) {
			if method == "fail" {
				return nil, &services.PluginError{Code: "denied", Message: "no sensor"}
			}
			return []byte(`{"ok":true}`), nil
		}},
	}

	// Custom Go-registered plugin call + PluginHost fallback + structured PluginError.
	a.RegisterPlugin("echo", fakePluginHandler{fn: func(method string, args []byte) ([]byte, error) {
		return args, nil
	}})

	var res []byte
	var callErr error
	a.PluginCall("echo", "ping", []byte(`{"v":1}`), func(r []byte, err error) {
		res, callErr = r, err
	})
	drain(t, a)
	if callErr != nil || string(res) != `{"v":1}` {
		t.Fatalf("echo call = %q err=%v", string(res), callErr)
	}

	a.PluginCall("sensors", "read", []byte(`{}`), func(r []byte, err error) {
		res, callErr = r, err
	})
	drain(t, a)
	if callErr != nil || string(res) != `{"ok":true}` {
		t.Fatalf("sensors call = %q err=%v", string(res), callErr)
	}

	a.PluginCall("sensors", "fail", []byte(`{}`), func(r []byte, err error) {
		res, callErr = r, err
	})
	drain(t, a)
	var pe *backend.PluginError
	if !errors.As(callErr, &pe) || pe.Code != "denied" {
		t.Fatalf("expected PluginError denied, got %v", callErr)
	}

	// Plugin event delivery.
	var gotPlugin, gotName, gotData string
	a.OnPluginEvent(func(plugin, name string, data []byte) {
		gotPlugin, gotName, gotData = plugin, name, string(data)
	})
	p.EmitPluginEvent("camera", "code", []byte(`{"id":1,"text":"https://mygo.dev"}`))
	drain(t, a)
	if gotPlugin != "camera" || gotName != "code" || !strings.Contains(gotData, "mygo.dev") {
		t.Fatalf("plugin event = %q/%q/%q", gotPlugin, gotName, gotData)
	}

	// Camera PluginView + external OES texture import + takePhoto + dispose.
	glFrame := &fakeCameraGLFrame{
		info: services.VideoGLFrameInfo{
			Texture: 77,
			Target:  0x8D65, // GL_TEXTURE_EXTERNAL_OES
			Width:   1280,
			Height:  720,
			CropX:   1,
			CropY:   1,
		},
	}
	natFrame := &fakeCameraNativeFrame{
		refs: 1,
		w:    2,
		h:    1,
		rgba: []byte{10, 20, 30, 255, 40, 50, 60, 255},
		gl:   glFrame,
	}
	camSess := &fakeCameraSession{
		hasFrame:  true,
		photoData: []byte{0xFF, 0xD8, 0xFF, 0xD9},
		frame: services.CameraFrame{
			Width:    1280,
			Height:   720,
			Native:   natFrame,
			Sequence: 1,
		},
	}
	p.CameraOpener = func(opts services.CameraOptions) (services.CameraSession, error) {
		return camSess, nil
	}

	rec := &surfaceEventRecorder{}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Cam", Surface: true}, rec)
	if err != nil {
		t.Fatal(err)
	}
	pvs, ok := win.Surface().(backend.PluginViewSurface)
	if !ok {
		t.Fatal("surface does not implement PluginViewSurface")
	}

	// Unknown view type returns ErrUnsupported.
	if _, err := pvs.NewPluginView("unknown", nil, rec); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("unknown plugin view err = %v, want ErrUnsupported", err)
	}

	wv, err := pvs.NewPluginView("camera", []byte(`{"front":true,"codes":true}`), rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.CameraOpened) != 1 || !p.CameraOpened[0].Front {
		t.Fatalf("CameraOpened = %+v", p.CameraOpened)
	}
	camView := wv.(*cameraPluginView)
	viewID := camView.ViewID()
	if viewID <= 0 {
		t.Fatalf("ViewID = %d, want > 0", viewID)
	}

	// Wake triggers window RequestFrame.
	win.(*window).requested.Store(false)
	camSess.wake()
	if !win.(*window).requested.Load() {
		t.Fatal("camera wake did not request frame")
	}

	// Frame exposes external OES surface token and CPU RGBA fallback.
	pic, changed, ok := camView.Frame()
	if !ok || !changed || pic.Surface == nil || pic.Surface.Native == 0 {
		t.Fatalf("camera Frame = %+v changed=%v ok=%v", pic, changed, ok)
	}
	if rgba := pic.RGBA(nil); len(rgba) != 8 || rgba[0] != 10 {
		t.Fatalf("camera CPU RGBA fallback = %v", rgba)
	}
	tex := a.videos.sample(pic.Surface.Native)
	if tex == nil || tex.Texture != 77 || tex.Width != 1280 || tex.Height != 720 {
		t.Fatalf("external OES sampler = %+v", tex)
	}
	if err := tex.Release(); err != nil || !glFrame.released {
		t.Fatalf("texture release err=%v released=%v", err, glFrame.released)
	}

	// takePhoto via PluginCall creates JPEG file and returns its path.
	var photoResp struct {
		Path string `json:"path"`
	}
	takeArgs, _ := json.Marshal(map[string]any{"id": viewID})
	a.PluginCall("camera", "takePhoto", takeArgs, func(r []byte, err error) {
		res, callErr = r, err
	})
	drain(t, a)
	if callErr != nil {
		t.Fatalf("takePhoto error: %v", callErr)
	}
	if err := json.Unmarshal(res, &photoResp); err != nil || photoResp.Path == "" {
		t.Fatalf("takePhoto response = %q err=%v", string(res), err)
	}
	photoBytes, err := os.ReadFile(photoResp.Path)
	_ = os.Remove(photoResp.Path)
	if err != nil || len(photoBytes) != 4 || photoBytes[0] != 0xFF {
		t.Fatalf("photo file bytes = %v err=%v", photoBytes, err)
	}

	// dispose stops session and releases frame lease.
	a.PluginCall("camera", "dispose", takeArgs, func(r []byte, err error) {
		res, callErr = r, err
	})
	drain(t, a)
	if callErr != nil || !camSess.closed {
		t.Fatalf("dispose err=%v closed=%v", callErr, camSess.closed)
	}
	if natFrame.refs != 1 {
		t.Fatalf("camera frame ref leak: refs=%d want 1", natFrame.refs)
	}
}



