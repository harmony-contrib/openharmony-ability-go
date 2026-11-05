//go:build mygo_custom_backend && !js

// Package mygo implements MyGo's formal native backend on an Ability host.
// Applications use the unchanged App.Run, NewWindow and ui.View entry points.
package mygo

import (
	"fmt"
	fontapi "github.com/egoist/mygo/backend/text"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"sync/atomic"
	"unicode/utf16"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/backend/gles"
	"github.com/egoist/mygo/backend/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
)

type Adapter struct {
	pointerID                  int32
	dragSource                 *window
	applicationMenu, popupMenu *backend.Menu
	popupWindow                *window
	hotkeys                    map[int]string
	trays                      map[string]*tray
	initialURLRead             bool
	nextView                   uint64
	declaredSchemes            map[string]bool

	serviceError  error
	notifications map[string]bool
	pointer       backend.Point
	awake         int
	backend.Base
	session  *host.Session
	device   gpu.NativeGLES
	executor host.Executor
	fonts    *fontProvider
	handler  backend.AppHandler
	stopped  func()
	window   *window
	current  host.Surface
	closed   bool
	mods     backend.Modifiers
	err      error
	framed   uint64
	Detail   func() string
}

func New(s *host.Session) (*Adapter, error) {
	device, ok := s.Platform().(gpu.NativeGLES)
	if !ok {
		return nil, host.ErrUnsupported
	}
	executor, ok := s.Platform().(host.Executor)
	if !ok {
		return nil, host.ErrUnsupported
	}
	shaper, ok := s.Platform().(typography.Shaper)
	if !ok {
		return nil, host.ErrUnsupported
	}
	registry, _ := s.Platform().(typography.Registry)
	p := &fontProvider{shaper: shaper, registry: registry}
	if err := fontapi.UseFontProvider(p); err != nil {
		return nil, err
	}
	if audioSvc, ok := s.Platform().(services.Audio); ok {
		installAudioOutput(audioSvc)
	}
	return &Adapter{session: s, device: device, executor: executor, fonts: p}, nil
}
func (a *Adapter) Name() string { return "openharmony/ability-gles" }
func (a *Adapter) Init(h backend.AppHandler, _ backend.AppOptions) error {
	if a.handler != nil {
		return fmt.Errorf("mygo ability: already initialized")
	}
	a.handler = h
	return nil
}
func (a *Adapter) Run() error { return fmt.Errorf("mygo ability: use hosted App.Run lifecycle") }
func (a *Adapter) RunHosted(stopped func()) error {
	if a.handler == nil {
		return fmt.Errorf("mygo ability: not initialized")
	}
	a.stopped = stopped
	a.handler.Ready()
	a.handler.Dispatch()
	a.watchDeepLinks()
	if a.fonts != nil {
		return a.fonts.Error()
	}
	return nil
}
func (a *Adapter) IsMainThread() bool { return a.executor.IsApplicationThread() }
func (a *Adapter) Signal() {
	_ = a.session.Post(func() {
		if !a.closed && a.handler != nil {
			a.handler.Dispatch()
		}
	})
}
func (a *Adapter) Wake() { _ = a.session.Post(func() {}) }
func (a *Adapter) Step() { _ = a.session.StepPosted() }
func (a *Adapter) Quit() { _ = a.session.Post(func() { _ = a.session.Exit() }) }
func (a *Adapter) NewWindow(opts *backend.WindowOptions, h backend.WindowHandler) (backend.Window, error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	if a.window != nil {
		return nil, fmt.Errorf("%w: one XComponent window per Ability", host.ErrUnsupported)
	}
	if opts == nil {
		return nil, fmt.Errorf("mygo: nil window options")
	}
	w := &window{a: a, handler: h, opts: *opts, focused: true}
	a.window = w
	w.minimum, w.maximum = opts.MinSize, opts.MaxSize
	if !opts.Surface {
		v, err := w.createWebView(opts, h)
		if err != nil {
			a.window = nil
			return nil, err
		}
		w.page = v
	}
	w.applyInitialOptions()
	_ = a.session.Post(func() {
		if !w.closed {
			w.enableAccessibility()
			w.handler.Focused()
			w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFocus})
			w.RequestFrame()
		}
	})
	return w, nil
}
func (a *Adapter) Event(s *host.Session, e host.Event) error {
	if e.Kind == host.DragEnd {
		a.dragEnded(e.Drag)
		return nil
	}
	w := a.window
	if w == nil || w.closed {
		return nil
	}
	ev := backend.SurfaceEvent{}
	switch e.Kind {
	case host.DragEnter, host.DragMove, host.DragLeave, host.DragDrop:
		return w.dragEvent(e)
	case host.AccessibilityAction:
		return w.accessibilityAction(e.AccessAction)
	case host.WindowStateChanged:
		if e.Command != 0 {
			return nil
		}
		minimized, maximized, fullscreen := e.Count == 3, e.Count == 2, e.Count == 1
		if minimized != w.minimized {
			w.minimized = minimized
			if minimized {
				w.handler.Minimized()
			} else {
				w.handler.Restored()
			}
		}
		if maximized != w.maximized {
			w.maximized = maximized
			if maximized {
				w.handler.Maximized()
			} else {
				w.handler.Unmaximized()
			}
		}
		if fullscreen != w.fullscreen {
			w.fullscreen = fullscreen
			if fullscreen {
				w.handler.EnteredFullScreen()
			} else {
				w.handler.LeftFullScreen()
			}
		}
		return nil
	case host.CloseRequested:
		if a.handler != nil && a.handler.QuitRequested() {
			a.Quit()
		}
		return nil
	case host.SurfaceMoved:
		a.current = e.Surface
		w.handler.Moved()
		w.SetTextInput(w.input)
		if w.accessTree != nil {
			w.UpdateAccessibility(w.accessTree)
		}
		return a.err
	case host.SurfaceCreated, host.SurfaceChanged:
		a.current = e.Surface
		if e.Focused && !w.focused {
			w.focused = true
			w.handler.Focused()
			w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFocus})
		}
		if w.page != nil {
			w.syncPage()
		}
		if w.accessTree != nil {
			w.UpdateAccessibility(w.accessTree)
		}
		w.handler.Resized()
		ev.Kind = backend.SurfaceResize
		w.RequestFrame()
	case host.SurfaceDestroyed, host.Background:
		if e.Kind == host.SurfaceDestroyed {
			a.current = host.Surface{}
		}
		a.mods = 0
		w.focused = false
		w.handler.Blurred()
		ev.Kind = backend.SurfaceBlur
	case host.Foreground:
		w.focused = true
		ev.Kind = backend.SurfaceShown
		w.RequestFrame()
	case host.FocusChanged:
		w.focused = e.Focused
		ev.Kind = backend.SurfaceBlur
		if e.Focused {
			w.handler.Focused()
			ev.Kind = backend.SurfaceFocus
		} else {
			a.mods = 0
			w.handler.Blurred()
		}
	case host.PointerInput:
		p := e.Pointer
		if p.Action != host.PointerLeave {
			a.pointerID = p.ID
		}
		scale := s.Surface().Scale
		if scale <= 0 {
			scale = 1
		}
		a.pointer = backend.Point{X: int(p.X + s.Surface().OriginX/scale), Y: int(p.Y + s.Surface().OriginY/scale)}
		ev.X, ev.Y = p.X, p.Y
		ev.Button = max(0, int(p.Button)-1)
		ev.Clicks = 1
		switch p.Action {
		case host.PointerMove:
			ev.Kind = backend.PointerMove
		case host.PointerDown:
			ev.Kind = backend.PointerDown
		case host.PointerUp:
			ev.Kind = backend.PointerUp
		case host.PointerLeave:
			ev.Kind = backend.PointerLeave
		case host.PointerCancel:
			ev.Kind = backend.SurfaceBlur
		}
	case host.ScrollInput:
		ev.X, ev.Y = e.Pointer.X, e.Pointer.Y
		ev.Kind = backend.PointerScroll
		ev.DX, ev.DY = e.X, e.Y
		ev.Precise = e.Precise
	case host.KeyInput:
		modifier := keyModifier(e.Key.Code)
		if modifier != 0 {
			if e.Key.Down {
				a.mods |= modifier
			} else {
				a.mods &^= modifier
			}
			ev.Kind = backend.ModifiersChanged
		} else {
			ev.Key = mygoKey(e.Key)
			ev.PhysicalKey = ev.Key
			ev.Kind = backend.KeyReleased
			if e.Key.Down {
				ev.Kind = backend.KeyPressed
			}
		}
	case host.TextInput:
		if w.input.Client != nil {
			w.composition.Replace(w.input.Client, nil, e.Text)
			return a.err
		}
		ev.Kind = backend.TextInput
		ev.Text = e.Text
	case host.TextPreedit:
		if w.input.Client != nil {
			var replacement *backend.TextRange
			if e.Range.Start >= 0 && e.Range.End >= 0 {
				v := w.context.Range(backend.TextRange{Start: e.Range.Start, End: e.Range.End})
				replacement = &v
			}
			n := len(utf16.Encode([]rune(e.Text)))
			w.input.Client.SetMarkedText(replacement, e.Text, backend.TextRange{Start: n, End: n})
			return a.err
		}
		ev.Kind = backend.TextComposition
		ev.Text = e.Text
		ev.Caret = len([]rune(e.Text))
	case host.TextPreeditEnd:
		if w.input.Client != nil {
			w.composition.End(w.input.Client)
			return a.err
		}
		ev.Kind = backend.TextComposition
	case host.TextSelection:
		if client, ok := w.input.Client.(backend.TextSelectionClient); ok {
			client.SetSelection(backend.TextSelection{Range: w.context.Range(backend.TextRange{Start: e.Range.Start, End: e.Range.End})})
		}
		return a.err
	case host.DeleteForward:
		if w.input.Client != nil {
			sel := w.input.Client.Selection().Range
			if sel.Start == sel.End {
				sel.End += max(e.Count, 1)
			}
			w.input.Client.ReplaceText(&sel, "")
			return a.err
		}
		ev.Kind = backend.KeyPressed
		ev.Key = backend.KeyDelete
	case host.MoveCaret:
		ev.Kind = backend.KeyPressed
		switch e.Command {
		case 1:
			ev.Key = backend.KeyUp
		case 2:
			ev.Key = backend.KeyDown
		case 3:
			ev.Key = backend.KeyLeft
		case 4:
			ev.Key = backend.KeyRight
		}
	case host.TextCommand:
		ev.Kind = backend.SurfaceCommand
		switch e.Command {
		case 0:
			ev.Text = "selectAll"
		case 3:
			ev.Text = "cut"
		case 4:
			ev.Text = "copy"
		case 5:
			ev.Text = "paste"
		}

	case host.DeleteBackward:
		if w.input.Client != nil {
			sel := w.input.Client.Selection().Range
			if sel.Start == sel.End {
				sel.Start = max(0, sel.Start-max(e.Count, 1))
			}
			w.input.Client.ReplaceText(&sel, "")
			return a.err
		}
		for range min(max(e.Count, 1), 1024) {
			w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.KeyPressed, Key: backend.KeyBackspace})
		}
		return a.err
	case host.Enter:
		ev.Kind = backend.KeyPressed
		ev.Key = backend.KeyEnter
	case host.ConfigurationChanged:
		w.accessibilityEnabled(e.Configuration.AccessibilityEnabled)
		if a.handler != nil {
			a.handler.ThemeChanged()
		}
		return nil
	default:
		return nil
	}
	ev.Mods = a.mods
	w.handler.SurfaceEvent(ev)
	return a.err
}
func (a *Adapter) Frame(s *host.Session, f host.Frame) error {
	w := a.window
	if w == nil || w.closed {
		return nil
	}
	w.requested.Store(false)
	a.current = f.Surface
	a.err = nil
	// Framework layout and callbacks can open synchronous system dialogs or
	// close a window. Only the renderer holds a native context lease.
	w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFrame})
	if a.err == nil && a.fonts != nil {
		a.err = a.fonts.Error()
	}
	return a.err
}
func (a *Adapter) Close(s *host.Session) {
	if native, ok := a.session.Platform().(services.Clipboard); ok {
		_ = native.WatchClipboard(nil)
	}
	if a.closed {
		return
	}
	a.closed = true
	if n, ok := a.session.Platform().(services.DeepLink); ok {
		n.WatchOpenURL(nil)
	}
	if n, ok := a.session.Platform().(services.Menu); ok {
		n.WatchMenu(nil, nil)
	}
	if n, ok := a.session.Platform().(services.GlobalShortcut); ok {
		n.WatchShortcuts(nil)
		for _, v := range a.hotkeys {
			_ = n.UnregisterShortcut(v)
		}
		clear(a.hotkeys)
	}
	if n, ok := a.session.Platform().(services.Statusbar); ok {
		n.WatchStatusItems(nil, nil)
		for _, t := range a.trays {
			t.Destroy()
		}
	}
	if a.window != nil {
		a.window.Close()
	}
	if a.stopped != nil {
		stopped := a.stopped
		a.stopped = nil
		stopped()
	}
	_ = s.Platform().SetTextInput(host.TextState{})
}
func (a *Adapter) Diagnostics() string {
	i := a.device.GLESInfo()
	status := fmt.Sprintf("MyGo App.Run; %s; presents=%d draws=%d frames=%d", i.Version, i.Presents, i.Draws, a.framed)
	if a.window != nil {
		status += fmt.Sprintf("; window-maximized=%t minimized=%t fullscreen=%t", a.window.maximized, a.window.minimized, a.window.fullscreen)
	}
	if a.serviceError != nil {
		status += fmt.Sprintf("; service-error=%q", a.serviceError.Error())
	}
	if a.Detail != nil {
		status += "; " + a.Detail()
	}
	return status
}

type window struct {
	accessIDs       services.AccessibilityIDs
	accessibilityOn bool
	accessTree      *backend.AccessTree
	dragState       dragState

	presenter       pixelPresenter
	createPresenter func() (pixelPresenter, error)
	menu            *backend.Menu
	page            *webView
	webViews        map[string]*webView

	backend.WindowBase
	a                                *Adapter
	handler                          backend.WindowHandler
	opts                             backend.WindowOptions
	closed, visible, focused         bool
	minimized, maximized, fullscreen bool
	minimum, maximum                 backend.Size
	cursorState                      services.CursorState
	requested                        atomic.Bool
	input                            backend.TextInputState
	context                          backend.TextContext
	composition                      backend.InputComposition
}

func (w *window) Surface() backend.Surface {
	if !w.opts.Surface {
		return nil
	}
	return w
}
func (w *window) SetTitle(v string) {
	w.opts.Title = v
	w.a.queueWindow(services.WindowRequest{Action: services.WindowTitle, Text: v}, nil)
}
func (w *window) Title() string { return w.opts.Title }
func (w *window) Bounds() backend.Rect {
	a, b, _ := w.Size()
	s := w.a.current.Scale
	if s <= 0 {
		s = 1
	}
	return backend.Rect{X: int(w.a.current.OriginX / s), Y: int(w.a.current.OriginY / s), Width: int(a), Height: int(b)}
}
func (w *window) ContentBounds() backend.Rect { return w.Bounds() }
func (w *window) IsVisible() bool             { return w.visible && !w.closed }
func (w *window) Show() {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowShow}, func() {
		w.visible = true
		if w.page != nil {
			w.syncPage()
		}
		w.RequestFrame()
	})
}
func (w *window) ShowInactive() { w.Show() }
func (w *window) Hide() {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowHide}, func() {
		w.visible = false
		if w.page != nil {
			w.syncPage()
		}
	})
}
func (w *window) IsFocused() bool { return w.focused && !w.closed }
func (w *window) Focus() {
	w.a.queueWindow(services.WindowRequest{Action: services.WindowFocus}, nil)
	if !w.focused {
		w.focused = true
		w.handler.Focused()
		w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFocus})
	}
}
func (w *window) Blur() {
	if w.focused {
		w.focused = false
		w.handler.Blurred()
		w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceBlur})
	}
}
func (w *window) IsResizable() bool { return w.opts.Resizable }
func (w *window) IsClosable() bool  { return !w.closed && w.opts.Closable }
func (w *window) Opacity() float64  { return 1 }
func (w *window) Close() {
	if w.closed {
		return
	}
	w.closed = true
	w.CancelDataDrag()
	if len(w.dragState.formats) > 0 {
		if n, ok := w.a.session.Platform().(services.Drag); ok {
			w.a.serviceError = n.SetDropEnabled(false)
		}
	}
	if w.accessTree != nil {
		if n, ok := w.a.session.Platform().(services.AccessibilityTree); ok {
			w.a.serviceError = n.UpdateAccessibilityTree(nil)
		}
	}
	for _, v := range w.webViews {
		v.Close()
	}
	// Content releases its renderer through the renderer-owned resource lease.
	// No outer lease is held when a UI callback closes its own window.
	w.handler.Closed()
	w.a.window = nil
}
func (w *window) Native() backend.SurfaceNative { return backend.SurfaceNative{} }
func (w *window) NewRenderer() (render.Renderer, error) {
	return newLeasedRenderer(w.a, func() (render.Renderer, error) { return gles.New(glContext{w.a.device}, false) })
}

type glContext struct{ device gpu.NativeGLES }

func (c glContext) Resolve(n string) uintptr { return c.device.GLESProcAddress(n) }
func (c glContext) Identity() uintptr        { return c.device.GLESIdentity() }
func (w *window) Size() (float64, float64, float64) {
	s := w.a.current
	if !s.Valid() {
		return 0, 0, 1
	}
	a, b := s.LogicalSize()
	return a, b, s.Scale
}

// Detached native content has no drawable target; framework layout may still
// receive focus/blur and posted callbacks without attempting CPU presentation.
func (w *window) Occluded() bool       { return !w.a.current.Valid() || !w.visible || w.closed }
func (w *window) RefreshRate() float64 { return 60 }
func (w *window) RequestFrame() {
	if !w.closed && w.requested.CompareAndSwap(false, true) {
		_ = w.a.session.RequestFrame()
	}
}
func (w *window) FramesAtOnce() {}
func (w *window) SetTextInput(t backend.TextInputState) {
	if t.Client != w.input.Client {
		w.composition.Reset()
	}
	w.input = t

	text := []rune(t.Text)
	start, end := min(max(t.Start, 0), len(text)), min(max(t.End, 0), len(text))
	surrounding := t.Text
	selection := host.TextRange{Start: len(utf16.Encode(text[:start])), End: len(utf16.Encode(text[:end]))}
	if t.Client != nil {
		w.context = backend.ClientTextContext(t.Client)
		surrounding = w.context.Text
		selection = host.TextRange{Start: w.context.Start, End: w.context.End}
	}
	r := t.Caret
	err := w.a.session.Platform().SetTextInput(host.TextState{Active: t.Active, Surrounding: surrounding, Selection: selection, Caret: host.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}})
	if err != nil {
		w.a.err = err
	}
}
func keyModifier(c int32) backend.Modifiers {
	switch c {
	case 2047, 2048:
		return backend.ModShift
	case 2072, 2073:
		return backend.ModCtrl
	case 2045, 2046:
		return backend.ModAlt
	case 2076, 2077:
		return backend.ModSuper
	}
	return 0
}
func mygoKey(k host.Key) backend.Key {
	keys := map[int32]backend.Key{2012: backend.KeyUp, 2013: backend.KeyDown, 2014: backend.KeyLeft, 2015: backend.KeyRight, 2049: backend.KeyTab, 2050: backend.KeySpace, 2054: backend.KeyEnter, 2055: backend.KeyBackspace, 2068: backend.KeyPageUp, 2069: backend.KeyPageDown, 2070: backend.KeyEscape, 2071: backend.KeyDelete, 2081: backend.KeyHome, 2082: backend.KeyEnd, 2083: backend.KeyInsert}
	if key, ok := keys[k.Code]; ok {
		return key
	}
	if k.Code >= 2017 && k.Code <= 2042 {
		return backend.KeyA + backend.Key(k.Code-2017)
	}
	if k.Code >= 2000 && k.Code <= 2009 {
		return backend.Key0 + backend.Key(k.Code-2000)
	}
	return backend.KeyForRune(k.Rune)
}

var _ backend.Backend = (*Adapter)(nil)
var _ backend.Window = (*window)(nil)
var _ backend.Surface = (*window)(nil)
