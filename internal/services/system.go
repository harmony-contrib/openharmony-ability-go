package services

import "github.com/harmony-contrib/openharmony-ability-go/internal/host"

type Bounds struct{ X, Y, Width, Height int }
type Display struct {
	ID            int64
	X, Y          int // Physical display origin relative to the primary display.
	Width, Height int
	Scale         float64
	WorkArea      Bounds
	Primary       bool
	// RefreshRate is the display's reported refresh frequency in Hz; 0 is unknown.
	RefreshRate float64
}
type FileFilter struct{ Name, Pattern string }

// SleepPrevention prevents idle system sleep without forcing the display on.
// A lease also ends when the host is disposed or the OS requests forced sleep.
type SleepPrevention interface {
	PreventSleep(reason string) (release func() error, err error)
}
type FileDialog struct {
	Kind                           string
	Multiple                       bool
	DefaultLocation, SuggestedName string
	Filters                        []FileFilter
	HasParentWindow                bool
	ParentWindowID                 int
}
type Prompt struct {
	WindowID        int
	Message, Detail string
	Level           uint32
	Buttons         []string
	CancelIndex     int
}
type Notification struct {
	// Social selects the system communication category, independent of avatar
	// or display name. It does not establish a contact/conversation identity.
	Social            bool
	Tag, Title, Body  string
	Silent            bool
	Group, SenderName string
	Image             []byte
	Actions           []NotificationAction
	SenderAvatar      []byte
}
type NotificationAction struct{ ID, Label string }
type WindowAction uint8

const (
	WindowShow WindowAction = iota
	WindowHide
	WindowFocus
	WindowMinimize
	WindowMaximize
	WindowRestore
	WindowFullscreen
	WindowTopmost
	WindowDraggable
	WindowFocusable
	WindowTouchable
	WindowKeepAwake
	WindowMove
	WindowResize
	WindowLimits
	WindowTitle
	WindowCursor
	WindowCursorVisible
	WindowAttention
	WindowDecorations
	WindowStartDrag
	WindowBackgroundColor // A is an unpremultiplied ARGB color.
	WindowResizable
	WindowMinimizable
	WindowMaximizable
	WindowClosable
	WindowHeaderVisible
	WindowTitlebarButtonsVisible
	WindowDestroy
)

type WindowRequest struct {
	WindowID   int
	Action     WindowAction
	On         bool
	A, B, C, D int
	Text       string
}
type CursorImage struct {
	WindowID                  int
	RGBA                      []byte
	Width, Height, HotX, HotY int
}
type System interface {
	WindowOperation(WindowRequest) error
	WindowState(maximized bool) (bool, error)
	SetCursorImage(CursorImage) error
	ChooseFiles(FileDialog) ([]string, error)
	ShowPrompt(Prompt) (int, error)
	OpenURL(string) error
	OpenFile(string) error
	RevealFile(string) error
	CheckURLScheme(string) (bool, error)
	ShowNotification(Notification) error
	DismissNotification(string) error
	Displays() ([]Display, error)
	BundleCodeDir() (string, error)
	SetColorMode(int) error
}

type Configuration = host.Configuration
type Environment interface{ Configuration() Configuration }

// DeviceInfo reports the OpenHarmony hardware form factor ("phone", "tablet",
// "2in1", "tv", "wearable", "car", "default", or "").
type DeviceInfo interface {
	DeviceType() string
	IsDesktop() bool
}

// InsetsProvider reports the current safe-area and keyboard insets of a window
// in logical DIPs.
type InsetsProvider interface {
	Insets(windowID int) host.Insets
}

// BackController configures whether the host synchronously intercepts system
// back presses/gestures instead of letting OpenHarmony handle predictive back.
type BackController interface {
	SetBackAvailable(on bool)
}

// WindowIcon accepts tightly packed straight RGBA pixels.
// The pinned native plugin supports square icons only.
type WindowIcon interface {
	SetWindowIcon(rgba []byte, width, height int) error
}

// SubWindowConfig describes a native XComponent window. Dimensions are pixels.
type SubWindowConfig struct {
	HasDisplayID                            bool
	DisplayID                               int64
	Name                                    string
	NativeModuleName                        string
	Width, Height, X, Y                     float64
	Decorations, Transparent, HasBackground bool
	BackgroundARGB                          uint32
	Show, Focus, Modal, Independent         bool
}

// MultiWindow is optional; window 0 is reserved for the main window.
type MultiWindow interface {
	CreateSubWindow(SubWindowConfig) (int, error)
	DestroySubWindow(windowID int) error
	WindowStateFor(windowID int, maximized bool) (bool, error)
	SubWindowSurface(windowID int) (host.Surface, bool)
}

// WindowGeometry uses physical coordinates relative to DisplayID. ContentBounds
// is the drawable area; Bounds also includes the native decorations.
type WindowGeometry struct {
	DisplayID             int64
	Bounds, ContentBounds Bounds
	ComponentBounds       Bounds
	HasComponentBounds    bool
}

// DesktopWindows extends window operations without changing the historical
// display-local WindowMove action. The target display is explicit.
type DesktopWindows interface {
	WindowGeometry(windowID int) (WindowGeometry, error)
	SetWindowBoundsOnDisplay(windowID int, displayID int64, bounds Bounds) error
}

type PromptChoice struct {
	Label   string
	Checked bool
}
type PromptChoiceResult struct {
	Index   int
	Checked bool
}
type PromptChoices interface {
	ShowPromptChoice(Prompt, PromptChoice) (PromptChoiceResult, error)
}

// NotificationResponses uses the notification plugin's configured URI scheme.
// It recognizes cold-start and subsequent wants without consuming ordinary links.
type NotificationResponses interface {
	ParseNotificationResponse(uri string) (tag string, matched bool, err error)
	DismissAllNotifications() error
}

// PointerLocation uses physical screen pixels, not the last application event.
type PointerLocation struct {
	DisplayID int64
	X, Y      float64
}
type SystemPointer interface {
	PointerLocation() (PointerLocation, error)
}
type Badge interface{ SetBadge(count uint32) error }

type PreferredLanguages interface{ PreferredLanguages() ([]string, error) }
