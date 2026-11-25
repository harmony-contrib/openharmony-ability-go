//go:build mygo_custom_backend && !js

package mygo

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type appEvents struct {
	backend.AppHandler
	urls               []string
	notificationClicks []string
	menu, hotkeys      []int
}

func (h *appEvents) NotificationClicked(id string) {
	h.notificationClicks = append(h.notificationClicks, id)
}
func (h *appEvents) Ready()                 {}
func (h *appEvents) Dispatch()              {}
func (h *appEvents) OpenURLs(urls []string) { h.urls = append(h.urls, urls...) }
func (h *appEvents) MenuItemClicked(id int) { h.menu = append(h.menu, id) }
func (h *appEvents) HotkeyPressed(id int)   { h.hotkeys = append(h.hotkeys, id) }

type windowEvents struct {
	backend.WindowHandler
	menu        []int
	events      []string
	scheme      func(*backend.SchemeRequest)
	onFrame     func()
	onMenuClick func(int)
}

func (h *windowEvents) Focused() {}
func (h *windowEvents) Resized() {}
func (h *windowEvents) SurfaceEvent(ev backend.SurfaceEvent) bool {
	if ev.Kind == backend.SurfaceFrame && h.onFrame != nil {
		h.onFrame()
	}
	return true
}
func (h *windowEvents) Closed() { h.events = append(h.events, "closed") }
func (h *windowEvents) MenuItemClicked(id int) {
	h.menu = append(h.menu, id)
	if h.onMenuClick != nil {
		h.onMenuClick(id)
	}
}
func (h *windowEvents) EnteredFullScreen()                     {}
func (h *windowEvents) Maximized()                             {}
func (h *windowEvents) NavigationStarted(u string)             { h.events = append(h.events, "begin:"+u) }
func (h *windowEvents) NavigationCommitted(u string)           { h.events = append(h.events, "commit:"+u) }
func (h *windowEvents) LoadFinished()                          { h.events = append(h.events, "end") }
func (h *windowEvents) TitleChanged(u string)                  { h.events = append(h.events, "title:"+u) }
func (h *windowEvents) SchemeRequest(r *backend.SchemeRequest) { h.scheme(r) }
func adapterServices() (*Adapter, *testsupport.Platform, *appEvents) {
	p := testsupport.New()
	h := &appEvents{}
	return &Adapter{session: host.New(p), handler: h}, p, h
}
func drain(t *testing.T, a *Adapter) {
	t.Helper()
	if err := a.session.Pump(); err != nil {
		t.Fatal(err)
	}
}
func menu(id int, label string) *backend.Menu {
	return &backend.Menu{Items: []*backend.MenuItem{{ID: id, Label: label, Enabled: true, Visible: true}}}
}
func TestDeepLinksAutostartAndPreferences(t *testing.T) {
	a, p, h := adapterServices()
	p.Initial = "demo://start"
	if err := a.RunHosted(nil); err != nil {
		t.Fatal(err)
	}
	p.URLWatch("demo://next")
	if len(h.urls) != 0 {
		t.Fatal("inline delivery")
	}
	drain(t, a)
	if !reflect.DeepEqual(h.urls, []string{"demo://start", "demo://next"}) {
		t.Fatal(h.urls)
	}
	a.watchDeepLinks()
	drain(t, a)
	if p.InitialReads != 1 {
		t.Fatal(p.InitialReads)
	}
	app := a.App()
	if err := app.SetOpenAtLogin(true, "id", "name", ""); err != nil {
		t.Fatal(err)
	}
	if err := app.SetOpenAtLogin(true, "id", "name", "--hidden"); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	if app.OpenAtLogin("id", "name", "--hidden") {
		t.Fatal("startup arguments ignored")
	}
	if !app.OpenAtLogin("id", "name", "") {
		t.Fatal("autostart false")
	}
	p.Config = host.Configuration{AccessibilityEnabled: true, HighContrast: true, ReduceMotion: true, TextScale: 1.5}
	prefs := a.Theme().Preferences()
	if !prefs.HighContrast || !prefs.ReduceMotion || prefs.TextScale != 1.5 {
		t.Fatal(prefs)
	}
	p.Err = errors.New("denied")
	if err := app.SetOpenAtLogin(false, "", "", ""); err == nil {
		t.Fatal("lost native error")
	}
	a.session = host.New(&testsupport.Base{})
	if err := a.App().SetOpenAtLogin(true, "", "", ""); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
}
func TestMenusConvertDispatchUpdateAndAutomation(t *testing.T) {
	a, p, h := adapterServices()
	tree := &backend.Menu{Items: []*backend.MenuItem{{ID: 1, Label: "File", Visible: true, Enabled: true, Type: backend.MenuItemSubmenu, Submenu: &backend.Menu{Items: []*backend.MenuItem{{ID: 2, Label: "Open", Visible: true, Enabled: true, Accelerator: "Control+O"}, {ID: 3, Type: backend.MenuItemSeparator, Visible: true}, {ID: 4, Label: "Check", Type: backend.MenuItemCheckbox, Visible: true, Enabled: true, Checked: true}, {ID: 5, Label: "Hidden"}}}}}}
	a.SetApplicationMenu(tree)
	if len(p.Menubar) != 1 || len(p.Menubar[0].Children) != 3 || p.Menubar[0].Children[0].ID != "2" || !p.Menubar[0].Children[1].Separator || !p.Menubar[0].Children[2].Checkable {
		t.Fatalf("%+v", p.Menubar)
	}
	tree.Items[0].Label = "changed"
	if a.applicationMenu.Items[0].Label != "File" {
		t.Fatal("borrowed mutable menu")
	}
	p.MenuClick("2")
	if len(h.menu) != 0 {
		t.Fatal("inline menu callback")
	}
	drain(t, a)
	if !reflect.DeepEqual(h.menu, []int{2}) {
		t.Fatal(h.menu)
	}
	if err := a.ActivateMenuItem(0, []string{"File", "Check"}); err != nil {
		t.Fatal(err)
	}
	a.UpdateMenuItem(&backend.MenuItem{ID: 4, Label: "Check", Type: backend.MenuItemCheckbox, Visible: true, Enabled: false})
	if err := a.ActivateMenuItem(0, []string{"File", "Check"}); err == nil {
		t.Fatal("activated disabled item")
	}
	for _, path := range [][]string{nil, {"File"}, {"Missing"}, {"File", "Hidden"}} {
		if err := a.ActivateMenuItem(0, path); err == nil {
			t.Fatal(path)
		}
	}
	wh := &windowEvents{}
	w := &window{a: a, handler: wh}
	a.windows = []*window{w}
	w.SetMenu(menu(8, "Window"))
	w.SetAutoHideMenu(true)
	if p.MenuVisible {
		t.Fatal("menu not hidden")
	}
	p.MenuClick("8")
	drain(t, a)
	if !reflect.DeepEqual(wh.menu, []int{8}) {
		t.Fatal(wh.menu)
	}
	if err := a.ActivateMenuItem(w.Handle(), []string{"Window"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ActivateMenuItem(99, []string{"Window"}); err == nil {
		t.Fatal("foreign window accepted")
	}
	a.PopupMenu(menu(9, "Popup"), w, &backend.Point{X: 12, Y: 34})
	p.MenuClick("9")
	drain(t, a)
	if !reflect.DeepEqual(wh.menu, []int{8, 8, 9}) || p.Calls[len(p.Calls)-1].Bounds.X != 12 {
		t.Fatal(wh.menu, p.Calls)
	}
	w.SetMenu(nil)
	if p.Menubar[0].Title != "File" {
		t.Fatal("application menu not restored")
	}
}

type trayEvents struct {
	backend.TrayHandler
	clicks int
	menu   []int
}

func (h *trayEvents) Clicked()               { h.clicks++ }
func (h *trayEvents) MenuItemClicked(id int) { h.menu = append(h.menu, id) }
func pngIcon(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	im.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 40, B: 10, A: 128})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestTrayAndHotkeyLifecycle(t *testing.T) {
	a, p, h := adapterServices()
	th := &trayEvents{}
	value, err := a.NewTray("", th)
	if err != nil {
		t.Fatal(err)
	}
	tr := value.(*tray)
	if err = tr.SetImage(pngIcon(t), false); err != nil {
		t.Fatal(err)
	}
	tr.SetToolTip("tip")
	tr.SetMenu(menu(12, "Open"))
	spec := p.Status[tr.id]
	if spec.Tooltip != "tip" || spec.IconRGBA[0] != 200 || spec.IconRGBA[3] != 128 {
		t.Fatal(spec)
	}
	p.StatusClick(tr.id)
	p.StatusMenu(tr.id, "12")
	drain(t, a)
	if th.clicks != 1 || !reflect.DeepEqual(th.menu, []int{12}) {
		t.Fatal(th)
	}
	if err = a.RegisterHotkey(7, "Shift+CmdOrCtrl+k", ""); err != nil {
		t.Fatal(err)
	}
	if !p.Shortcuts["Control+Shift+K"] {
		t.Fatal(p.Shortcuts)
	}
	p.Shortcut("ctrl+shift+K")
	drain(t, a)
	if !reflect.DeepEqual(h.hotkeys, []int{7}) {
		t.Fatal(h.hotkeys)
	}
	if err = a.RegisterHotkey(8, "Ctrl+Shift+K", ""); err == nil {
		t.Fatal("duplicate shortcut")
	}
	if err = a.RegisterHotkey(7, "Alt+X", ""); err == nil {
		t.Fatal("duplicate ID")
	}
	p.Shortcut("Control+Shift+K")
	a.UnregisterHotkey(7)
	drain(t, a)
	if len(h.hotkeys) != 1 || len(p.Shortcuts) != 0 {
		t.Fatal("stale hotkey")
	}
	p.StatusClick(tr.id)
	tr.Destroy()
	tr.Destroy()
	drain(t, a)
	if th.clicks != 1 || len(p.Status) != 0 {
		t.Fatal("stale tray event")
	}
}
func defaultWindowOptions() backend.WindowOptions {
	// The public framework enables these capabilities before calling the backend.
	return backend.WindowOptions{Surface: true, Resizable: true, Minimizable: true, Maximizable: true, Closable: true, Movable: true, Focusable: true}
}

func TestDefaultWindowSkipsBridgeCalls(t *testing.T) {
	for _, center := range []bool{false, true} {
		for _, withSystem := range []bool{true, false} {
			t.Run(fmt.Sprintf("center=%t/system=%t", center, withSystem), func(t *testing.T) {
				a, p, _ := adapterServices()
				p.Err = errors.New("unexpected window bridge call")
				if !withSystem {
					a.session = host.New(&testsupport.Base{})
				}
				o := defaultWindowOptions()
				o.Center = center
				if _, err := a.NewWindow(&o, &windowEvents{}); err != nil {
					t.Fatal(err)
				}
				drain(t, a)
				if len(p.Requests) != 0 || a.serviceError != nil {
					t.Fatalf("default window: requests=%+v error=%v", p.Requests, a.serviceError)
				}
			})
		}
	}
}

func TestInitialOptionsOnlyApplyOverrides(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(*backend.WindowOptions)
		want []services.WindowRequest
	}{
		{"title", func(o *backend.WindowOptions) { o.Title = "Window" }, []services.WindowRequest{{Action: services.WindowTitle, Text: "Window"}}},
		{"minimum width", func(o *backend.WindowOptions) { o.MinSize.Width = 80 }, []services.WindowRequest{{Action: services.WindowLimits, A: 160}}},
		{"minimum height", func(o *backend.WindowOptions) { o.MinSize.Height = 60 }, []services.WindowRequest{{Action: services.WindowLimits, B: 120}}},
		{"maximum width", func(o *backend.WindowOptions) { o.MaxSize.Width = 800 }, []services.WindowRequest{{Action: services.WindowLimits, C: 1600}}},
		{"maximum height", func(o *backend.WindowOptions) { o.MaxSize.Height = 600 }, []services.WindowRequest{{Action: services.WindowLimits, D: 1200}}},
		{"x position", func(o *backend.WindowOptions) { o.X = 10 }, []services.WindowRequest{{Action: services.WindowMove, A: 20}}},
		{"y position", func(o *backend.WindowOptions) { o.Y = -20 }, []services.WindowRequest{{Action: services.WindowMove, B: -40}}},
		{"center ignores position", func(o *backend.WindowOptions) { o.Center, o.X, o.Y = true, 10, 20 }, nil},
		{"restored bounds override center and position", func(o *backend.WindowOptions) {
			o.Center, o.X, o.Y = true, 10, 20
			o.StateBounds = &backend.Rect{Width: 400, Height: 300}
		}, []services.WindowRequest{{Action: services.WindowMove}, {Action: services.WindowResize, A: 400, B: 300}}},
		{"frameless", func(o *backend.WindowOptions) { o.Frameless = true }, []services.WindowRequest{{Action: services.WindowDecorations}}},
		{"topmost", func(o *backend.WindowOptions) { o.AlwaysOnTop = true }, []services.WindowRequest{{Action: services.WindowTopmost, On: true}}},
		{"not resizable", func(o *backend.WindowOptions) { o.Resizable = false }, []services.WindowRequest{{Action: services.WindowResizable}}},
		{"not minimizable", func(o *backend.WindowOptions) { o.Minimizable = false }, []services.WindowRequest{{Action: services.WindowMinimizable}}},
		{"not maximizable", func(o *backend.WindowOptions) { o.Maximizable = false }, []services.WindowRequest{{Action: services.WindowMaximizable}}},
		{"not closable", func(o *backend.WindowOptions) { o.Closable = false }, []services.WindowRequest{{Action: services.WindowClosable}}},
		{"not movable", func(o *backend.WindowOptions) { o.Movable = false }, []services.WindowRequest{{Action: services.WindowDraggable}}},
		{"not focusable", func(o *backend.WindowOptions) { o.Focusable = false }, []services.WindowRequest{{Action: services.WindowFocusable}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, p, _ := adapterServices()
			_ = a.session.Dispatch(host.Event{Kind: host.SurfaceCreated, Surface: host.Surface{Width: 400, Height: 300, Scale: 2}})
			o := defaultWindowOptions()
			tt.set(&o)
			if _, err := a.NewWindow(&o, &windowEvents{}); err != nil {
				t.Fatal(err)
			}
			drain(t, a)
			if !reflect.DeepEqual(p.Requests, tt.want) || a.serviceError != nil {
				t.Fatalf("requests=%+v error=%v, want %+v", p.Requests, a.serviceError, tt.want)
			}
		})
	}
}

func TestInitialOptionsDragAndWindowIcon(t *testing.T) {
	a, p, _ := adapterServices()
	_ = a.session.Dispatch(host.Event{Kind: host.SurfaceCreated, Surface: host.Surface{Width: 400, Height: 300, Scale: 2}})
	h := &windowEvents{}
	bg := backend.Color{R: 1, G: 2, B: 3, A: 255}
	o := &backend.WindowOptions{Surface: true, Title: "Window", X: 10, Y: 20, MinSize: backend.Size{Width: 80, Height: 60}, MaxSize: backend.Size{Width: 800, Height: 600}, Resizable: true, Minimizable: true, Maximizable: false, Closable: true, Movable: true, Focusable: true, AlwaysOnTop: true, FullScreen: true, Frameless: true, TitleBarStyle: "hidden", BackgroundColor: &bg}
	value, err := a.NewWindow(o, h)
	if err != nil {
		t.Fatal(err)
	}
	w := value.(*window)
	w.StartDrag()
	drain(t, a)
	want := []services.WindowRequest{
		{Action: services.WindowTitle, Text: "Window"},
		{Action: services.WindowLimits, A: 160, B: 120, C: 1600, D: 1200},
		{Action: services.WindowMove, A: 20, B: 40},
		{Action: services.WindowDecorations},
		{Action: services.WindowHeaderVisible},
		{Action: services.WindowTitlebarButtonsVisible, On: true},
		{Action: services.WindowTopmost, On: true},
		{Action: services.WindowMaximizable},
		{Action: services.WindowBackgroundColor, A: int(0xff010203)},
		{Action: services.WindowFullscreen, On: true},
		{Action: services.WindowStartDrag},
	}
	if !reflect.DeepEqual(p.Requests, want) || a.serviceError != nil {
		t.Fatalf("requests=%+v error=%v, want %+v", p.Requests, a.serviceError, want)
	}
	if err = w.SetIcon(pngIcon(t)); err != nil {
		t.Fatal(err)
	}
	if p.Icon[0] != 200 || p.Icon[3] != 128 {
		t.Fatal(p.Icon)
	}
	w.SetResizable(false)
	w.SetClosable(false)
	w.SetMinimizable(false)
	w.SetMaximizable(true)
	drain(t, a)
	if w.IsResizable() || w.IsClosable() || w.IsMinimizable() || !w.IsMaximizable() {
		t.Fatal("properties not applied")
	}
	p.Err = errors.New("failure")
	w.SetClosable(true)
	drain(t, a)
	if w.IsClosable() {
		t.Fatal("failed mutation changed state")
	}
}
func TestWebViewPlacementNavigationCookiesAndCleanup(t *testing.T) {
	a, p, _ := adapterServices()
	h := &windowEvents{}
	w := &window{a: a, handler: h, opts: backend.WindowOptions{Surface: true}}
	a.windows = []*window{w}
	if !a.WebViewAvailable() {
		t.Fatal("web unavailable")
	}
	child, err := w.NewWebView(&backend.WindowOptions{UserAgent: "agent", Zoom: 1.25}, h)
	if err != nil {
		t.Fatal(err)
	}
	v := child.(*webView)
	w.PlaceWebViews([]backend.WebViewPlacement{{WebView: v, Frame: backend.RectF{X: 2, Y: 3, W: 90, H: 50}, Clip: backend.RectF{X: 2, Y: 3, W: 90, H: 50}}})
	if spec := p.Web[v.id]; !spec.Visible || p.Viewport.Frame.Width != 90 || p.Viewport.Frame.X != 2 {
		t.Fatal(spec)
	}
	callbacks := p.WebCallbacks[v.id]
	callbacks.PageBegin("a")
	callbacks.PageEnd("a")
	callbacks.TitleChange("A")
	if len(h.events) != 0 {
		t.Fatal("inline events")
	}
	drain(t, a)
	if !reflect.DeepEqual(h.events, []string{"begin:a", "commit:a", "end", "title:A"}) || v.URL() != "a" || v.IsLoading() {
		t.Fatal(h.events)
	}
	v.LoadURL("https://example.test")
	v.LoadHTML("<b>hello</b>", "https://base.test")
	v.Reload(false)
	v.StopLoading()
	v.GoBack()
	v.GoForward()
	v.SetZoom(2)
	v.SetUserAgent("next")
	v.OpenDevTools()
	v.Print()
	v.SetBackgroundColor(backend.Color{A: 255})
	p.Back, p.Forward = true, true
	if !v.CanGoBack() || !v.CanGoForward() || v.Zoom() != 2 || v.UserAgent() != "next" {
		t.Fatal("web properties")
	}
	p.ScriptResult = "42"
	calls := 0
	v.CallAsyncFunction("6*7", func(result string, err error) {
		calls++
		if result != "42" || err != nil {
			t.Fatal(result, err)
		}
	})
	v.PrintToPDF(backend.PDFOptions{}, func(b []byte, err error) {
		calls++
		if !bytes.HasPrefix(b, []byte("%PDF-")) || err != nil {
			t.Fatal(string(b), err)
		}
	})
	v.CapturePage(func(b []byte, err error) {
		calls++
		if string(b) != "png" || err != nil {
			t.Fatal(string(b), err)
		}
	})
	if calls != 3 {
		t.Fatal(calls)
	}
	p.Cookies = []services.WebViewCookie{{Name: "n", Value: "v"}}
	app := a.App()
	app.ListCookies(nil, "https://example.test", func(c []backend.Cookie, err error) {
		if err != nil || len(c) != 1 || c[0].Name != "n" {
			t.Fatal(c, err)
		}
	})
	app.SetCookie(nil, backend.Cookie{Name: "n", Value: "v", Domain: "example.test", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}, func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
	if p.Cookie.MaxAge < 3590 || p.Cookie.Domain != "example.test" {
		t.Fatal(p.Cookie)
	}
	app.DeleteCookie(nil, backend.CookieKey{Name: "n", Domain: "example.test", Path: "/"}, func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
	app.ClearBrowsingData(nil, backend.SiteDataAll, func(err error) {
		if !errors.Is(err, backend.ErrUnsupported) {
			t.Fatal(err)
		}
	})
	w.PlaceWebViews(nil)
	if p.Web[v.id].Visible {
		t.Fatal("unplaced child remained visible")
	}
	callbacks.PageBegin("late")
	w.Close()
	drain(t, a)
	if len(p.Web) != 0 || !v.closed || len(h.events) != 5 {
		t.Fatal(h.events, len(p.Web))
	}
	v.CallAsyncFunction("x", func(_ string, err error) {
		if !errors.Is(err, host.ErrClosed) {
			t.Fatal(err)
		}
	})
}
func TestWebWindowAndSchemeResponse(t *testing.T) {
	a, p, _ := adapterServices()
	h := &windowEvents{}
	h.scheme = func(r *backend.SchemeRequest) {
		_ = a.session.Post(func() {
			r.Responder.Respond(201, map[string][]string{"Content-Type": {"text/plain"}})
			r.Responder.Write([]byte(r.URL))
			r.Responder.Finish()
		})
	}
	value, err := a.NewWindow(&backend.WindowOptions{Schemes: []string{"app"}, Width: 100, Height: 50}, h)
	if err != nil {
		t.Fatal(err)
	}
	w := value.(*window)
	if w.Surface() != nil || w.page == nil {
		t.Fatal("web window missing")
	}
	result, err := p.Protocols[w.page.id+":app"](services.WebViewProtocolRequest{URL: "app://host/test", Method: "GET"})
	if err != nil || result.Status != 201 || string(result.Body) != "app://host/test" {
		t.Fatal(result, err)
	}
	w.LoadURL("https://example.test")
	w.Eval("1")
	if p.Calls[len(p.Calls)-1].Name != "eval" {
		t.Fatal(p.Calls)
	}
}
func TestOptionalServiceFailures(t *testing.T) {
	a, _, _ := adapterServices()
	a.session = host.New(&testsupport.Base{})
	if _, err := a.NewTray("", nil); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	if err := a.RegisterHotkey(1, "Ctrl+K", ""); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	if a.WebViewAvailable() {
		t.Fatal("false capability")
	}
	w := &window{a: a}
	if _, err := w.NewWebView(&backend.WindowOptions{}, nil); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	a.SetApplicationMenu(menu(1, "One"))
	if !errors.Is(a.serviceError, backend.ErrUnsupported) {
		t.Fatal(a.serviceError)
	}
	if _, _, _, err := decodeIcon([]byte("bad")); err == nil {
		t.Fatal("invalid image accepted")
	}
}
func TestWebFailuresAndCallbacksComplete(t *testing.T) {
	a, p, _ := adapterServices()
	w := &window{a: a}
	a.windows = []*window{w}
	h := &windowEvents{}
	sentinel := errors.New("native failed")
	p.Err = sentinel
	if _, err := w.NewWebView(&backend.WindowOptions{}, h); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	if len(w.webViews) != 0 {
		t.Fatal("failed view retained")
	}
	p.Err = nil
	v, err := w.createWebView(&backend.WindowOptions{}, h, false)
	if err != nil {
		t.Fatal(err)
	}
	p.Err = sentinel
	count := 0
	v.CallAsyncFunction("bad", func(_ string, e error) {
		count++
		if !errors.Is(e, sentinel) {
			t.Fatal(e)
		}
	})
	v.PrintToPDF(backend.PDFOptions{}, func(_ []byte, e error) {
		count++
		if !errors.Is(e, sentinel) {
			t.Fatal(e)
		}
	})
	if count != 2 {
		t.Fatal(count)
	}
	p.Err = nil
	w.PlaceWebViews([]backend.WebViewPlacement{{WebView: v, Frame: backend.RectF{W: 100, H: 100}, Clip: backend.RectF{W: 50, H: 50}}})
	if a.serviceError != nil || p.Viewport.Clip.Width != 50 || p.Viewport.Frame.Width != 100 {
		t.Fatal(a.serviceError)
	}
}

func TestWebScriptsMessagesAndTopLevelVisibility(t *testing.T) {
	a, p, _ := adapterServices()
	h := &windowMessages{}
	value, err := a.NewWindow(&backend.WindowOptions{Width: 100, Height: 50, UserScripts: []backend.UserScript{{Source: "window.test=1"}, {Source: "window.end=1", AtDocumentEnd: true}}}, h)
	if err != nil {
		t.Fatal(err)
	}
	w := value.(*window)
	scripts := p.Web[w.page.id].InitializationScripts
	if len(scripts) != 3 || !strings.Contains(scripts[2], "DOMContentLoaded") {
		t.Fatal(scripts)
	}
	response, err := p.Protocols[w.page.id+":mygo-message"](services.WebViewProtocolRequest{URL: "mygo-message://" + w.page.id + "/?message=hello%20world", Method: "GET"})
	if err != nil || response.Status != 204 || !reflect.DeepEqual(h.messages, []string{"hello world"}) {
		t.Fatal(response, h.messages, err)
	}
	w.Show()
	drain(t, a)
	if !p.Web[w.page.id].Visible {
		t.Fatal("top-level webview hidden")
	}
	w.Hide()
	drain(t, a)
	if p.Web[w.page.id].Visible {
		t.Fatal("top-level webview remained visible")
	}
}

type windowMessages struct {
	windowEvents
	messages []string
}

func (h *windowMessages) Message(s string) { h.messages = append(h.messages, s) }
func TestAdapterCloseUnregistersOptionalWatchers(t *testing.T) {
	a, p, h := adapterServices()
	a.watchDeepLinks()
	a.SetApplicationMenu(menu(1, "One"))
	if err := a.RegisterHotkey(2, "Control+K", ""); err != nil {
		t.Fatal(err)
	}
	th := &trayEvents{}
	tr, err := a.NewTray("", th)
	if err != nil {
		t.Fatal(err)
	}
	p.URLWatch("late")
	p.MenuClick("1")
	p.Shortcut("Control+K")
	p.StatusClick(tr.(*tray).id)
	stopped := 0
	a.stopped = func() { stopped++ }
	a.Close(a.session)
	a.Close(a.session)
	drain(t, a)
	if p.URLWatch != nil || p.MenuClick != nil || p.Shortcut != nil || p.StatusClick != nil || len(p.Shortcuts) != 0 || len(p.Status) != 0 || stopped != 1 || len(h.menu) != 0 || len(h.urls) != 0 || th.clicks != 0 {
		t.Fatal("optional service lifetime escaped adapter")
	}
}

func TestInitialURLPrecedesPendingNativeLinks(t *testing.T) {
	a, p, h := adapterServices()
	p.Initial = "initial"
	p.PendingURLs = []string{"pending"}
	a.watchDeepLinks()
	drain(t, a)
	if !reflect.DeepEqual(h.urls, []string{"initial", "pending"}) {
		t.Fatal(h.urls)
	}
}

func TestAcceleratorAliases(t *testing.T) {
	for _, input := range []string{"CmdOrCtrl+Shift+k", "commandorcontrol+Shift+k", "CommandOrCtrl+Shift+k"} {
		normalized, _, _, err := services.ParseShortcut(acceleratorAliases(input))
		if err != nil || normalized != "Control+Shift+K" {
			t.Fatal(input, normalized, err)
		}
	}
	if got := menuItems(&backend.Menu{Items: []*backend.MenuItem{{ID: 1, Label: "Open", Enabled: true, Visible: true, Accelerator: "CmdOrCtrl+O"}}})[0].Shortcut; got != "Control+O" {
		t.Fatal(got)
	}
}

func (h *appEvents) ThemeChanged() {}

type capabilityEvents struct {
	windowEvents
	surface   []backend.SurfaceEvent
	onSurface func(backend.SurfaceEvent) bool
}

func (h *capabilityEvents) SurfaceEvent(e backend.SurfaceEvent) bool {
	h.surface = append(h.surface, e)
	if h.onSurface != nil {
		return h.onSurface(e)
	}
	return true
}
func capabilityWindow(t *testing.T) (*Adapter, *window, *testsupport.Platform, *capabilityEvents) {
	t.Helper()
	a, p, _ := adapterServices()
	h := new(capabilityEvents)
	o := defaultWindowOptions()
	v, err := a.NewWindow(&o, h)
	if err != nil {
		t.Fatal(err)
	}
	return a, v.(*window), p, h
}
func TestSecretsAndAudioOutput(t *testing.T) {
	a, p, _ := adapterServices()
	secret := a.Secrets()
	if err := secret.SetSecret("service", "account", []byte{0, 255}); err != nil {
		t.Fatal(err)
	}
	b, err := secret.Secret("service", "account")
	if err != nil || !bytes.Equal(b, []byte{0, 255}) {
		t.Fatal(b, err)
	}
	if err := secret.DeleteSecret("service", "account"); err != nil {
		t.Fatal(err)
	}
	if _, err := secret.Secret("service", "account"); !errors.Is(err, backend.ErrSecretNotFound) {
		t.Fatal(err)
	}
	if err := secret.DeleteSecret("service", "account"); err != nil {
		t.Fatal(err)
	}
	device, frames, err := audioOutput(p)(20 * time.Millisecond)
	if err != nil || frames != 960 || p.SampleRate != 48000 || p.Channels != 2 {
		t.Fatal(frames, err)
	}
	samples := []float32{.25, -.5}
	if err := device.Write(samples); err != nil {
		t.Fatal(err)
	}
	samples[0] = 0
	if p.Audio.Samples[0] != .25 {
		t.Fatal("retained sample buffer")
	}
	device.Close()
	if !p.Audio.Closed {
		t.Fatal("audio stream not closed")
	}
	a.Shell().Beep()
	if p.Sound != 0 || a.serviceError != nil {
		t.Fatal(p.Sound, a.serviceError)
	}
	failure := errors.New("audio unavailable")
	p.Err = failure
	if _, _, err := audioOutput(p)(0); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	a.Shell().Beep()
	if !errors.Is(a.serviceError, failure) {
		t.Fatal(a.serviceError)
	}
	p.Err = host.ErrUnsupported
	if _, err := secret.Secret("s", "a"); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
	a.session = host.New(&testsupport.Base{})
	if err := a.Secrets().SetSecret("s", "a", nil); !errors.Is(err, backend.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestAccessibilityIDsTreeActionsAndEnable(t *testing.T) {
	a, w, p, h := capabilityWindow(t)
	p.Config.AccessibilityEnabled = true
	drain(t, a)
	countEnabled := func() int {
		n := 0
		for _, e := range h.surface {
			if e.Kind == backend.AccessibilityOn {
				n++
			}
		}
		return n
	}
	if countEnabled() != 1 {
		t.Fatal(h.surface)
	}
	_ = a.Event(a.session, host.Event{Kind: host.ConfigurationChanged, Configuration: p.Config})
	if countEnabled() != 1 {
		t.Fatal("repeated accessibility enable")
	}
	id := uint64(1<<63 | 100)
	tree := &backend.AccessTree{Focus: id, Nodes: []backend.AccessNode{
		{ID: id, Parent: -1, Role: backend.RoleTextField, Bounds: backend.RectF{X: 10, Y: 20, W: 100, H: 30}, States: backend.AccessFocusable, Actions: backend.ActionSetValue | backend.ActionFocus},
		{ID: 20, Parent: -1, Role: backend.RoleGroup},
		{ID: 30, Parent: 1, Role: backend.RoleButton, Actions: backend.ActionPress},
	}, Announcements: []string{"Loaded"}}
	w.UpdateAccessibility(tree)
	if a.serviceError != nil {
		t.Fatal(a.serviceError)
	}
	if len(p.AccessNodes) != 4 || p.AccessNodes[0].ParentID != -1 || len(p.AccessNodes[0].ChildIDs) != 2 || p.AccessNodes[3].ParentID != p.AccessNodes[2].ID || !p.AccessNodes[1].Focused || !p.AccessNodes[1].Editable {
		t.Fatal(p.AccessNodes)
	}
	nativeID := p.AccessNodes[1].ID
	if nativeID < 0 || nativeID > 1<<31-1 || !reflect.DeepEqual(p.Announcements, []string{"Loaded"}) {
		t.Fatal(nativeID, p.Announcements)
	}
	for _, action := range []host.AccessAction{{NodeID: nativeID, Action: int32(services.AccessSetText), Argument: "hello"}, {NodeID: nativeID, Action: int32(services.AccessSelectText), Argument: "2,4"}} {
		if err := a.Event(a.session, host.Event{Kind: host.AccessibilityAction, AccessAction: action}); err != nil {
			t.Fatal(err)
		}
	}
	last := h.surface[len(h.surface)-2:]
	if last[0].ID != id || last[0].Action != backend.AccessSetValue || last[0].Text != "hello" || last[1].From != 2 || last[1].To != 4 {
		t.Fatal(last)
	}
	tree.Announcements = nil
	w.UpdateAccessibility(tree)
	if p.AccessNodes[1].ID != nativeID {
		t.Fatal("unstable accessibility ID")
	}
	before := len(h.surface)
	w.UpdateAccessibility(nil)
	_ = a.Event(a.session, host.Event{Kind: host.AccessibilityAction, AccessAction: host.AccessAction{NodeID: nativeID, Action: int32(services.AccessClick)}})
	if len(h.surface) != before || len(p.AccessNodes) != 0 {
		t.Fatal("stale accessibility action")
	}
	w.UpdateAccessibility(&backend.AccessTree{Nodes: []backend.AccessNode{{ID: id, Parent: -1}}})
	if len(p.AccessNodes) != 1 || p.AccessNodes[0].ParentID != -1 || p.AccessNodes[0].ID == nativeID {
		t.Fatal(p.AccessNodes)
	}
	old := p.AccessNodes[0].ID
	w.UpdateAccessibility(&backend.AccessTree{Nodes: []backend.AccessNode{{ID: 1, Parent: 0}}})
	if a.serviceError == nil || p.AccessNodes[0].ID != old {
		t.Fatal("bad tree replaced valid tree")
	}
}

func TestDataDragCompletionCancellationAndDrop(t *testing.T) {
	a, w, p, h := capabilityWindow(t)
	_ = a.Event(a.session, host.Event{Kind: host.PointerInput, Pointer: host.Pointer{Action: host.PointerDown, ID: 17}})
	w.SetDropFormats([]transfer.Format{transfer.Text, transfer.FileList})
	if !p.DropEnabled {
		t.Fatal("drop not enabled")
	}
	var results []transfer.Result
	preview := []byte{1, 2, 3, 255}
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("hello")), transfer.Bytes(transfer.FileList, []byte("file:///tmp/a%20b"))))
	request := backend.DragRequest{Data: data, Operations: transfer.Copy | transfer.Move, Preview: preview, Width: 1, Height: 1, Done: func(r transfer.Result) { results = append(results, r) }}
	w.StartDataDrag(request)
	if p.Drag.PointerID != 17 || p.Drag.Text != "hello" || !reflect.DeepEqual(p.Drag.URIs, []string{"file:///tmp/a%20b"}) || !bytes.Equal(p.Drag.PreviewRGBA, []byte{3, 2, 1, 255}) || preview[0] != 1 {
		t.Fatal(p.Drag, preview)
	}
	_ = a.Event(a.session, host.Event{Kind: host.DragEnd, Drag: host.Drag{Operation: 1, Result: 0}})
	_ = a.Event(a.session, host.Event{Kind: host.DragEnd})
	if len(results) != 1 || results[0].Operation != transfer.Move || results[0].Canceled {
		t.Fatal(results)
	}
	w.StartDataDrag(request)
	w.CancelDataDrag()
	w.CancelDataDrag()
	_ = a.Event(a.session, host.Event{Kind: host.DragEnd})
	if len(results) != 2 || !results[1].Canceled || !results[1].Escaped {
		t.Fatal(results)
	}
	p.Err = errors.New("drag rejected")
	w.StartDataDrag(request)
	if len(results) != 3 || !errors.Is(results[2].Err, p.Err) || a.dragSource != nil {
		t.Fatal(results)
	}
	p.Err = nil
	var dropped transfer.Data
	h.onSurface = func(e backend.SurfaceEvent) bool {
		if e.Kind == backend.DataDragOver || e.Kind == backend.DataDrop {
			e.Drag.Operation = transfer.Copy
			e.Drag.Formats = []transfer.Format{transfer.Text}
			if e.Kind == backend.DataDrop {
				dropped = e.Drag.Data
			}
		}
		return true
	}
	for _, kind := range []host.EventKind{host.DragEnter, host.DragMove, host.DragDrop} {
		event := host.Event{Kind: kind, Drag: host.Drag{X: 12, Y: 15}}
		if kind != host.DragMove {
			event.Drag.Text = "incoming"
		}
		if err := a.Event(a.session, event); err != nil {
			t.Fatal(err)
		}
	}
	b, err := dropped.Read(transfer.Text)
	if err != nil || string(b) != "incoming" {
		t.Fatal(string(b), err)
	}
	h.onSurface = nil
	for _, kind := range []host.EventKind{host.DragEnter, host.DragMove, host.DragLeave, host.DragDrop} {
		event := host.Event{Kind: kind, Drag: host.Drag{X: 3, Y: 4}}
		if kind == host.DragEnter || kind == host.DragDrop {
			event.Drag.URIs = []string{"file:///tmp/a%20b"}
		}
		if err := a.Event(a.session, event); err != nil {
			t.Fatal(err)
		}
	}
	var fileKinds []backend.SurfaceEventKind
	for _, e := range h.surface {
		if e.Kind == backend.FileDragOver || e.Kind == backend.FileDragLeave || e.Kind == backend.FileDrop {
			fileKinds = append(fileKinds, e.Kind)
			if e.Kind == backend.FileDrop && !reflect.DeepEqual(e.Files, []string{"/tmp/a b"}) {
				t.Fatal(e.Files)
			}
		}
	}
	if !reflect.DeepEqual(fileKinds, []backend.SurfaceEventKind{backend.FileDragOver, backend.FileDragOver, backend.FileDragLeave, backend.FileDrop}) {
		t.Fatal(fileKinds)
	}
	w.StartDataDrag(request)
	w.Close()
	if len(results) != 4 || !results[3].Escaped || p.DropEnabled {
		t.Fatal(results, p.DropEnabled)
	}
}

func TestWebNativeHistoryAndFailure(t *testing.T) {
	a, w, p, _ := capabilityWindow(t)
	v := &webView{w: w, native: p, id: "history"}
	p.Back = true
	v.GoBack()
	v.GoForward()
	v.StopLoading()
	if !v.CanGoBack() || v.CanGoForward() {
		t.Fatal("history boolean ignored")
	}
	var names []string
	for _, c := range p.Calls {
		names = append(names, c.Name)
		if c.ID != "history" {
			t.Fatal(c)
		}
	}
	if !reflect.DeepEqual(names, []string{"back", "forward", "stop", "can-back", "can-forward"}) {
		t.Fatal(names)
	}
	p.Err = errors.New("view lost")
	if v.CanGoBack() || !errors.Is(a.serviceError, p.Err) {
		t.Fatal(a.serviceError)
	}
	v.closed = true
	v.GoBack()
	if v.CanGoForward() || len(p.Calls) != 6 {
		t.Fatal(p.Calls)
	}
}

type optionPlatform struct {
	*testsupport.Platform
	sleepReasons                  []string
	sleepReleased                 int
	prompts                       []services.Prompt
	choice                        services.PromptChoice
	notifications                 []services.Notification
	menuIDs, visibleIDs, popupIDs []int
}

func (p *optionPlatform) PreventSleep(reason string) (func() error, error) {
	p.sleepReasons = append(p.sleepReasons, reason)
	return func() error { p.sleepReleased++; return nil }, p.Err
}

func (p *optionPlatform) ShowPromptChoice(v services.Prompt, c services.PromptChoice) (services.PromptChoiceResult, error) {
	p.prompts = append(p.prompts, v)
	p.choice = c
	return services.PromptChoiceResult{Index: 0, Checked: !c.Checked}, p.Err
}
func (p *optionPlatform) ShowPrompt(v services.Prompt) (int, error) {
	p.prompts = append(p.prompts, v)
	return 0, p.Err
}
func (p *optionPlatform) ShowNotification(v services.Notification) error {
	p.notifications = append(p.notifications, v)
	return p.Err
}
func (p *optionPlatform) SetMenubarItems(id int, v []services.MenuItem) error {
	p.menuIDs = append(p.menuIDs, id)
	return p.Platform.SetMenubarItems(id, v)
}
func (p *optionPlatform) SetMenubarVisible(id int, on bool) error {
	p.visibleIDs = append(p.visibleIDs, id)
	return p.Platform.SetMenubarVisible(id, on)
}
func (p *optionPlatform) PopupMenu(id int, v []services.MenuItem, x, y int, pos bool) error {
	p.popupIDs = append(p.popupIDs, id)
	return p.Platform.PopupMenu(id, v, x, y, pos)
}
func TestNotificationSenderSelectsSocialCategory(t *testing.T) {
	for _, tc := range []struct {
		name       string
		sender     *backend.NotificationSender
		wantSocial bool
		wantName   string
	}{
		{"ordinary", nil, false, ""},
		{"sender-id-only", &backend.NotificationSender{ID: "sender"}, false, ""},
		{"sender-without-id", &backend.NotificationSender{Name: "Sender", Avatar: []byte{1, 2}}, false, ""},
		{"sender-display", &backend.NotificationSender{ID: "sender", Name: "Sender", Avatar: []byte{1, 2}}, true, "Sender"},
		{"sender-title-fallback", &backend.NotificationSender{ID: "sender", Avatar: []byte{1, 2}}, true, "Title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &optionPlatform{Platform: testsupport.New()}
			a := &Adapter{session: host.New(p)}
			calls := 0
			a.ShowNotification(&backend.Notification{ID: "n", Title: "Title", Body: "Body", Group: "chat", Silent: true, Sender: tc.sender}, func(err error) {
				calls++
				if err != nil {
					t.Fatal(err)
				}
			})
			drain(t, a)
			if calls != 1 || len(p.notifications) != 1 {
				t.Fatal(calls, p.notifications)
			}
			got := p.notifications[0]
			if got.Social != tc.wantSocial || got.SenderName != tc.wantName || !got.Silent || got.Group != "chat" {
				t.Fatal(got)
			}
			if tc.wantSocial && !bytes.Equal(got.SenderAvatar, tc.sender.Avatar) {
				t.Fatal(got)
			}
			if !tc.wantSocial && len(got.SenderAvatar) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestServiceOptionFallbacks(t *testing.T) {
	p := &optionPlatform{Platform: testsupport.New()}
	a := &Adapter{session: host.New(p)}
	calls := 0
	a.ShowNotification(&backend.Notification{ID: "n", Title: "Title", Subtitle: "Sub", Body: "Body", Silent: true, Image: []byte{1}, Sender: &backend.NotificationSender{ID: "sender", Name: "Sender", Avatar: []byte{2}}}, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	a.Dialogs().ShowMessageBox(nil, &backend.MessageBoxOptions{Message: "Message", Detail: "Detail", CheckboxLabel: "Remember"}, func(r backend.MessageBoxResult, err error) {
		calls++
		if !r.CheckboxChecked {
			t.Fatal("checkbox result lost")
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	first := a.Power().KeepAwake(false, "work")
	second := a.Power().KeepAwake(true, "display")
	drain(t, a)
	if calls != 2 || len(p.notifications) != 1 || p.notifications[0].Body != "Sub\nBody" || !p.notifications[0].Silent || p.notifications[0].SenderName != "Sender" || !bytes.Equal(p.notifications[0].Image, []byte{1}) || len(p.prompts) != 1 || p.prompts[0].Detail != "Detail" || p.choice.Label != "Remember" || len(p.Requests) != 1 || !p.Requests[0].On || a.serviceError != nil {
		t.Fatal(calls, p.notifications, p.prompts, p.Requests, a.serviceError)
	}
	first()
	first()
	drain(t, a)
	if len(p.sleepReasons) != 1 || p.sleepReasons[0] != "work" || p.sleepReleased != 1 {
		t.Fatal(p.sleepReasons, p.sleepReleased)
	}
	if a.awake != 1 || len(p.Requests) != 1 {
		t.Fatal(a.awake, p.Requests)
	}
	second()
	drain(t, a)
	drain(t, a)
	if a.awake != 0 || len(p.Requests) != 2 || p.Requests[1].On {
		t.Fatal(a.awake, p.Requests)
	}
	value, err := a.NewTray("", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := value.(*tray)
	if err := tr.SetImage(pngIcon(t), true); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ title, tip, want string }{{"Title", "", "Title"}, {"Title", "Tip", "Title - Tip"}, {"", "Tip", "Tip"}, {"", "", ""}} {
		tr.SetToolTip(v.tip)
		tr.SetTitle(v.title)
		if got := p.Status[tr.id].Tooltip; got != v.want {
			t.Fatal(got, v.want)
		}
	}
	w := &window{a: a, id: 7}
	a.windows = []*window{w}
	w.SetMenu(menu(1, "One"))
	w.SetAutoHideMenu(true)
	a.PopupMenu(menu(2, "Two"), w, nil)
	if !reflect.DeepEqual(p.menuIDs, []int{7}) || !reflect.DeepEqual(p.visibleIDs, []int{7}) || !reflect.DeepEqual(p.popupIDs, []int{7}) {
		t.Fatal(p.menuIDs, p.visibleIDs, p.popupIDs)
	}
}
func TestWebOptionsAndSubWindowStore(t *testing.T) {
	a, p, _ := adapterServices()
	calls := 0
	a.App().ClearBrowsingData(nil, 0, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	if len(p.Calls) != 0 || calls != 1 {
		t.Fatal(p.Calls, calls)
	}
	main := &window{a: a}
	sub := &window{a: a, id: 7, handler: &windowEvents{}, opts: backend.WindowOptions{Surface: true}}
	a.windows = []*window{main, sub}
	child, err := sub.NewWebView(&backend.WindowOptions{}, sub.handler)
	if err != nil {
		t.Fatal(err)
	}
	v := child.(*webView)
	a.App().SetCookie(nil, backend.Cookie{Name: "n", Value: "v", Domain: "example.test", SameSite: "Strict"}, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	a.App().ClearBrowsingData(nil, backend.SiteData(1), func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	v.PrintToPDF(backend.PDFOptions{Landscape: true, PageWidth: 8, MarginTop: 1, Background: true}, func(b []byte, err error) {
		calls++
		if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
			t.Fatal(string(b), err)
		}
	})
	if calls != 4 || p.Cookie.Name != "n" || p.Cookie.SameSite != "Strict" || p.Web[v.id].WindowID != 7 || p.PDF.Width != 11 || p.PDF.Height != 8 || p.PDF.MarginTop != 1 || !p.PDF.Background {
		t.Fatal(calls, p.Cookie)
	}
	found := false
	for _, c := range p.Calls {
		if c.Name == "clear-cookies" {
			found = c.ID == v.id
		}
	}
	if !found {
		t.Fatal("sub-window web store not cleared", p.Calls)
	}
}
func TestCustomDataDragBetweenWindows(t *testing.T) {
	for _, format := range []transfer.Format{transfer.HTML, "application/x-example"} {
		t.Run(string(format), func(t *testing.T) {
			a, source, p, _ := capabilityWindow(t)
			h := &capabilityEvents{}
			target := &window{a: a, id: 7, handler: h}
			a.windows = append(a.windows, target)
			target.SetDropFormats([]transfer.Format{format})
			var dropped transfer.Data
			h.onSurface = func(e backend.SurfaceEvent) bool {
				if e.Drag != nil {
					if !reflect.DeepEqual(e.Drag.Offer.Formats, []transfer.Format{format}) {
						t.Fatal("synthetic text exposed", e.Drag.Offer.Formats)
					}
					e.Drag.Operation = transfer.Copy
					e.Drag.Formats = []transfer.Format{format}
					if e.Kind == backend.DataDrop {
						dropped = e.Drag.Data
					}
				}
				return true
			}
			source.StartDataDrag(backend.DragRequest{Data: transfer.New(transfer.NewItem(transfer.Bytes(format, []byte("custom payload")))), Operations: transfer.Copy})
			if p.Drag.Text != "" || len(p.Drag.Entries) != 1 || p.Drag.Entries[0].Type != string(format) || source.dragState.syntheticText || a.dragSource != source {
				t.Fatal(p.Drag)
			}
			for _, kind := range []host.EventKind{host.DragEnter, host.DragMove, host.DragDrop} {
				if err := a.Event(a.session, host.Event{Kind: kind, WindowID: 7, Drag: host.Drag{Text: p.Drag.Text, Entries: p.Drag.Entries}}); err != nil {
					t.Fatal(err)
				}
			}
			b, err := dropped.Read(format)
			if err != nil || string(b) != "custom payload" {
				t.Fatal(string(b), err)
			}
			_ = a.Event(a.session, host.Event{Kind: host.DragEnd})
			if len(source.dragState.sourceData.Formats()) != 0 || source.dragState.syntheticText {
				t.Fatal("drag data retained after end")
			}
			called := false
			source.StartDataDrag(backend.DragRequest{Done: func(r transfer.Result) {
				called = true
				if !errors.Is(r.Err, backend.ErrUnsupported) {
					t.Fatal(r)
				}
			}})
			if !called {
				t.Fatal("empty drag accepted")
			}
		})
	}
}

type notificationPlatform struct {
	*testsupport.Platform
	clears int
}

func (p *notificationPlatform) ParseNotificationResponse(uri string) (string, bool, error) {
	if uri == "notification://click" {
		return "old-run", true, nil
	}
	return "", false, nil
}
func (p *notificationPlatform) DismissAllNotifications() error { p.clears++; return p.Err }
func TestNotificationColdStartAndDismissAcrossRuns(t *testing.T) {
	p := &notificationPlatform{Platform: testsupport.New()}
	p.Initial = "notification://click"
	h := &appEvents{}
	a := &Adapter{session: host.New(p), handler: h}
	a.watchDeepLinks()
	p.URLWatch("demo://normal")
	drain(t, a)
	if !reflect.DeepEqual(h.notificationClicks, []string{"old-run"}) || !reflect.DeepEqual(h.urls, []string{"demo://normal"}) {
		t.Fatal(h)
	}
	a.RemoveAllNotifications()
	drain(t, a)
	if p.clears != 1 {
		t.Fatal(p.clears)
	}
	a.closed = true
	p.URLWatch("notification://click")
	drain(t, a)
	if len(h.notificationClicks) != 1 {
		t.Fatal("late click after shutdown")
	}
}

type blockingMenuPlatform struct {
	*testsupport.Platform
	onMenuClose func(string)
	onPopup     func(windowID int, items []services.MenuItem)
	stepFn      func() error
}

func (p *blockingMenuPlatform) WatchMenuClose(fn func(string)) { p.onMenuClose = fn }
func (p *blockingMenuPlatform) PopupMenu(windowID int, items []services.MenuItem, x, y int, pos bool) error {
	if err := p.Platform.PopupMenu(windowID, items, x, y, pos); err != nil {
		return err
	}
	if p.onPopup != nil {
		p.onPopup(windowID, items)
	}
	return nil
}
func (p *blockingMenuPlatform) StepEvent() error {
	if p.stepFn != nil {
		return p.stepFn()
	}
	return nil
}

func TestBlockingPopupMenuKeepsEphemeralMenuAliveAcrossGCAndDismissal(t *testing.T) {
	p := &blockingMenuPlatform{Platform: testsupport.New()}
	h := &appEvents{}
	a := &Adapter{session: host.New(p), device: &leaseDevice{}, handler: h}
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	wh := &windowEvents{}
	w := &window{a: a, id: 4, handler: wh, opts: backend.WindowOptions{Surface: true}, visible: true}
	a.windows = []*window{w}
	if err := a.session.Dispatch(host.Event{Kind: host.SurfaceCreated, WindowID: 4, Surface: host.Surface{Width: 400, Height: 300, Scale: 2}}); err != nil {
		t.Fatal(err)
	}

	// Simulate mygo/menu.go:395 keeping an ephemeral menu alive on the stack
	// via runtime.KeepAlive(m) while menuItems.byID holds only a weak pointer.
	type ephemeralItem struct{ label string }
	var weakItem weak.Pointer[ephemeralItem]
	var clickedWhileAlive bool
	var framesDuringPopup int
	stepCalls := 0

	wh.onFrame = func() { framesDuringPopup++ }
	p.stepFn = func() error {
		stepCalls++
		switch stepCalls {
		case 1:
			// Force multiple GC cycles and render a frame while the popup is open.
			runtime.GC()
			runtime.GC()
			if err := a.session.RequestFrame(); err != nil {
				return err
			}
			return a.session.Dispatch(host.Event{Kind: host.Wake})
		case 2:
			// Unrelated window dismissal must not abort window 4's popup.
			p.onMenuClose("main")
			return a.session.Dispatch(host.Event{Kind: host.Wake})
		case 3:
			// Click the popup item on window 4.
			p.MenuClick("72")
			return a.session.Dispatch(host.Event{Kind: host.Wake})
		default:
			return a.session.Dispatch(host.Event{Kind: host.Wake})
		}
	}

	func() {
		item := &ephemeralItem{label: "From GitHub..."}
		weakItem = weak.Make(item)
		wh.onMenuClick = func(id int) {
			if id == 72 && weakItem.Value() != nil {
				clickedWhileAlive = true
			}
		}
		a.PopupMenu(menu(72, item.label), w, &backend.Point{X: 10, Y: 20})
		runtime.KeepAlive(item)
	}()

	if !clickedWhileAlive || !reflect.DeepEqual(wh.menu, []int{72}) {
		t.Fatalf("clickedWhileAlive=%t menu=%v want true [72]", clickedWhileAlive, wh.menu)
	}
	if framesDuringPopup == 0 {
		t.Fatal("expected native frames to pump while popup menu is open")
	}

	// Dismissing without clicking an item must unwind PopupMenu without invoking MenuItemClicked.
	stepCalls = 0
	p.stepFn = func() error {
		stepCalls++
		if stepCalls == 1 {
			p.onMenuClose("4")
		}
		return a.session.Dispatch(host.Event{Kind: host.Wake})
	}
	a.PopupMenu(menu(73, "Dismissed"), w, &backend.Point{X: 10, Y: 20})
	if !reflect.DeepEqual(wh.menu, []int{72}) {
		t.Fatalf("dismissed popup unexpectedly clicked: %v", wh.menu)
	}

	// Closing the owning sub-window while a popup is open must also unwind without deadlock.
	stepCalls = 0
	p.stepFn = func() error {
		stepCalls++
		if stepCalls == 1 {
			w.Close()
		}
		return a.session.Dispatch(host.Event{Kind: host.Wake})
	}
	a.PopupMenu(menu(74, "WindowClosed"), w, &backend.Point{X: 10, Y: 20})
	if !w.closed || !reflect.DeepEqual(wh.menu, []int{72}) {
		t.Fatalf("closed=%t menu=%v", w.closed, wh.menu)
	}
}
