// Package host defines the framework-independent OpenHarmony application contract.
// It contains no cgo, rendering engine, or UI-framework dependency.
package host

import (
	"errors"
	"fmt"
	"math"
	"time"
)

var (
	ErrClosed      = errors.New("ability: session closed")
	ErrSurfaceLost = errors.New("ability: surface unavailable or superseded")
	ErrUnsupported = errors.New("ability: capability unsupported")
	ErrQueueFull   = errors.New("ability: application queue full")
)

// Surface describes an actual XComponent buffer. Coordinates exposed to clients
// are logical pixels; Width and Height are device pixels. Generation changes
// on attachment (and main-window resize/loss). Size and identity together reject
// stale leases; sub-window generations survive geometry-only changes.
type Surface struct {
	WindowID      int // 0 is the main window.
	Generation    uint64
	Width, Height int
	// Origin is the surface top-left in physical screen pixels.
	OriginX, OriginY float64
	Scale            float64
}

func (s Surface) Valid() bool {
	return s.WindowID >= 0 && s.Generation != 0 && s.Width > 0 && s.Height > 0 &&
		s.Width <= 16384 && s.Height <= 16384 && s.Scale > 0 &&
		!math.IsNaN(s.Scale) && !math.IsInf(s.Scale, 0) &&
		!math.IsNaN(s.OriginX) && !math.IsInf(s.OriginX, 0) &&
		!math.IsNaN(s.OriginY) && !math.IsInf(s.OriginY, 0)
}
func (s Surface) LogicalSize() (float64, float64) {
	if !s.Valid() {
		return 0, 0
	}
	return float64(s.Width) / s.Scale, float64(s.Height) / s.Scale
}

type EventKind uint8

const (
	Wake EventKind = iota
	SurfaceCreated
	SurfaceChanged
	SurfaceDestroyed
	Foreground
	Background
	FocusChanged
	PointerInput
	ScrollInput
	KeyInput
	TextInput
	DeleteBackward
	Enter
	ConfigurationChanged
	LowMemory
	TextPreedit
	TextPreeditEnd
	TextSelection
	DeleteForward
	MoveCaret
	TextCommand
	SurfaceMoved
	CloseRequested
	WindowStateChanged
	DragEnter
	DragMove
	DragLeave
	DragDrop
	DragEnd
	AccessibilityAction
	WindowClosed    // 30
	DisplaysChanged // Display membership, mode, refresh rate, or work area changed.
	InsetsChanged   // 32: Safe-area or keyboard insets changed.
	BackPressed     // 33: System back button or edge swipe-back intercepted.
)

type PointerAction uint8

const (
	PointerMove PointerAction = iota
	PointerDown
	PointerUp
	PointerCancel
	PointerLeave
)

// Modifiers is a bit set shared by keyboard, pointer and scroll input.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
)

type Configuration struct {
	Language                                  string
	Dark, Known                               bool
	TextScale, WeightScale                    float64
	FontScale                                 float64
	AccessibilityEnabled, TouchExploreEnabled bool
	// HighContrast is false when unavailable.
	HighContrast, ReduceMotion bool
}
type Bounds struct{ X, Y, Width, Height int }
type WindowBoundsProvider interface{ WindowBounds() (Bounds, error) }

type Pointer struct {
	Action           PointerAction
	ID               int32
	X, Y             float64
	ScreenX, ScreenY float64
	Pressure         float64
	Button           uint8
	Touch            bool
}
type Key struct {
	Name string
	Code int32
	Rune rune
	Down bool
}

// Event owns its strings. The driver must copy borrowed native event fields.
type DragEntry struct {
	Type string
	Data []byte
	Item uint32
}
type Drag struct {
	// Captured with the native drag event, independent of the source window.
	GlobalX, GlobalY  float64 // physical desktop pixels
	HasGlobalPoint    bool
	Entries           []DragEntry
	X, Y              float64
	Text              string
	URIs              []string
	Operation, Result int
}
type AccessAction struct {
	NodeID   int64
	Action   int32
	Argument string
}

// Insets describes edge insets (system bars, display cutout, keyboard) in logical DIPs.
type Insets struct {
	Top, Left, Bottom, Right float64
}

type Event struct {
	WindowID      int // 0 is the main window.
	Drag          Drag
	AccessAction  AccessAction
	Insets        Insets
	Modifiers     Modifiers
	ClickCount    int
	Configuration Configuration
	Kind          EventKind
	Surface       Surface
	Time          time.Time
	Pointer       Pointer
	Key           Key
	Text          string
	Range         TextRange
	Command       int
	Count         int
	X, Y          float64
	Focused, Dark bool
	// Scroll deltas X/Y are logical pixels; Pointer holds its hit-test position.
	Precise bool
}

type PixelFormat uint8

const (
	RGBA PixelFormat = iota
	BGRA
)

// Pixels contains premultiplied 8-bit channels, top row first. Present borrows
// Bytes only until it returns; a driver must not retain Go pixel pointers.
type Pixels struct {
	Bytes                 []byte
	Width, Height, Stride int
	Format                PixelFormat
}

func (p Pixels) Validate() error {
	if p.Width <= 0 || p.Height <= 0 || p.Width > 16384 || p.Height > 16384 ||
		p.Stride < p.Width*4 || p.Stride > 1<<24 ||
		p.Format > BGRA || len(p.Bytes) < (p.Height-1)*p.Stride+p.Width*4 {
		return fmt.Errorf("ability: invalid pixel buffer")
	}
	return nil
}

// TextRange uses UTF-16 code units, matching the platform input-method APIs.
// Adapters convert it to the range representation used by their editor.
type TextRange struct{ Start, End int }
type Rect struct{ X, Y, Width, Height float64 }
type TextState struct {
	Active, Multiline, Secure bool
	Surrounding               string
	Selection, Composition    TextRange
	Composing                 bool
	Caret                     Rect
}
type Capabilities struct {
	Touch, Keyboard, TextInput                  bool
	Composition, MultipleSurfaces, Vulkan, GLES bool
}

// Platform is implemented by a native driver. Wake is safe from any goroutine.
// Other methods are called by the application executor, never by arbitrary
// goroutines. Optional platform services belong to independent interfaces.
type Platform interface {
	Wake() error
	SetTextInput(TextState) error
	Capabilities() Capabilities
}

// Handler runs serially on the application executor. Native main-thread work
// must be asynchronous; blocking this executor on such work prevents teardown.
type Handler interface {
	Event(*Session, Event) error
	Frame(*Session, Frame) error
	Close(*Session)
}
type Frame struct {
	Surface Surface
	Time    time.Time
}

// Diagnostics is optional application-executor state published with Stats.
type Diagnostics interface{ Diagnostics() string }

type Stats struct {
	Detail                                   string
	Events, Frames, Wakes, SurfaceGeneration uint64
}

// Executor identifies the native application thread from any goroutine.
type Executor interface{ IsApplicationThread() bool }

// Stepper processes one native application event on the application executor,
// blocking until an event arrives or the session closes.
type Stepper interface{ StepEvent() error }

// Terminator requests native Ability shutdown without blocking the executor.
type Terminator interface{ Terminate() error }
