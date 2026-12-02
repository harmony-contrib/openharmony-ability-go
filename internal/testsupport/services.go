// Package testsupport supplies a recording platform for adapter contract tests.
// It is never imported by production adapters.
package testsupport

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"os"
	"slices"
	"sync"
)

type Base struct{ host.Platform }

func (*Base) Wake() error                       { return nil }
func (*Base) SetTextInput(host.TextState) error { return nil }

type Call struct {
	Name, ID, Text string
	Bounds         services.Bounds
	On             bool
	Number         float64
}
type Platform struct {
	SecretMu                    sync.Mutex
	SecretValues                map[string][]byte
	Audio                       *AudioStream
	SampleRate, Channels, Sound int
	DropEnabled                 bool
	DropOperation               int
	Drag                        services.DragData
	AccessNodes                 []services.AccessibilityNode
	WindowAccessNodes           map[int][]services.AccessibilityNode
	Announcements               []string
	Assertive                   []bool
	Back, Forward               bool

	PendingURLs []string
	Base
	services.System
	Config                host.Configuration
	DeviceKind            string
	WindowInsets          map[int]host.Insets
	BackAvailable         bool
	BackAvailableCalls    []bool
	Haptics               []string
	Battery               services.BatteryStatus
	BatteryErr            error
	SystemBarStyle        string
	SystemBarHidden       bool
	SystemBarWindow       int
	SystemBarCalls        int
	Orientations          uint32
	OrientationCalls      int
	Shared                []services.ShareRequest
	ShareErr              error
	ChooseFilesResult     []string
	CameraOpener          func(services.CameraOptions) (services.CameraSession, error)
	CameraOpened          []services.CameraOptions
	PluginHandlers        map[string]services.PluginHandler
	PluginEventWatch      func(plugin, name string, data []byte)
	Err                   error
	Requests              []services.WindowRequest
	CursorImages          []services.CursorImage
	Icon                  []byte
	IconWidth, IconHeight int
	Autostart             bool
	Initial               string
	InitialReads          int
	URLWatch              func(string)
	MenuClick, MenuOpen   func(string)
	Menubar               []services.MenuItem
	Popup                 []services.MenuItem
	MenuVisible           bool
	Status                map[string]services.StatusItemSpec
	StatusClick           func(string)
	StatusMenu            func(string, string)
	Shortcuts             map[string]bool
	Shortcut              func(string)
	Web                   map[string]services.WebViewSpec
	WebCallbacks          map[string]services.WebViewCallbacks
	Protocols             map[string]services.WebViewProtocolHandler
	Calls                 []Call
	ScriptResult          string
	Cookies               []services.WebViewCookie
	Cookie                services.WebViewCookie
	Viewport              services.WebViewViewport
	PDF                   services.WebViewPDFOptions
	Zoom                  float64
	NavTabsWindow         int
	NavTabs               []services.NavigationTab
	NavSelected           int
	NavTabsClosed         int
	NavBarItems           map[int][]services.NavigationBarItem
	NavStacks             map[int][]services.NavigationStackScreen
	NavShowRootBar        map[int]bool
	NavPushed             []NavPushCall
	NavPopped             []int
	NavCallbacks          services.NavigationCallbacks
}

type NavPushCall struct {
	Parent, Child int
	Title         string
	Animated      bool
}

func New() *Platform {
	return &Platform{WindowInsets: map[int]host.Insets{}, Status: map[string]services.StatusItemSpec{}, Shortcuts: map[string]bool{}, Web: map[string]services.WebViewSpec{}, WebCallbacks: map[string]services.WebViewCallbacks{}, Protocols: map[string]services.WebViewProtocolHandler{}, Zoom: 1}
}
func (p *Platform) Insets(windowID int) host.Insets {
	if p.WindowInsets == nil {
		return host.Insets{}
	}
	return p.WindowInsets[windowID]
}
func (p *Platform) SetBackAvailable(on bool) {
	p.BackAvailable = on
	p.BackAvailableCalls = append(p.BackAvailableCalls, on)
}
func (p *Platform) PlayHaptic(kind string) error {
	p.Haptics = append(p.Haptics, kind)
	return p.Err
}
func (p *Platform) BatteryStatus() (services.BatteryStatus, error) {
	if p.BatteryErr != nil {
		return services.BatteryStatus{Level: -1}, p.BatteryErr
	}
	return p.Battery, p.Err
}
func (p *Platform) SetSystemBars(windowID int, style string, hidden bool) error {
	p.SystemBarWindow = windowID
	p.SystemBarStyle = style
	p.SystemBarHidden = hidden
	p.SystemBarCalls++
	return p.Err
}
func (p *Platform) SetOrientations(mask uint32) error {
	p.Orientations = mask
	p.OrientationCalls++
	return p.Err
}
func (p *Platform) Share(req services.ShareRequest) error {
	p.Shared = append(p.Shared, req)
	if p.ShareErr != nil {
		return p.ShareErr
	}
	return p.Err
}
func (p *Platform) ChooseFiles(d services.FileDialog) ([]string, error) {
	p.Calls = append(p.Calls, Call{Name: "choose-files:" + d.Kind, Text: d.SuggestedName})
	if p.Err != nil {
		return nil, p.Err
	}
	return slices.Clone(p.ChooseFilesResult), nil
}
func (p *Platform) Configuration() host.Configuration { return p.Config }
func (p *Platform) WindowOperation(r services.WindowRequest) error {
	p.Requests = append(p.Requests, r)
	return p.Err
}
func (p *Platform) SetWindowIcon(b []byte, w, h int) error {
	p.Icon = append([]byte(nil), b...)
	p.IconWidth, p.IconHeight = w, h
	return p.Err
}
func (p *Platform) SetAutostart(on bool) error {
	if p.Err == nil {
		p.Autostart = on
	}
	return p.Err
}
func (p *Platform) AutostartEnabled() (bool, error) { return p.Autostart, p.Err }
func (p *Platform) InitialURL() (string, error)     { p.InitialReads++; return p.Initial, p.Err }
func (p *Platform) LatestURL() (string, error)      { return p.Initial, p.Err }
func (p *Platform) WatchOpenURL(fn func(string)) {
	p.URLWatch = fn
	if fn != nil {
		for _, u := range p.PendingURLs {
			fn(u)
		}
		p.PendingURLs = nil
	}
}
func (p *Platform) SetMenubarItems(_ int, m []services.MenuItem) error { p.Menubar = m; return p.Err }
func (p *Platform) SetMenubarVisible(_ int, on bool) error             { p.MenuVisible = on; return p.Err }
func (p *Platform) PopupMenu(_ int, m []services.MenuItem, x, y int, position bool) error {
	p.Popup = m
	p.Calls = append(p.Calls, Call{Name: "popup", Bounds: services.Bounds{X: x, Y: y}, On: position})
	return p.Err
}
func (p *Platform) ExecutePredefinedMenu(action string) error {
	p.Calls = append(p.Calls, Call{Name: "predefined", Text: action})
	return p.Err
}
func (p *Platform) WatchMenu(click, open func(string)) { p.MenuClick, p.MenuOpen = click, open }
func (p *Platform) AddStatusItem(s services.StatusItemSpec) error {
	if p.Err != nil {
		return p.Err
	}
	p.Status[s.ID] = s
	return nil
}
func (p *Platform) UpdateStatusItemIcon(id string, b []byte, w, h int) error {
	s := p.Status[id]
	s.IconRGBA = append([]byte(nil), b...)
	s.Width, s.Height = w, h
	p.Status[id] = s
	return p.Err
}
func (p *Platform) UpdateStatusItemTooltip(id, tip string) error {
	s := p.Status[id]
	s.Tooltip = tip
	p.Status[id] = s
	return p.Err
}
func (p *Platform) UpdateStatusItemMenu(id string, m []services.MenuItem) error {
	s := p.Status[id]
	s.Menu = m
	p.Status[id] = s
	return p.Err
}
func (p *Platform) RemoveStatusItem(id string) error {
	delete(p.Status, id)
	p.Calls = append(p.Calls, Call{Name: "remove-status", ID: id})
	return p.Err
}
func (p *Platform) WatchStatusItems(click func(string), menu func(string, string)) {
	p.StatusClick, p.StatusMenu = click, menu
}
func (p *Platform) RegisterShortcut(v string) error {
	if p.Err != nil {
		return p.Err
	}
	p.Shortcuts[v] = true
	return nil
}
func (p *Platform) UnregisterShortcut(v string) error {
	if p.Err != nil {
		return p.Err
	}
	delete(p.Shortcuts, v)
	return nil
}
func (p *Platform) IsShortcutRegistered(v string) (bool, error) { return p.Shortcuts[v], p.Err }
func (p *Platform) UnregisterAllShortcuts() error               { clear(p.Shortcuts); return p.Err }
func (p *Platform) WatchShortcuts(fn func(string))              { p.Shortcut = fn }
func (p *Platform) CreateWebView(s services.WebViewSpec) error {
	if p.Err != nil {
		return p.Err
	}
	p.Web[s.ID] = s
	return nil
}
func (p *Platform) RemoveWebView(id string) error {
	delete(p.Web, id)
	p.Calls = append(p.Calls, Call{Name: "remove-web", ID: id})
	return p.Err
}
func (p *Platform) SetWebViewBounds(id string, b services.Bounds) error {
	s := p.Web[id]
	s.Bounds = b
	p.Web[id] = s
	return p.Err
}
func (p *Platform) SetWebViewVisible(id string, on bool) error {
	s := p.Web[id]
	s.Visible = on
	p.Web[id] = s
	return p.Err
}
func (p *Platform) call(name, id, text string) error {
	p.Calls = append(p.Calls, Call{Name: name, ID: id, Text: text})
	return p.Err
}
func (p *Platform) WebViewLoadURL(id, u string) error  { return p.call("url", id, u) }
func (p *Platform) WebViewLoadHTML(id, h string) error { return p.call("html", id, h) }
func (p *Platform) WebViewReload(id string) error      { return p.call("reload", id, "") }
func (p *Platform) WebViewEvaluateScript(id, script string) (string, error) {
	return p.ScriptResult, p.call("eval", id, script)
}
func (p *Platform) WebViewZoom(id string) (float64, error) { return p.Zoom, p.Err }
func (p *Platform) SetWebViewZoom(id string, z float64) error {
	p.Zoom = z
	return p.call("zoom", id, fmt.Sprint(z))
}
func (p *Platform) SetWebViewUserAgent(id, u string) error       { return p.call("agent", id, u) }
func (p *Platform) SetWebViewBackgroundColor(id, c string) error { return p.call("color", id, c) }
func (p *Platform) WebViewOpenDevTools(id string) error          { return p.call("devtools", id, "") }
func (p *Platform) WebViewPrint(id, path string) error           { return p.call("print", id, path) }
func (p *Platform) DeviceType() string {
	if p.DeviceKind != "" {
		return p.DeviceKind
	}
	return "default"
}
func (p *Platform) IsDesktop() bool {
	return p.DeviceKind == "2in1" || p.DeviceKind == "pc"
}
func (p *Platform) WebViewCreatePDF(id, path string, options services.WebViewPDFOptions) error {
	p.PDF = options
	if p.Err != nil {
		return p.Err
	}
	return os.WriteFile(path, []byte("%PDF-1.7\n"), 0600)
}
func (p *Platform) WebViewCaptureScreenshot(id string) ([]byte, error) { return []byte("png"), p.Err }
func (p *Platform) WebViewCookies(id, u string) ([]services.WebViewCookie, error) {
	return p.Cookies, p.call("cookies", id, u)
}
func (p *Platform) SetWebViewCookie(id, u string, c services.WebViewCookie) error {
	p.Cookie = c
	return p.call("set-cookie", id, u)
}
func (p *Platform) DeleteWebViewCookie(id, u string, c services.WebViewCookie) error {
	p.Cookie = c
	return p.call("delete-cookie", id, u)
}
func (p *Platform) ClearWebViewBrowsingData(id string) error      { return p.call("clear-data", id, "") }
func (p *Platform) DeclareWebViewScheme(s string, _ uint32) error { return p.call("declare", s, "") }
func (p *Platform) BindWebViewProtocol(id, s string, h services.WebViewProtocolHandler) error {
	p.Protocols[id+":"+s] = h
	return p.call("bind", id, s)
}
func (p *Platform) WatchWebView(id string, c services.WebViewCallbacks) { p.WebCallbacks[id] = c }

func (p *Platform) SetSecret(service, account string, b []byte) error {
	p.SecretMu.Lock()
	defer p.SecretMu.Unlock()
	if p.Err != nil {
		return p.Err
	}
	if p.SecretValues == nil {
		p.SecretValues = make(map[string][]byte)
	}
	p.SecretValues[service+"\x00"+account] = slices.Clone(b)
	return nil
}
func (p *Platform) Secret(service, account string) ([]byte, error) {
	p.SecretMu.Lock()
	defer p.SecretMu.Unlock()
	if p.Err != nil {
		return nil, p.Err
	}
	b, ok := p.SecretValues[service+"\x00"+account]
	if !ok {
		return nil, services.ErrSecretNotFound
	}
	return slices.Clone(b), nil
}
func (p *Platform) DeleteSecret(service, account string) error {
	p.SecretMu.Lock()
	defer p.SecretMu.Unlock()
	if p.Err != nil {
		return p.Err
	}
	delete(p.SecretValues, service+"\x00"+account)
	return nil
}

type AudioStream struct {
	Samples []float32
	Closed  bool
	Err     error
}

func (s *AudioStream) Write(b []float32) error {
	if s.Closed {
		return host.ErrClosed
	}
	s.Samples = append(s.Samples, b...)
	return s.Err
}
func (s *AudioStream) Close() error { s.Closed = true; return s.Err }
func (p *Platform) OpenAudioStream(rate, channels int) (services.AudioStream, error) {
	p.SampleRate, p.Channels = rate, channels
	if p.Err != nil {
		return nil, p.Err
	}
	p.Audio = new(AudioStream)
	return p.Audio, nil
}
func (p *Platform) PlaySystemSound(kind int) error    { p.Sound = kind; return p.Err }
func (p *Platform) SetDropEnabled(enabled bool) error { p.DropEnabled = enabled; return p.Err }
func (p *Platform) SetDropOperation(op int) error     { p.DropOperation = op; return p.Err }
func (p *Platform) StartDrag(data services.DragData) error {
	p.Drag = data
	p.Drag.PreviewRGBA = slices.Clone(data.PreviewRGBA)
	p.Drag.URIs = slices.Clone(data.URIs)
	return p.Err
}
func (p *Platform) UpdateAccessibilityTree(windowID int, nodes []services.AccessibilityNode) error {
	if p.Err != nil {
		return p.Err
	}
	copied := slices.Clone(nodes)
	for i := range copied {
		copied[i].ChildIDs = slices.Clone(nodes[i].ChildIDs)
	}
	if p.WindowAccessNodes == nil {
		p.WindowAccessNodes = map[int][]services.AccessibilityNode{}
	}
	if len(copied) == 0 {
		delete(p.WindowAccessNodes, windowID)
	} else {
		p.WindowAccessNodes[windowID] = copied
	}
	if windowID == 0 {
		p.AccessNodes = copied
	}
	return nil
}
func (p *Platform) AnnounceAccessibility(text string, assertive bool) error {
	p.Announcements = append(p.Announcements, text)
	p.Assertive = append(p.Assertive, assertive)
	return p.Err
}
func (p *Platform) WebViewGoBack(id string) error {
	p.Calls = append(p.Calls, Call{Name: "back", ID: id})
	return p.Err
}
func (p *Platform) WebViewGoForward(id string) error {
	p.Calls = append(p.Calls, Call{Name: "forward", ID: id})
	return p.Err
}
func (p *Platform) WebViewStopLoading(id string) error {
	p.Calls = append(p.Calls, Call{Name: "stop", ID: id})
	return p.Err
}
func (p *Platform) WebViewCanGoBack(id string) (bool, error) {
	p.Calls = append(p.Calls, Call{Name: "can-back", ID: id})
	return p.Back, p.Err
}
func (p *Platform) WebViewCanGoForward(id string) (bool, error) {
	p.Calls = append(p.Calls, Call{Name: "can-forward", ID: id})
	return p.Forward, p.Err
}

func (p *Platform) ClearWebViewCookies(id string) error { return p.call("clear-cookies", id, "") }

func (p *Platform) SetWebViewViewport(id string, v services.WebViewViewport) error {
	p.Viewport = v
	return p.call("viewport", id, "")
}

func (p *Platform) SetWebViewPointerEvents(id string, enabled bool) error {
	p.Calls = append(p.Calls, Call{Name: "web-pointer", ID: id})
	return p.Err
}

func (p *Platform) FocusWebView(id string) error {
	p.Calls = append(p.Calls, Call{Name: "web-focus", ID: id})
	return p.Err
}

func (p *Platform) SetCursorImage(image services.CursorImage) error {
	image.RGBA = append([]byte(nil), image.RGBA...)
	p.CursorImages = append(p.CursorImages, image)
	return p.Err
}

func (p *Platform) OpenCamera(opts services.CameraOptions) (services.CameraSession, error) {
	p.CameraOpened = append(p.CameraOpened, opts)
	if p.Err != nil {
		return nil, p.Err
	}
	if p.CameraOpener != nil {
		return p.CameraOpener(opts)
	}
	return nil, host.ErrUnsupported
}

func (p *Platform) CallPlugin(plugin, method string, args []byte) ([]byte, error) {
	if p.PluginHandlers != nil {
		if h := p.PluginHandlers[plugin]; h != nil {
			return h.Call(method, args)
		}
	}
	return nil, host.ErrUnsupported
}

func (p *Platform) WatchPluginEvents(fn func(plugin, name string, data []byte)) {
	p.PluginEventWatch = fn
}

func (p *Platform) EmitPluginEvent(plugin, name string, data []byte) {
	if p.PluginEventWatch != nil {
		p.PluginEventWatch(plugin, name, data)
	}
}

func (p *Platform) SetTabs(windowID int, tabs []services.NavigationTab, selected int) error {
	p.NavTabsWindow = windowID
	p.NavTabs = append([]services.NavigationTab(nil), tabs...)
	p.NavSelected = selected
	return p.Err
}

func (p *Platform) SelectTab(windowID, index int) error {
	p.NavTabsWindow = windowID
	p.NavSelected = index
	return p.Err
}

func (p *Platform) SetTabBadge(windowID, index int, badge string) error {
	if index >= 0 && index < len(p.NavTabs) {
		p.NavTabs[index].Badge = badge
	}
	return p.Err
}

func (p *Platform) SetTabTitle(windowID, index int, title string) error {
	if index >= 0 && index < len(p.NavTabs) {
		p.NavTabs[index].Title = title
	}
	return p.Err
}

func (p *Platform) CloseTabs(windowID int) error {
	p.NavTabsClosed++
	p.NavTabs = nil
	p.NavSelected = 0
	return p.Err
}

func (p *Platform) SetBarItems(windowID int, items []services.NavigationBarItem) error {
	if p.NavBarItems == nil {
		p.NavBarItems = map[int][]services.NavigationBarItem{}
	}
	p.NavBarItems[windowID] = append([]services.NavigationBarItem(nil), items...)
	return p.Err
}

func (p *Platform) SetStack(windowID int, screens []services.NavigationStackScreen, showRootBar bool) error {
	if p.NavStacks == nil {
		p.NavStacks = map[int][]services.NavigationStackScreen{}
	}
	if p.NavShowRootBar == nil {
		p.NavShowRootBar = map[int]bool{}
	}
	p.NavStacks[windowID] = append([]services.NavigationStackScreen(nil), screens...)
	p.NavShowRootBar[windowID] = showRootBar
	return p.Err
}

func (p *Platform) PushWindow(parentWindowID, childWindowID int, title string, animated bool) error {
	p.NavPushed = append(p.NavPushed, NavPushCall{
		Parent:   parentWindowID,
		Child:    childWindowID,
		Title:    title,
		Animated: animated,
	})
	return p.Err
}

func (p *Platform) PopWindow(windowID int, animated bool) error {
	p.NavPopped = append(p.NavPopped, windowID)
	return p.Err
}

func (p *Platform) WatchNavigation(callbacks services.NavigationCallbacks) {
	p.NavCallbacks = callbacks
}

func (p *Platform) TriggerNavTabSelected(windowID, index int) {
	if p.NavCallbacks.TabSelected != nil {
		p.NavCallbacks.TabSelected(windowID, index)
	}
}

func (p *Platform) TriggerNavWindowPopped(windowID int) {
	if p.NavCallbacks.WindowPopped != nil {
		p.NavCallbacks.WindowPopped(windowID)
	}
}

func (p *Platform) TriggerNavStackPopped(windowID, toDepth int) {
	if p.NavCallbacks.StackPopped != nil {
		p.NavCallbacks.StackPopped(windowID, toDepth)
	}
}

func (p *Platform) TriggerNavBarItemClicked(windowID, itemID int) {
	if p.NavCallbacks.BarItemClicked != nil {
		p.NavCallbacks.BarItemClicked(windowID, itemID)
	}
}

var _ services.Navigation = (*Platform)(nil)
