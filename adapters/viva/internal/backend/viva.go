// Package viva implements Viva's native backend on an Ability session.
// Applications use app.RunCanvas or app.RunApplication with their usual UI.
package viva

import (
	"errors"
	"fmt"
	nativegpu "github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"slices"
	"sync"
	"sync/atomic"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"unicode/utf16"
)

type Adapter struct {
	shortcuts map[string]*shortcutBinding
	// The root Adapter remains window 0. Each child owns the same window-local
	// fields and shares only the session, renderer and text engine with its root.
	parent        *Adapter
	id            int
	created       bool
	surface       host.Surface
	subWindows    []*Adapter
	nextSubID     int
	pendingWindow []func()
	focusedWindow *Adapter

	settingsMu        sync.Mutex
	settingsNext      uint64
	settingsObservers map[uint64]func(app.BackendSetting)
	settingsConfig    host.Configuration
	accessIDs         services.AccessibilityIDs
	accessNodes       []app.BackendAccessibilityNode

	openURL         func(string)
	initialURLRead  bool
	declaredSchemes map[string]bool
	statusID        uint64
	webID           uint64
	statusItems     map[string]*statusItem
	webViews        map[uint32]*webView
	nativeViews     []app.BackendNativeView

	serviceError        error
	proxyRelease        func()
	fullscreen          bool
	maximized           bool
	minimized           bool
	cursorState         services.CursorState
	session             *host.Session
	device              gpu.GLES
	text                *textEngine
	config              *app.BackendConfig
	rectangles          []app.BackendRectangle
	labels              []label
	pictures            map[pictureKey]*picture
	discarded           []gpu.Texture
	pictureClock        uint64
	input               *app.BackendTextInput
	inputCaret          host.Rect
	dragging            bool
	dragAnchor          int
	inputScroll         float32
	modifiers           gfx.Modifiers
	redraw              atomic.Bool
	closed              bool
	visible             bool
	frameMu             sync.RWMutex
	frameReady          bool
	desktopFrameInvalid bool
	bounds              gfx.Rect
	Detail              func() string
}
type label struct {
	picture             *picture
	x, y, width, height float32
	layer               uint16
	clip                gpu.Rect
	clipped             bool
}

func New(s *host.Session) (*Adapter, error) {
	native, ok := s.Platform().(nativegpu.NativeGLES)
	if !ok {
		return nil, host.ErrUnsupported
	}
	provider, ok := s.Platform().(typography.Provider)
	if !ok {
		return nil, host.ErrUnsupported
	}
	if _, ok := provider.(typography.Shaper); !ok {
		return nil, fmt.Errorf("%w: native text shaping", host.ErrUnsupported)
	}
	return &Adapter{device: newRenderer(native), text: newTextEngine(provider), session: s, visible: true}, nil
}
func (a *Adapter) ExternallyDriven() bool     { return true }
func (a *Adapter) TextEngine() gfx.TextEngine { return a.text }
func (a *Adapter) Services() app.BackendServices {
	families := func(mono bool) []string {
		registry, ok := a.session.Platform().(typography.Registry)
		if !ok {
			return nil
		}
		values, err := registry.FontFamilies()
		if err != nil {
			return nil
		}
		var out []string
		for _, f := range values {
			if !mono || f.Monospaced {
				out = append(out, f.Name)
			}
		}
		return out
	}
	result := app.BackendServices{FontFamilies: func() []string { return families(false) }, MonospaceFamilies: func() []string { return families(true) }}
	if native, ok := a.session.Platform().(services.Clipboard); ok {
		mapError := func(err error) error {
			if errors.Is(err, services.ErrDenied) {
				return app.ErrPermissionDenied
			}
			return err
		}
		result.ClipboardText = func() (string, error) { text, err := services.ClipboardText(native); return text, mapError(err) }
		result.SetClipboardText = func(text string) error {
			return mapError(native.WriteClipboard([]services.Record{{{Format: "text/plain", Bytes: []byte(text)}}}))
		}
		result.ClipboardImagePNG = func() ([]byte, error) { bytes, err := services.ClipboardImage(native); return bytes, mapError(err) }
		result.HasClipboardImage = func() bool {
			formats, err := native.ClipboardFormats()
			return err == nil && slices.Contains(formats, "image/png")
		}
		result.OnClipboardChange = native.WatchClipboard
	}
	return a.extendedServices(a.systemServices(result))
}
func (a *Adapter) Run(config app.BackendConfig) error                     { _, err := a.OpenWindow(config); return err }
func (a *Adapter) RunApplication(start app.BackendApplicationStart) error { return start(a) }
func (a *Adapter) OpenWindow(config app.BackendConfig) (app.BackendWindow, error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	if a.config != nil {
		return a.root().openSubWindow(config)
	}
	return a.openWindow(config)
}
func (a *Adapter) openWindow(config app.BackendConfig) (app.BackendWindow, error) {
	a.config = &config
	a.visible = true
	if a.parent == nil && a.focusedWindow == nil {
		a.focusedWindow = a
	}
	a.updateDropEnabled()
	if config.Accessibility != nil {
		if err := a.updateAccessibility(config.Accessibility); err != nil {
			a.serviceError = err
		}
	}
	if a.id < 0 {
		a.pendingWindow = append(a.pendingWindow, func() { a.initialWindow(config) })
	} else {
		a.initialWindow(config)
	}
	a.nativeViews = copyNativeViews(config.NativeViews)
	a.bindWeb(config.Web)
	if config.Waker != nil {
		config.Waker.Bind(func() { a.redraw.Store(true); _ = a.session.RequestFrame() })
	}
	a.rectangles = append(a.rectangles[:0], config.Rectangles...)
	if err := a.setLabels(config.TextLabels, a.windowScale()); err != nil {
		if a.parent != nil {
			a.closeSubWindow(true)
		} else {
			a.closeWindow()
		}
		return nil, err
	}
	a.input = config.TextInput
	if config.Actions != nil {
		config.Actions.RequestClose = func() { a.CloseWindow() }
		config.Actions.Minimize = func() { _ = a.queueWindow(services.WindowRequest{Action: services.WindowMinimize}) }
		config.Actions.ToggleMaximize = func() {
			_ = a.postWindow(func() {
				system, e := a.nativeSystem()
				if e != nil {
					a.serviceError = e
					return
				}
				max, e := a.windowState(true)
				if e != nil {
					a.serviceError = e
					return
				}
				op := services.WindowMaximize
				if max {
					op = services.WindowRestore
				}
				a.serviceError = system.WindowOperation(services.WindowRequest{WindowID: a.id, Action: op})
				if a.serviceError == nil {
					a.maximized = !max
				}
			})
		}
		config.Actions.Maximized = func() bool { return a.maximized }
	}
	a.frameMu.Lock()
	a.frameReady = true
	a.bounds = gfx.Rect{Width: float32(config.Width), Height: float32(config.Height)}
	a.frameMu.Unlock()
	_ = a.session.RequestFrame()
	return window{a}, nil
}
func (a *Adapter) SetDockBadge(label string) {
	a.serviceError = services.SetBadgeLabel(a.session.Platform(), label)
}
func (a *Adapter) Post(fn func()) {
	if fn != nil {
		_ = a.session.Post(func() {
			if !a.closed {
				fn()
			}
		})
	}
}
func (a *Adapter) Quit() { _ = a.session.Post(func() { _ = a.session.Exit() }) }
func (a *Adapter) CloseWindow() {
	_ = a.session.Post(func() {
		if a.config == nil {
			return
		}
		close := func() {
			if a.config == nil || a.closed {
				return
			}
			if a.parent != nil {
				a.closeSubWindow(true)
			} else {
				_ = a.session.Exit()
			}
		}
		if a.config.OnCloseRequest != nil {
			a.config.OnCloseRequest(func() { _ = a.session.Post(close) })
		} else {
			close()
		}
	})
}

// Window.Close and Handler.Close have different signatures; window is a small
// facade so the backend itself can remain the host's lifetime handler.
type window struct{ *Adapter }

func (w window) Close() { w.CloseWindow() }
func (a *Adapter) Hide() {
	_ = a.queueWindow(services.WindowRequest{Action: services.WindowHide})
	_ = a.session.Post(func() { a.visible = false })
}
func (a *Adapter) Show() {
	_ = a.queueWindow(services.WindowRequest{Action: services.WindowShow})
	_ = a.session.Post(func() { a.visible = true; _ = a.session.RequestFrame() })
}
func (a *Adapter) FrameBounds() (gfx.Rect, bool) {
	a.frameMu.RLock()
	defer a.frameMu.RUnlock()
	return a.bounds, a.frameReady && !a.desktopFrameInvalid && !a.session.Closed()
}
func (w window) Frame() (gfx.Rect, bool) { return w.FrameBounds() }

func (a *Adapter) apply(f app.BackendFrame, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	if f.NativeViews != nil {
		a.nativeViews = copyNativeViews(f.NativeViews)
		if err := a.syncWebViews(); err != nil {
			return false, err
		}
	}
	if f.Accessibility != nil {
		if err := a.updateAccessibility(f.Accessibility); err != nil {
			return false, err
		}
	}
	changed := f.Accessibility != nil || !f.Update.Empty() || f.Rectangles != nil || f.TextLabels != nil || f.TextInput.Changed || f.NativeViews != nil
	if f.Rectangles != nil || !f.Update.Empty() {
		a.rectangles = append(a.rectangles[:0], f.Rectangles...)
	}
	if f.TextLabels != nil {
		if err := a.setLabels(f.TextLabels, a.windowScale()); err != nil {
			return false, err
		}
	}
	if f.TextInput.Changed {
		a.input = f.TextInput.Input
	}
	return changed, nil
}
func (a *Adapter) Event(s *host.Session, e host.Event) error {
	if a.closed {
		return nil
	}
	if e.Kind == host.DisplaysChanged {
		for _, w := range append([]*Adapter{a}, slices.Clone(a.subWindows)...) {
			if !w.closed && w.config != nil && w.id >= 0 {
				w.refreshDesktopFrame()
				if bounds, ok := w.FrameBounds(); ok && w.config.OnFrameChange != nil {
					w.config.OnFrameChange(bounds)
				}
			}
		}
		return nil
	}
	if e.WindowID != 0 {
		if w := a.windowByID(e.WindowID); w != nil {
			return w.windowEvent(s, e)
		}
		return nil
	}
	if e.Kind == host.SurfaceCreated || e.Kind == host.SurfaceChanged {
		for _, w := range slices.Clone(a.subWindows) {
			if err := w.ensureSubWindow(); err != nil {
				a.serviceError, w.serviceError = err, err
			}
		}
	}
	return a.windowEvent(s, e)
}
func (a *Adapter) windowEvent(s *host.Session, e host.Event) error {
	if e.Kind == host.ConfigurationChanged {
		a.settingsChanged(e.Configuration)
	}
	if a.config == nil || a.closed {
		return nil
	}
	c := a.config
	var f app.BackendFrame
	var err error
	force := false
	switch e.Kind {
	case host.DragEnter, host.DragMove, host.DragLeave, host.DragDrop:
		f, err = a.fileDrop(e)
	case host.AccessibilityAction:
		return a.accessibilityAction(e.AccessAction)
	case host.WindowClosed:
		if a.parent != nil {
			a.created = false
			a.closeSubWindow(false)
		} else {
			a.closeWindow()
		}
		return nil
	case host.WindowStateChanged:
		maximized, fullscreen := e.Count == 2, e.Count == 1
		if maximized != a.maximized {
			a.maximized = maximized
			if c.OnMaximize != nil {
				c.OnMaximize(maximized)
			}
		}
		if fullscreen != a.fullscreen {
			a.fullscreen = fullscreen
			if c.OnFullscreen != nil {
				c.OnFullscreen(fullscreen)
			}
		}
		if minimized := e.Count == 3; minimized != a.minimized {
			a.minimized = minimized
			if c.OnMinimize != nil {
				c.OnMinimize(minimized)
			}
		}
		force = true
	case host.ConfigurationChanged:
		app.BackendAppearanceChanged()
		a.refreshDesktopFrame()
		force = true
	case host.CloseRequested:
		a.CloseWindow()
		return nil
	case host.SurfaceMoved:
		a.surface = e.Surface
		if a.accessNodes != nil {
			if err := a.updateAccessibility(a.accessNodes); err != nil {
				return err
			}
		}
		a.frameMu.Lock()
		a.bounds.X = float32(e.Surface.OriginX / e.Surface.Scale)
		a.bounds.Y = float32(e.Surface.OriginY / e.Surface.Scale)
		a.frameMu.Unlock()
		a.refreshDesktopFrame()
		if c.OnFrameChange != nil {
			bounds, _ := a.FrameBounds()
			c.OnFrameChange(bounds)
		}
		return a.syncInput()
	case host.SurfaceCreated, host.SurfaceChanged:
		a.surface = e.Surface
		a.updateDropEnabled()
		w, h := e.Surface.LogicalSize()
		a.frameMu.Lock()
		a.bounds = gfx.Rect{X: float32(e.Surface.OriginX / e.Surface.Scale), Y: float32(e.Surface.OriginY / e.Surface.Scale), Width: float32(w), Height: float32(h)}
		a.frameMu.Unlock()
		a.refreshDesktopFrame()
		if c.OnResize != nil {
			f, err = c.OnResize(app.BackendSize{Width: float32(w), Height: float32(h), Scale: float32(e.Surface.Scale)})
		}
		if a.accessNodes != nil {
			if err := a.updateAccessibility(a.accessNodes); err != nil {
				return err
			}
		}
		force = true
	case host.Background, host.SurfaceDestroyed:
		if e.Kind == host.SurfaceDestroyed {
			a.surface = host.Surface{WindowID: a.id}
		}
		a.modifiers = 0
		a.dragging = false
		if c.OnFocusLost != nil {
			f, err = c.OnFocusLost()
		}
	case host.FocusChanged:
		if e.Focused {
			a.root().focusedWindow = a
		} else if a.root().focusedWindow == a {
			a.root().focusedWindow = nil
		}
		force = true
		if !e.Focused {
			a.modifiers = 0
			a.dragging = false
		}
		if !e.Focused && c.OnFocusLost != nil {
			f, err = c.OnFocusLost()
		}
	case host.PointerInput:
		p := e.Pointer
		k := app.BackendPointerMove
		switch p.Action {
		case host.PointerDown:
			if p.Button == 1 && c.PressAt != nil && c.PressAt(float32(p.X), float32(p.Y)) == app.BackendPressMove {
				return a.queueWindow(services.WindowRequest{Action: services.WindowStartDrag})
			}
			k = app.BackendPointerDown
		case host.PointerUp:
			k = app.BackendPointerUp
		case host.PointerLeave:
			k = app.BackendPointerExit
		case host.PointerCancel:
			if c.OnFocusLost != nil {
				f, err = c.OnFocusLost()
			}
			goto applied
		}
		if c.OnPointer != nil {
			f, err = c.OnPointer(app.BackendPointerEvent{Kind: k, X: float32(p.X), Y: float32(p.Y), Button: gfx.PointerButton(p.Button), ClickCount: 1, Modifiers: a.modifiers})
		}
	case host.ScrollInput:
		if c.OnScroll != nil {
			f, err = c.OnScroll(app.BackendScrollEvent{X: float32(e.Pointer.X), Y: float32(e.Pointer.Y), DeltaX: float32(e.X), DeltaY: float32(e.Y), Precise: e.Precise, Modifiers: a.modifiers})
		}
	case host.KeyInput:
		modifier := vivaModifier(e.Key.Code)
		if e.Key.Down {
			a.modifiers |= modifier
		} else {
			a.modifiers &^= modifier
		}
		key, character := vivaKey(e.Key)
		event := app.BackendKeyEvent{Key: key, Text: character, Typed: character, Code: uint32(e.Key.Code), Release: !e.Key.Down, Modifiers: a.modifiers}
		if a.input != nil && e.Key.Down && !a.input.Terminal && !a.input.State.Composing {
			if action := app.BackendTextClipboardAction(event); action != 0 {
				err = a.clipboardEdit(action)
				force = true
				break
			}
			command, handled := app.BackendTextEditingCommand(event)
			if !handled {
				command, handled = app.BackendTextHistoryCommand(event)
			}
			if !handled {
				switch key {
				case gfx.KeyBackspace:
					command, handled = app.BackendTextDeleteBackward, true
				case gfx.KeyDelete:
					command, handled = app.BackendTextDeleteForward, true
				case gfx.KeyEnter:
					if a.input.Multiline {
						command, handled = app.BackendTextInsertNewline, true
					}
				}
			}
			if handled {
				err = a.edit(app.BackendTextEvent{Kind: app.BackendTextCommandEvent, Command: command})
				force = true
				break
			}
		}
		if e.Key.Down && c.OnShortcut != nil {
			var handled bool
			f, handled, err = c.OnShortcut(event)
			if err != nil || handled {
				force = handled
				break
			}
		}
		if c.OnKey != nil {
			f, err = c.OnKey(event)
		}
	case host.TextInput:
		err = a.edit(app.BackendTextEvent{Kind: app.BackendTextInsert, Text: e.Text})
		force = true
	case host.DeleteBackward:
		err = a.deleteNativeText(false, e.Count)
		force = true
	case host.Enter:
		err = a.edit(app.BackendTextEvent{Kind: app.BackendTextCommandEvent, Command: app.BackendTextInsertNewline})
		force = true
	case host.TextPreedit:
		value := []rune(e.Text)
		event := app.BackendTextEvent{Kind: app.BackendTextSetMarked, Text: e.Text, MarkedSelection: text.Range{Start: len(value), End: len(value)}}
		if a.input != nil && e.Range.Start >= 0 && e.Range.End >= 0 {
			event.HasReplacement = true
			event.Replacement = text.Range{Start: runeAtUnits(a.input.State.Value, e.Range.Start), End: runeAtUnits(a.input.State.Value, e.Range.End)}
		}
		err = a.edit(event)
		force = true
	case host.TextPreeditEnd:
		err = a.edit(app.BackendTextEvent{Kind: app.BackendTextUnmark})
		force = true
	case host.TextSelection:
		if a.input != nil {
			err = a.edit(app.BackendTextEvent{Kind: app.BackendTextSetSelection, Selection: text.Range{Start: runeAtUnits(a.input.State.Value, e.Range.Start), End: runeAtUnits(a.input.State.Value, e.Range.End)}})
		}
		force = true
	case host.DeleteForward:
		err = a.deleteNativeText(true, e.Count)
		force = true
	case host.MoveCaret:
		switch e.Command {
		case 1, 2:
			key := gfx.KeyUp
			if e.Command == 2 {
				key = gfx.KeyDown
			}
			if c.OnKey != nil {
				f, err = c.OnKey(app.BackendKeyEvent{Key: key, Modifiers: a.modifiers})
			}
		case 3, 4:
			command := app.BackendTextMoveLeft
			if e.Command == 4 {
				command = app.BackendTextMoveRight
			}
			err = a.edit(app.BackendTextEvent{Kind: app.BackendTextCommandEvent, Command: command})
		}
		force = true
	case host.TextCommand:
		if action := map[int]byte{3: 'x', 4: 'c', 5: 'v'}[e.Command]; action != 0 {
			err = a.clipboardEdit(action)
		}
		if e.Command == 0 {
			err = a.edit(app.BackendTextEvent{Kind: app.BackendTextCommandEvent, Command: app.BackendTextSelectAll})
		}
		force = true

	}
applied:
	changed, err := a.apply(f, err)
	if err != nil {
		return err
	}
	if e.Kind == host.PointerInput {
		edited, editErr := a.pointerEditor(e.Pointer)
		if editErr != nil {
			return editErr
		}
		force = force || edited
	}
	if changed || force {
		return s.RequestFrame()
	}
	return nil
}
func (a *Adapter) edit(e app.BackendTextEvent) error {
	if a.input == nil || a.input.OnEvent == nil {
		return nil
	}
	state, err := a.input.OnEvent(e)
	if err != nil {
		return err
	}
	a.input.State = state
	// Native editor callbacks mutate the Go editor. The regular painter owns
	// its controls, undo history and redraw; no second editor is constructed.
	a.redraw.Store(true)
	return nil
}
func (a *Adapter) Frame(s *host.Session, f host.Frame) error {
	if a.closed {
		return nil
	}
	windows := slices.Clone(a.subWindows)
	if err := a.frameWindow(f); err != nil {
		return err
	}
	for _, w := range windows {
		surface := s.SurfaceFor(w.id)
		if !surface.Valid() {
			surface = w.surface
		}
		if err := w.frameWindow(host.Frame{Surface: surface, Time: f.Time}); err != nil {
			return err
		}
	}
	return nil
}
func (a *Adapter) frameWindow(f host.Frame) (err error) {
	if a.closed || a.config == nil || !a.visible || !f.Surface.Valid() {
		return nil
	}
	if a.redraw.Swap(false) && a.config.OnRedraw != nil {
		if _, err = a.apply(a.config.OnRedraw()); err != nil {
			return err
		}
	}
	if a.closed || a.config == nil {
		return nil
	}
	if a.text != nil && a.text.err != nil {
		return a.text.err
	}
	if err = a.device.BeginGLES(f.Surface); err != nil {
		return err
	}
	ended := false
	defer func() {
		if !ended {
			_ = a.device.EndGLES(false)
		}
	}()
	a.trimPictures()
	for _, t := range a.discarded {
		a.device.DeleteGLES(t)
	}
	a.discarded = nil
	c := a.config.ClearColor
	if err = a.device.ClearGLES(gpu.Color{R: float32(c.Red), G: float32(c.Green), B: float32(c.Blue), A: float32(c.Alpha)}); err != nil {
		return err
	}
	if err = a.renderEditor(f); err != nil {
		return err
	}
	err = a.device.EndGLES(true)
	ended = true
	if err == nil {
		err = a.syncInput()
	}
	return err
}
func (a *Adapter) syncInput() error {
	if a.root().focusedWindow != a && (a.parent != nil || a.root().focusedWindow != nil) {
		return nil
	}
	if a.input == nil {
		return a.session.Platform().SetTextInput(host.TextState{})
	}
	i := a.input
	st := i.State
	runes := []rune(st.Value)
	sel := host.TextRange{Start: len(utf16.Encode(runes[:min(max(st.Selection.Start, 0), len(runes))])), End: len(utf16.Encode(runes[:min(max(st.Selection.End, 0), len(runes))]))}
	return a.session.Platform().SetTextInput(host.TextState{Active: true, Multiline: i.Multiline, Secure: i.Secure, Surrounding: st.Value, Selection: sel, Composing: st.Composing, Caret: a.inputCaret})
}
func (a *Adapter) closeWindow() {
	if a.config == nil {
		return
	}
	c := a.config
	a.frameMu.Lock()
	a.frameReady = false
	a.frameMu.Unlock()
	a.config = nil
	a.updateDropEnabled()
	if n, ok := a.session.Platform().(services.AccessibilityTree); ok && a.accessNodes != nil {
		a.serviceError = n.UpdateAccessibilityTree(nil)
	}
	a.accessNodes = nil
	_, a.accessIDs, _ = a.accessIDs.Snapshot(nil)
	for _, v := range a.webViews {
		v.Close()
	}
	a.nativeViews = nil
	if c.Web != nil {
		c.Web.Open = nil
	}
	a.config = nil
	if c.Waker != nil {
		c.Waker.Unbind()
	}
	if c.OnClosed != nil {
		c.OnClosed()
	}
}
func (a *Adapter) Close(*host.Session) {
	if native, ok := a.session.Platform().(services.Clipboard); ok {
		_ = native.WatchClipboard(nil)
	}
	if a.closed {
		return
	}
	a.closed = true
	if a.proxyRelease != nil {
		a.proxyRelease()
		a.proxyRelease = nil
	}
	if native, ok := a.session.Platform().(services.GlobalShortcut); ok && a.parent == nil {
		native.WatchShortcuts(nil)
		for key := range a.shortcuts {
			_ = native.UnregisterShortcut(key)
		}
		clear(a.shortcuts)
	}
	a.settingsMu.Lock()
	clear(a.settingsObservers)
	a.settingsMu.Unlock()
	if n, ok := a.session.Platform().(services.DeepLink); ok {
		n.WatchOpenURL(nil)
	}
	if n, ok := a.session.Platform().(services.Statusbar); ok {
		n.WatchStatusItems(nil, nil)
		for id, s := range a.statusItems {
			s.removed.Store(true)
			_ = n.RemoveStatusItem(id)
		}
		clear(a.statusItems)
	}
	a.openURL = nil
	for _, w := range slices.Clone(a.subWindows) {
		w.closeSubWindow(true)
	}
	a.releasePictures()
	a.closeWindow()
	_ = a.session.Platform().SetTextInput(host.TextState{})
	a.labels = nil
	a.rectangles = nil
}
func (a *Adapter) Diagnostics() string {
	i := a.device.GLESInfo()
	s := fmt.Sprintf("Viva native backend; %s; presents=%d draws=%d; window-maximized=%t minimized=%t fullscreen=%t", i.Version, i.Presents, i.Draws, a.maximized, a.minimized, a.fullscreen)
	if a.input != nil {
		s += fmt.Sprintf("; selection=%d:%d", a.input.State.Selection.Start, a.input.State.Selection.End)
	}
	if a.serviceError != nil {
		s += fmt.Sprintf("; service-error=%q", a.serviceError.Error())
	}
	if a.Detail != nil {
		s += "; " + a.Detail()
	}
	return s
}

func vivaKey(k host.Key) (gfx.Key, string) {
	keys := map[int32]gfx.Key{2012: gfx.KeyUp, 2013: gfx.KeyDown, 2014: gfx.KeyLeft, 2015: gfx.KeyRight, 2045: gfx.KeyAltLeft, 2046: gfx.KeyAltRight, 2047: gfx.KeyShiftLeft, 2048: gfx.KeyShiftRight, 2049: gfx.KeyTab, 2054: gfx.KeyEnter, 2055: gfx.KeyBackspace, 2068: gfx.KeyPageUp, 2069: gfx.KeyPageDown, 2070: gfx.KeyEscape, 2071: gfx.KeyDelete, 2072: gfx.KeyControlLeft, 2073: gfx.KeyControlRight, 2076: gfx.KeyMetaLeft, 2077: gfx.KeyMetaRight, 2081: gfx.KeyHome, 2082: gfx.KeyEnd}
	if key, ok := keys[k.Code]; ok {
		return key, ""
	}
	r := k.Rune
	if r == 0 {
		switch {
		case k.Code >= 2017 && k.Code <= 2042:
			r = 'a' + rune(k.Code-2017)
		case k.Code >= 2000 && k.Code <= 2009:
			r = '0' + rune(k.Code-2000)
		case k.Code == 2050:
			r = ' '
		}
	}
	if r != 0 {
		return gfx.KeyUnknown, string(r)
	}
	return gfx.KeyUnknown, ""
}

func (a *Adapter) render(f host.Frame) error {
	slices.SortStableFunc(a.rectangles, func(a, b app.BackendRectangle) int { return int(a.Layer) - int(b.Layer) })
	slices.SortStableFunc(a.labels, func(a, b label) int { return int(a.layer) - int(b.layer) })
	var views []app.BackendNativeView
	for _, v := range a.nativeViews {
		if a.webViews[v.ID] != nil && v.Bounds.Width > 0 && v.Bounds.Height > 0 {
			views = append(views, v)
		}
	}
	slices.SortStableFunc(views, func(a, b app.BackendNativeView) int { return int(a.Layer) - int(b.Layer) })
	ri, li, vi := 0, 0, 0
	d := a.device
	for ri < len(a.rectangles) || li < len(a.labels) || vi < len(views) {
		layer := uint16(65535)
		if ri < len(a.rectangles) {
			layer = a.rectangles[ri].Layer
		}
		if li < len(a.labels) && a.labels[li].layer < layer {
			layer = a.labels[li].layer
		}
		if vi < len(views) && views[vi].Layer < layer {
			layer = views[vi].Layer
		}
		var primitives []gpu.Primitive
		for ri < len(a.rectangles) && a.rectangles[ri].Layer == layer {
			r := a.rectangles[ri]
			ri++
			v := gpu.Primitive{Bounds: gpu.Rect(r.Bounds), Color: gpu.Color{R: r.Color.Red, G: r.Color.Green, B: r.Color.Blue, A: r.Color.Alpha}, Radius: r.Radius, Layer: r.Layer, Clipped: r.Clipped, Clip: gpu.Rect(r.Clip), EdgeMask: r.EdgeMask, Shaded: r.Shade.On}
			switch r.Kind {
			case app.BackendTriangleKind:
				v.Kind = gpu.Triangle
				for i := range r.Points {
					v.Points[i] = gpu.Point(r.Points[i])
				}
				for i := range r.Shade.Colors {
					c := r.Shade.Colors[i]
					v.Shades[i] = gpu.Color{R: c.Red, G: c.Green, B: c.Blue, A: c.Alpha}
				}
			case app.BackendShadowKind:
				v.Kind = gpu.Shadow
				v.ShadowOffset = gpu.Point{X: r.Shadow.OffsetX, Y: r.Shadow.OffsetY}
				v.ShadowSpread = r.Shadow.Spread
				v.ShadowBlur = r.Shadow.Blur
			}
			primitives = append(primitives, v)
		}
		if err := d.DrawGLES(primitives); err != nil {
			return err
		}
		for li < len(a.labels) && a.labels[li].layer == layer {
			l := a.labels[li]
			li++
			p := l.picture
			if p.texture == 0 {
				t, err := d.UploadGLES(host.Pixels{Bytes: p.pix, Width: p.width, Height: p.height, Stride: p.stride, Format: host.BGRA})
				if err != nil {
					return err
				}
				p.texture = t
			}
			p.used = a.pictureClock
			if err := d.TextureGLES(p.texture, gpu.Rect{X: l.x, Y: l.y, Width: l.width, Height: l.height}, l.clip, l.clipped); err != nil {
				return err
			}
		}
		for vi < len(views) && views[vi].Layer == layer {
			if renderer, ok := d.(gpu.NativeViewsGLES); ok {
				if err := renderer.ClearRegionGLES(gpu.Rect(views[vi].Bounds)); err != nil {
					return err
				}
			} else {
				return fmt.Errorf("%w: native view compositing", app.ErrUnsupported)
			}
			vi++
		}
	}
	return nil
}

func vivaModifier(code int32) gfx.Modifiers {
	switch code {
	case 2047, 2048:
		return gfx.ModifierShift
	case 2072, 2073:
		return gfx.ModifierControl
	case 2045, 2046:
		return gfx.ModifierAlt
	case 2076, 2077:
		return gfx.ModifierMeta
	}
	return 0
}

func (a *Adapter) clipboardEdit(action byte) error {
	if a.input == nil {
		return nil
	}
	io := a.Services()
	if io.ClipboardText == nil || io.SetClipboardText == nil {
		return host.ErrUnsupported
	}
	event, changed, err := app.BackendTextClipboardEvent(a.input.State, a.input.Secure, action, io.ClipboardText, io.SetClipboardText)
	if err != nil {
		return err
	}
	if changed {
		return a.edit(event)
	}
	return nil
}
