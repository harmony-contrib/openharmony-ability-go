package services

import "github.com/harmony-contrib/openharmony-ability-go/internal/host"

type Bounds struct{ X, Y, Width, Height int }
type Display struct {
	ID            int64
	Width, Height int
	Scale         float64
	WorkArea      Bounds
	Primary       bool
}
type FileFilter struct{ Name, Pattern string }
type FileDialog struct {
	Kind                           string
	Multiple                       bool
	DefaultLocation, SuggestedName string
	Filters                        []FileFilter
}
type Prompt struct {
	Message, Detail string
	Level           uint32
	Buttons         []string
	CancelIndex     int
}
type Notification struct {
	Tag, Title, Body string
	Actions          []NotificationAction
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

// WindowIcon accepts tightly packed straight RGBA pixels.
// The pinned native plugin supports square icons only.
type WindowIcon interface {
	SetWindowIcon(rgba []byte, width, height int) error
}

// SubWindowConfig describes a native XComponent window. Dimensions are pixels.
type SubWindowConfig struct {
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
