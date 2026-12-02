package services

import (
	"context"
	"errors"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"io"
	"time"
)

// Optional plugin contracts are separate from System so clients can opt in to
// capabilities independently. Unless stated otherwise, methods and watchers
// belong to the host executor;
// watch callbacks are delivered there serially. Passing nil removes a watcher;
// WatchWebView uses an empty WebViewCallbacks value.
type Autostart interface {
	SetAutostart(enabled bool) error
	AutostartEnabled() (bool, error)
}
type AccessibilityState struct {
	FontScale                                  float64
	Enabled, TouchExploreEnabled, ReduceMotion bool
}
type Accessibility interface {
	AccessibilityState() (AccessibilityState, error)
}
type DeepLink interface {
	InitialURL() (string, error)
	LatestURL() (string, error)
	WatchOpenURL(fn func(string))
}
type MenuItem struct {
	ID, Title        string
	Enabled, Checked bool
	// Checkable preserves checkbox presentation while Checked is false.
	Checkable, Separator   bool
	Shortcut, Icon, Action string
	Children               []MenuItem
}
type Menu interface {
	SetMenubarItems(windowID int, items []MenuItem) error
	SetMenubarVisible(windowID int, visible bool) error
	PopupMenu(windowID int, items []MenuItem, x, y int, hasPosition bool) error
	ExecutePredefinedMenu(action string) error
	WatchMenu(onClick func(id string), onOpen func(id string))
}

// MenuCloseWatcher reports popup menu dismissals so blocking context menu
// loops can unwind when the user dismisses a menu without choosing an item.
type MenuCloseWatcher interface {
	WatchMenuClose(onClose func(windowID string))
}

// Statusbar currently supports one application item and square RGBA icons.
// Unsupported item shapes/options return host.ErrUnsupported.
type StatusItemSpec struct {
	ID            string
	IconRGBA      []byte
	Width, Height int
	Tooltip       string
	Menu          []MenuItem
}
type Statusbar interface {
	AddStatusItem(spec StatusItemSpec) error
	UpdateStatusItemIcon(id string, rgba []byte, width, height int) error
	UpdateStatusItemTooltip(id, tooltip string) error
	UpdateStatusItemMenu(id string, items []MenuItem) error
	RemoveStatusItem(id string) error
	WatchStatusItems(onIconClick func(id string), onMenuClick func(id, menuID string))
}

// IsShortcutRegistered reports registrations accepted through this instance.
// The C plugin provides no system-wide query.
type GlobalShortcut interface {
	RegisterShortcut(shortcut string) error
	UnregisterShortcut(shortcut string) error
	IsShortcutRegistered(shortcut string) (bool, error)
	UnregisterAllShortcuts() error
	WatchShortcuts(fn func(shortcut string))
}

// Scheme option bits used by the pinned ArkWeb protocol contract.
const (
	WebSchemeStandard     uint32 = 1 << 0
	WebSchemeSecure       uint32 = 1 << 3
	WebSchemeCORSEnabled  uint32 = 1 << 4
	WebSchemeFetchEnabled uint32 = 1 << 6
)

type WebViewSpec struct {
	// InitializationScripts run before page scripts. Strings are copied by the driver.
	InitializationScripts                            []string
	ID                                               string
	WindowID                                         int
	Bounds                                           Bounds
	URL, HTML, UserAgent, BackgroundColor            string
	Visible, JavaScriptEnabled, DevTools, DOMStorage bool
	Incognito                                        bool
	Embedded                                         bool
	Underlay                                         bool
}

// WebViewCookie contains the attributes exposed by the native cookie store.
type WebViewCookie struct {
	Name, Value, Domain, Path, SameSite string
	Secure, HTTPOnly                    bool
	Expires                             time.Time
	MaxAge                              int // seconds; negative deletes the cookie
}

// WebViewPointer describes a passive press in component-local DIPs. Modifiers
// use Shift=1, Ctrl=2, Alt=4; the public ArkUI pointer API does not report Super.
type WebViewPointer struct {
	X, Y      float64
	Button    int
	Modifiers uint32
}

// WebViewPointerInput opts into pointer notifications without changing creation.
type WebViewPointerInput interface {
	SetWebViewPointerEvents(id string, enabled bool) error
}

// SurfaceFocus returns keyboard focus to a window's mounted native surface.
// Success means that the UI-thread focus operation has completed. It does not
// raise the window, create a mount, or synthesize a keyboard event.
type SurfaceFocus interface {
	FocusSurface(windowID int) error
}

type WebViewKeyEvent struct {
	Kind                   string
	Key, Code              string
	KeyCode                int32
	Shift, Ctrl, Alt, Meta bool
	Repeat                 bool
}

type WebViewSSLError struct {
	RequestID   string
	URL         string
	ErrorName   string
	ErrorCode   int32
	IsMainFrame bool
	CertDER     []byte
}

// Callbacks are notifications on the session executor. Navigation is allowed;
// native new-window and download decisions retain their conservative defaults.
type WebViewCallbacks struct {
	PointerDown                          func(WebViewPointer)
	PageBegin, PageEnd                   func(url string)
	TitleChange                          func(title string)
	LoadError                            func(url string, code int, description string)
	KeyEvent                             func(WebViewKeyEvent)
	Drop                                 func(x, y float64, paths []string)
	Navigation, NewWindow, DownloadStart func(url string)
	WillNavigate                         func(url string) bool
	NewWindowFull                        func(targetURL string, isAlert, isUserTrigger bool)
	DownloadStartFull                    func(url, tempPath, suggestedName, downloadID string) bool
	DownloadEnd                          func(url, path string, success bool)
	PrintState                           func(state, message string)
	AudioState                           func(playing bool)
	WindowExit                           func()
	RenderExited                         func(reason string, code int)
	PermissionRequest                    func(requestID, origin string, resources []string)
	HTTPAuthRequest                      func(requestID, host, realm string)
	SSLError                             func(WebViewSSLError)
}

// Requests own their copied headers. Upload is a pull reader, valid until the
// handler finishes; Body remains the compatibility path for buffered hosts.
// Stream optionally sends responses without accumulating their full body.
type WebViewProtocolStream interface {
	Respond(status int, header map[string][]string) error
	Write([]byte) error
	Finish() error
	Fail() error
}
type WebViewProtocolRequest struct {
	URL, Method string
	Header      map[string][]string
	Body        []byte
	Upload      io.ReadCloser
	Context     context.Context
	Stream      WebViewProtocolStream
}
type WebViewProtocolResponse struct {
	Status   int
	MIMEType string
	Header   map[string][]string
	Body     []byte
	Handled  bool // The handler completed the native Stream itself.
}
type WebViewProtocolHandler func(WebViewProtocolRequest) (WebViewProtocolResponse, error)
type WebView interface {
	CreateWebView(WebViewSpec) error
	RemoveWebView(id string) error
	SetWebViewBounds(id string, bounds Bounds) error
	SetWebViewViewport(id string, viewport WebViewViewport) error
	SetWebViewVisible(id string, visible bool) error
	WebViewLoadURL(id, url string) error
	WebViewLoadHTML(id, html string) error
	WebViewGoBack(id string) error
	WebViewGoForward(id string) error
	WebViewStopLoading(id string) error
	WebViewCanGoBack(id string) (bool, error)
	WebViewCanGoForward(id string) (bool, error)
	WebViewReload(id string) error
	WebViewEvaluateScript(id, script string) (string, error)
	// WebViewZoom returns the last successfully requested zoom, initially 1.
	WebViewZoom(id string) (float64, error)
	SetWebViewZoom(id string, zoom float64) error
	SetWebViewUserAgent(id, userAgent string) error
	SetWebViewBackgroundColor(id, color string) error
	// WebViewOpenDevTools enables remote debugging; it does not open a local inspector.
	WebViewOpenDevTools(id string) error
	// WebViewPrint prints the PDF file at pdfPath via the system print dialog.
	// On success, the host print plugin takes ownership of deleting pdfPath.
	WebViewPrint(id, pdfPath string) error
	WebViewCreatePDF(id, path string, options WebViewPDFOptions) error
	WebViewCaptureScreenshot(id string) ([]byte, error) // PNG
	WebViewCookies(id, url string) ([]WebViewCookie, error)
	SetWebViewCookie(id, url string, cookie WebViewCookie) error
	DeleteWebViewCookie(id, url string, cookie WebViewCookie) error
	ClearWebViewBrowsingData(id string) error
	ClearWebViewCookies(id string) error
	// Schemes must be declared before engine initialization and bound before create.
	// Native declarations have module lifetime; duplicate bindings are rejected.
	DeclareWebViewScheme(scheme string, options uint32) error
	BindWebViewProtocol(id, scheme string, handler WebViewProtocolHandler) error
	WatchWebView(id string, callbacks WebViewCallbacks)
}

// Secrets methods are safe from any goroutine. Returned bytes are caller-owned.
var ErrSecretNotFound = errors.New("ability: secret not found")

type Secrets interface {
	SetSecret(service, account string, data []byte) error
	Secret(service, account string) ([]byte, error)
	DeleteSecret(service, account string) error
}

// Audio streams accept interleaved float PCM. Write blocks for buffer space;
// Close is idempotent and interrupts blocked writers. All methods are goroutine-safe.
type AudioStream interface {
	Write(samples []float32) error
	Close() error
}
type Audio interface {
	OpenAudioStream(sampleRate, channels int) (AudioStream, error)
	PlaySystemSound(kind int) error
}
type DragEntry = host.DragEntry
type DragData struct {
	Entries                     []DragEntry
	WindowID                    uint32
	Text                        string
	URIs                        []string
	PointerID                   int32
	PreviewRGBA                 []byte
	PreviewWidth, PreviewHeight int
	PreviewHotX, PreviewHotY    float64
}

// Drag operations use the native numbering: 0 is copy, 1 is move.
type Drag interface {
	SetDropEnabled(enabled bool) error
	SetDropOperation(operation int) error
	StartDrag(data DragData) error
}
type AccessibilityNode struct {
	ID, ParentID                                                int64
	ChildIDs                                                    []int64
	Role, Label, Value, Description                             string
	X, Y, Width, Height                                         float64
	Focused, Focusable, Disabled, Checked, HasChecked, Selected bool
	Password, Editable, Scrollable                              bool
	Actions                                                     uint32
}
type AccessibilityTree interface {
	UpdateAccessibilityTree(windowID int, nodes []AccessibilityNode) error
	AnnounceAccessibility(text string, assertive bool) error
}
type Permission interface {
	RequestPermissions(permissions []string) ([]int32, error)
}
type Process interface{ RestartProcess() error }

// WebViewPDFOptions uses inches, matching ArkWeb's PDF configuration.
type WebViewPDFOptions struct {
	Width, Height                                    float64
	MarginTop, MarginRight, MarginBottom, MarginLeft float64
	Background                                       bool
}

type WebViewFocus interface{ FocusWebView(id string) error }

// CookieStore refers to the shared process-default store, never an isolated profile.
type CookieStore interface {
	Cookies(target string) ([]WebViewCookie, error)
	SetCookie(target string, cookie WebViewCookie) error
	DeleteCookie(target string, cookie WebViewCookie) error
	ClearCookies() error
}
type DefaultCookieStore interface{ DefaultCookieStore() CookieStore }

// DefaultWebData exposes only operations with an exact public ArkWeb contract.
// Resource cache is not CacheStorage; none of these methods means SiteDataAll.
type DefaultWebData interface {
	ClearDefaultResourceCache() error
	ClearDefaultWebStorage() error
	ClearDefaultHTTPAuth() error
}

type EphemeralWebStore interface {
	EphemeralCookieStore() CookieStore
	ClearEphemeralWebStorage() error
}

type WebViewControls interface {
	WebViewEvaluateAsyncScript(id, script string) (string, error)
	WebViewReloadIgnoreCache(id string) error
	WebViewSerializeState(id string) ([]byte, error)
	WebViewRestoreState(id string, state []byte) (bool, error)
	SetWebViewAudioMuted(id string, muted bool) error
	UpdateWebViewDocumentOptions(id string, jsEnabled *bool, scripts []string) error
	WebViewResolveDownload(id, downloadID string, allow bool, path string) error
	WebViewResolvePermission(id, requestID string, allow bool, resources []string) error
	WebViewResolveHTTPAuth(id, requestID, action, username, password string) error
	WebViewResolveSSLError(id, requestID string, allow bool) error
}
