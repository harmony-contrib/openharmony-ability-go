//go:build mygo_host && !js

// Package mygo implements MyGo's formal native backend on an Ability host.
// Applications use the unchanged App.Run, NewWindow and ui.View entry points.
package mygo

import (
	"errors"
	"fmt"
	fontapi "github.com/egoist/mygo/host/text"
	"github.com/harmony-contrib/openharmony-ability-go/internal/filewatch"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"slices"
	"sync/atomic"
	"time"
	"unicode/utf16"

	backend "github.com/egoist/mygo/host"
	"github.com/egoist/mygo/host/gles"
	"github.com/egoist/mygo/host/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
)

type Adapter struct {
	badge                      string
	pointerID                  int32
	dragSource                 *window
	applicationMenu, popupMenu *backend.Menu
	popupWindow                *window
	popupWait                  *popupWait
	editMenuWindow             *window
	editMenuGen                uint64
	hotkeys                    map[int]string
	trays                      map[string]*tray
	initialURLRead             bool
	nextView                   uint64
	declaredSchemes            map[string]bool
	ephemeralStore             *webDataStore
	active, activeKnown        bool
	systemWatched              bool
	powerWatched               bool
	networkWatched             bool
	savedLocale                string
	localeKnown                bool
	localeInfo                 services.LocaleRegionInfo
	packageKnown               bool
	packageInfo                services.PackageMetadata
	nowPlayingActive           bool

	serviceError  error
	notifications map[string]bool
	awake         int
	backend.Base
	session       *host.Session
	device        gpu.NativeGLES
	executor      host.Executor
	fonts         *fontProvider
	handler       backend.AppHandler
	stopped       func()
	proxyRelease  func()
	videoRelease  func()
	videos        *videoGroup
	pluginEvents  func(plugin, name string, data []byte)
	pluginWatched bool
	customPlugins map[string]services.PluginHandler
	pluginViews   map[string]PluginViewFactory
	cameras       map[int]*cameraPluginView
	nextPluginID  int
	navWatched    bool
	activeTabs    *mobileTabBar
	mobileShown   []*window
	windows       []*window
	nextWindow    int
	mainAllocated bool
	closed        bool
	err           error
	framed        uint64
	Detail        func() string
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
func (a *Adapter) DeviceType() string {
	if a.session == nil {
		return ""
	}
	if d, ok := a.session.Platform().(services.DeviceInfo); ok {
		return d.DeviceType()
	}
	return ""
}
func (a *Adapter) IsDesktop() bool {
	if a.session == nil {
		return false
	}
	if d, ok := a.session.Platform().(services.DeviceInfo); ok {
		return d.IsDesktop()
	}
	return false
}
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
	a.watchSystemEvents()
	if a.fonts != nil {
		return a.fonts.Error()
	}
	return nil
}
func (a *Adapter) ReplaceFile(target, replacement string) error {
	return filewatch.ReplaceFile(target, replacement)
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
func (a *Adapter) Step() { _ = a.session.Step() }
func (a *Adapter) Quit() { _ = a.session.Post(func() { _ = a.session.Exit() }) }
func (a *Adapter) NewWindow(opts *backend.WindowOptions, h backend.WindowHandler) (backend.Window, error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	if opts == nil {
		return nil, fmt.Errorf("mygo: nil window options")
	}
	w := &window{a: a, handler: h, opts: *opts, hasShadow: opts.HasShadow}
	if opts.Flyout != nil {
		f := *opts.Flyout
		w.flyout = &f
		w.opts.Frameless = true
		w.opts.Transparent = true
		w.opts.SkipTaskbar = true
		w.opts.Focusable = f.Focusable
		w.opts.AlwaysOnTop = true
	} else if opts.Panel {
		w.opts.Frameless = true
		w.opts.SkipTaskbar = true
		w.opts.AlwaysOnTop = true
	}
	if a.mainAllocated {
		a.nextWindow++
		w.id = a.nextWindow
		if a.mobileNavigationEnabled() {
			w.logical = true
		} else if _, ok := a.session.Platform().(services.MultiWindow); ok {
			w.id = -w.id
		}
	} else {
		a.mainAllocated = true
	}
	w.focused = w.id == 0
	w.handle = uintptr(a.nextWindow + 1)
	if ip, ok := a.session.Platform().(services.InsetsProvider); ok && w.id >= 0 {
		in := ip.Insets(w.hostWindowID())
		w.insets = backend.Insets{Top: in.Top, Left: in.Left, Bottom: in.Bottom, Right: in.Right}
	}
	a.windows = append(a.windows, w)
	if w.id == 0 && !a.IsDesktop() {
		a.syncBackAvailable()
	}
	if !w.logical {
		if err := w.ensureSubWindow(); err != nil && !errors.Is(err, host.ErrSurfaceLost) {
			a.removeWindow(w)
			return nil, err
		}
	}
	w.minimum, w.maximum = opts.MinSize, opts.MaxSize
	if !opts.Surface {
		v, err := w.createWebView(&w.opts, h, false)
		if err != nil {
			a.removeWindow(w)
			if w.id == 0 {
				a.mainAllocated = false
			}
			if w.created {
				_ = a.session.Platform().(services.MultiWindow).DestroySubWindow(w.id)
			}
			return nil, err
		}
		w.page = v
	}
	if w.id < 0 {
		// Resolve density-dependent options once the main surface exists.
		w.pendingWindow = append(w.pendingWindow, w.applyInitialOptions)
	} else if !w.logical {
		w.applyInitialOptions()
		w.prewarmRenderer()
	}
	_ = a.session.Post(func() {
		if !w.closed {
			w.enableAccessibility()
			if w.focused {
				w.handler.Focused()
				w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFocus})
			}
			w.RequestFrame()
		}
	})
	return w, nil
}
func (a *Adapter) windowByID(id int) *window {
	for _, w := range a.windows {
		if w.id == id && !w.closed {
			return w
		}
	}
	return nil
}
func (a *Adapter) mainWindow() *window { return a.windowByID(0) }
func (a *Adapter) removeWindow(w *window) {
	if i := slices.Index(a.windows, w); i >= 0 {
		a.windows = slices.Delete(a.windows, i, i+1)
	}
}
func (a *Adapter) Event(s *host.Session, e host.Event) error {
	if e.Kind == host.DisplaysChanged || e.Kind == host.ConfigurationChanged || e.Kind == host.Foreground {
		for _, w := range a.windows {
			reseed := w.id > 0 && w.wantShow && !w.currentSurface().Valid()
			w.invalidateDisplay()
			if reseed {
				w.refreshSeededDisplay()
			}
		}
	}
	if e.Kind == host.DisplaysChanged {
		if !a.closed && a.handler != nil {
			a.handler.DisplaysChanged()
		}
		return nil
	}
	w := a.windowByID(e.WindowID)
	switch e.Kind {
	case host.ConfigurationChanged, host.Foreground, host.Background, host.LowMemory:
		w = a.mainWindow()
	}
	if e.WindowID == 0 && a.mobileNavigationEnabled() {
		if main := a.mainWindow(); main != nil && !main.closed {
			switch e.Kind {
			case host.SurfaceCreated, host.SurfaceChanged, host.SurfaceMoved:
				main.surface = e.Surface
				main.surface.WindowID = 0
			case host.SurfaceDestroyed:
				main.surface = host.Surface{WindowID: 0}
			}
		}
		if active := a.activeMobileWindow(); active != nil {
			w = active
		}
		if e.Kind == host.InsetsChanged {
			next := backend.Insets{Top: e.Insets.Top, Left: e.Insets.Left, Bottom: e.Insets.Bottom, Right: e.Insets.Right}
			for _, mw := range a.windows {
				if !mw.closed && mw != w {
					mw.insets = next
				}
			}
		}
	}
	if e.Kind == host.DragEnd {
		if a.dragSource != nil && a.dragSource == w {
			a.dragEnded(e.Drag)
		}
		return nil
	}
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
			w.titleBarKnown = false
			if fullscreen {
				w.handler.EnteredFullScreen()
			} else {
				w.handler.LeftFullScreen()
			}
			if !w.opts.Frameless && !w.opts.HideWindowButtons && (w.opts.TitleBarStyle == "hidden" || w.opts.TitleBarStyle == "hiddenInset") {
				w.handler.TitleBarChanged()
			}
		}
		return nil
	case host.WindowClosed:
		if w.id > 0 {
			w.created = false
			w.close(false)
		}
		return nil
	case host.CloseRequested:
		if w.id > 0 {
			if w.handler.ShouldClose() {
				w.Close()
			}
			return nil
		}
		if a.handler != nil && a.handler.QuitRequested() {
			a.Quit()
		}
		return nil
	case host.BackPressed:
		return w.handleBackPress()
	case host.InsetsChanged:
		next := backend.Insets{Top: e.Insets.Top, Left: e.Insets.Left, Bottom: e.Insets.Bottom, Right: e.Insets.Right}
		if next != w.insets {
			w.insets = next
			w.RequestFrame()
		}
		return nil
	case host.SurfaceMoved:
		if !w.displaySeeded {
			w.invalidateDisplay()
		}
		w.surface = e.Surface
		w.surface.WindowID = w.id
		if e.Insets != (host.Insets{}) {
			w.insets = backend.Insets{Top: e.Insets.Top, Left: e.Insets.Left, Bottom: e.Insets.Bottom, Right: e.Insets.Right}
		}
		w.handler.Moved()
		w.SetTextInput(w.input)
		if w.accessTree != nil {
			w.UpdateAccessibility(w.accessTree)
		}
		return a.err
	case host.SurfaceCreated, host.SurfaceChanged:
		if e.Kind == host.SurfaceCreated && w.id > 0 && w.displaySeeded {
			w.displaySeeded = false
		} else {
			w.invalidateDisplay()
		}
		w.titleBarKnown = false
		if w.id == 0 {
			for _, sub := range append([]*window(nil), a.windows...) {
				if sub.id < 0 {
					if err := sub.ensureSubWindow(); err != nil {
						a.serviceError = err
					}
				}
			}
		}
		w.surface = e.Surface
		w.surface.WindowID = w.id
		if e.Insets != (host.Insets{}) {
			w.insets = backend.Insets{Top: e.Insets.Top, Left: e.Insets.Left, Bottom: e.Insets.Bottom, Right: e.Insets.Right}
		}
		if e.Kind == host.SurfaceCreated && w.id > 0 && w.wantShow {
			w.visible = true
		}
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
		ev.Kind = backend.SurfaceResize
		if e.Kind == host.SurfaceCreated && w.id > 0 && w.opts.Surface && w.visible && w.currentSurface().Valid() {
			// Commit the sub-window's initial frame synchronously before Resized()
			// (which may query window geometry for StateKey) or menu sync so
			// OnSurfaceCreated completes with frame 1 already in the BufferQueue.
			ev.Mods = w.mods
			w.handler.SurfaceEvent(ev)
			if !w.closed && !w.framing && a.err == nil && w.currentSurface().Valid() {
				w.deliverFrame()
			}
			if !w.closed {
				w.handler.Resized()
			}
			if w.pendingMenu {
				w.pendingMenu = false
				_ = a.session.Post(func() {
					if !w.closed && !a.closed {
						w.syncPendingMenu()
					}
				})
			}
			return a.err
		}
		w.handler.Resized()
		if w.pendingMenu {
			w.pendingMenu = false
			w.syncPendingMenu()
		}
		w.RequestFrame()
	case host.SurfaceDestroyed, host.Background:
		if e.Kind == host.SurfaceDestroyed {
			w.invalidateDisplay()
			w.surface = host.Surface{WindowID: w.id}
		} else {
			a.setActive(false)
		}
		w.cancelTouches()
		w.mods = 0
		w.focused = false
		w.handler.Blurred()
		ev.Kind = backend.SurfaceBlur
	case host.Foreground:
		a.setActive(true)
		w.focused = true
		ev.Kind = backend.SurfaceShown
		w.RequestFrame()
	case host.FocusChanged:
		w.focused = e.Focused
		ev.Kind = backend.SurfaceBlur
		if e.Focused {
			a.setActive(true)
			w.handler.Focused()
			ev.Kind = backend.SurfaceFocus
		} else {
			w.cancelTouches()
			w.mods = 0
			w.handler.Blurred()
			if w.flyout != nil && w.flyout.Focusable && w.handler != nil && w.handler.ShouldClose() {
				w.handler.SurfaceEvent(ev)
				w.Close()
				return a.err
			}
		}
	case host.PointerInput:
		p := e.Pointer
		if p.Touch {
			w.handleTouch(e)
			return a.err
		}
		if p.Action != host.PointerLeave {
			a.pointerID = p.ID
		}
		ev.X, ev.Y = p.X, p.Y
		ev.Button = max(0, int(p.Button)-1)
		ev.Pointer = backend.PointerMouse
		switch p.Action {
		case host.PointerMove:
			ev.Kind = backend.PointerMove
		case host.PointerDown:
			ev.Kind = backend.PointerDown
			counted := w.clicks.Press(ev.Button, p.X, p.Y, uint32(e.Time.UnixMilli()), backend.DoubleClick{Time: 500 * time.Millisecond, DX: 5, DY: 5})
			if e.ClickCount > counted {
				counted = e.ClickCount
			}
			w.lastClicks = max(1, counted)
			ev.Clicks = w.lastClicks
		case host.PointerUp:
			ev.Kind = backend.PointerUp
			ev.Clicks = max(1, w.lastClicks)
		case host.PointerLeave:
			ev.Kind = backend.PointerLeave
		case host.PointerCancel:
			ev.Kind = backend.PointerCancel
		}
	case host.ScrollInput:
		ev.X, ev.Y = e.Pointer.X, e.Pointer.Y
		ev.Kind = backend.PointerScroll
		ev.DX, ev.DY = e.X, e.Y
		ev.Precise = e.Precise
	case host.KeyInput:
		ev.Code = ohosKeyCode(e.Key.Code)
		modifier := keyModifier(e.Key.Code)
		if modifier != 0 {
			if e.Key.Down {
				w.mods |= modifier
			} else {
				w.mods &^= modifier
			}
			ev.Kind = backend.ModifiersChanged
		} else {
			ev.Key = mygoKey(e.Key)
			ev.PhysicalKey = ev.Key
			if ev.Key == backend.KeyUnknown && ev.Code != backend.CodeUnknown {
				ev.Kind = backend.RawKeyReleased
				if e.Key.Down {
					ev.Kind = backend.RawKeyPressed
				}
			} else {
				ev.Kind = backend.KeyReleased
				if e.Key.Down {
					ev.Kind = backend.KeyPressed
				}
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
		a.localeKnown = false
		w.accessibilityEnabled(e.Configuration.AccessibilityEnabled)
		if a.handler != nil {
			a.handler.ThemeChanged()
		}
		return nil
	default:
		return nil
	}
	ev.Mods = w.mods
	w.handler.SurfaceEvent(ev)
	return a.err
}
func (w *window) deliverFrame() {
	w.requested.Store(false)
	w.framing = true
	defer func() { w.framing = false }()
	// Framework callbacks run outside the renderer's native context lease.
	w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.SurfaceFrame})
}

func (a *Adapter) Frame(s *host.Session, f host.Frame) error {
	a.err = nil
	requeue := false
	for _, w := range append([]*window(nil), a.windows...) {
		if w.closed || !w.currentSurface().Valid() {
			if !w.closed && a.mobileNavigationEnabled() {
				w.requested.Store(false)
			}
			continue
		}
		if w.framing {
			requeue = true
			continue
		}
		w.deliverFrame()
		if a.err != nil {
			return a.err
		}
	}
	if requeue {
		_ = s.RequestFrame()
	}
	if a.fonts != nil {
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
	a.closeCameras()
	if a.videoRelease != nil {
		a.videoRelease()
		a.videoRelease = nil
	}
	if a.videos != nil {
		a.videos.close()
	}
	if ph, ok := a.session.Platform().(services.PluginHost); ok {
		ph.WatchPluginEvents(nil)
	}
	if a.proxyRelease != nil {
		a.proxyRelease()
		a.proxyRelease = nil
	}
	if n, ok := a.session.Platform().(services.DeepLink); ok {
		n.WatchOpenURL(nil)
	}
	if n, ok := a.session.Platform().(services.SystemDetails); ok {
		n.WatchSystemEvents(services.SystemEventCallbacks{})
	}
	if a.ephemeralStore != nil {
		a.ephemeralStore.Close()
	}
	if n, ok := a.session.Platform().(services.Menu); ok {
		n.WatchMenu(nil, nil)
	}
	if n, ok := a.session.Platform().(services.Navigation); ok {
		n.WatchNavigation(services.NavigationCallbacks{})
	}
	a.activeTabs = nil
	a.mobileShown = nil
	if cw, ok := a.session.Platform().(services.MenuCloseWatcher); ok {
		cw.WatchMenuClose(nil)
	}
	if a.popupWait != nil {
		a.popupWait.done = true
		a.popupWait = nil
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
	for _, w := range append([]*window(nil), a.windows...) {
		w.Close()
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
	if w := a.mainWindow(); w != nil {
		status += fmt.Sprintf("; window-maximized=%t minimized=%t fullscreen=%t", w.maximized, w.minimized, w.fullscreen)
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
	ignoresMouse        bool
	mods                backend.Modifiers
	clicks              backend.ClickCounter
	lastClicks          int
	touch               touchState
	hasShadow           bool
	inputRegion         []backend.Rect
	inputRegionSet      bool
	vibrancy            string
	materialShown       bool
	flyout              *backend.Flyout
	handle              uintptr
	id                  int
	surface             host.Surface
	created             bool
	displaySeeded       bool
	colorKnown          bool
	colorCapabilities   services.DisplayColorInfo
	colorUnavailable    uint8
	refreshRateKnown    bool
	refreshRate         float64
	titleBarKnown       bool
	titleBar            backend.TitleBar
	wantShow, wantFocus bool
	pendingMenu         bool
	pendingWindow       []func()

	accessIDs       services.AccessibilityIDs
	accessibilityOn bool
	accessTree      *backend.AccessTree
	dragState       dragState

	insets           backend.Insets
	backAvailable    bool
	magnifierVisible bool
	magnifierX       float64
	magnifierY       float64
	barItems         []backend.BarItem
	logical          bool
	tabBar           *mobileTabBar
	tabIndex         int
	pushedParent     *window
	stackDepth       int

	presenter         pixelPresenter
	createPresenter   func() (pixelPresenter, error)
	prewarmedRenderer render.Renderer
	menu              *backend.Menu
	page              *webView
	webViews          map[string]*webView
	pluginViews       map[int]backend.WebView

	backend.WindowBase
	a                                 *Adapter
	handler                           backend.WindowHandler
	opts                              backend.WindowOptions
	closed, visible, focused, framing bool
	minimized, maximized, fullscreen  bool
	minimum, maximum                  backend.Size
	cursorState                       services.CursorState
	customCursor                      backend.Cursor
	customCursorSize                  int
	requested                         atomic.Bool
	input                             backend.TextInputState
	context                           backend.TextContext
	composition                       backend.InputComposition
}

func (w *window) syncPendingMenu() {
	if w.a.applicationMenu != nil {
		w.SetMenu(w.menu)
	}
	if w.opts.AutoHideMenu {
		w.SetAutoHideMenu(true)
	}
}
func (w *window) Surface() backend.Surface {
	if !w.opts.Surface {
		return nil
	}
	return w
}
func (w *window) SetTitle(v string) {
	w.opts.Title = v
	if w.logical {
		return
	}
	w.queueWindow(services.WindowRequest{Action: services.WindowTitle, Text: v}, nil)
}
func (w *window) Title() string { return w.opts.Title }
func (w *window) Bounds() backend.Rect {
	if g, space, supported, err := w.desktopGeometry(); supported {
		if err != nil {
			w.a.serviceError = err
			return backend.Rect{}
		}
		r, _ := space.RectOnDisplay(g.DisplayID, g.Bounds)
		return backend.Rect(r)
	}
	a, b, _ := w.Size()
	s := w.currentSurface().Scale
	if s <= 0 {
		s = 1
	}
	return backend.Rect{X: int(w.currentSurface().OriginX / s), Y: int(w.currentSurface().OriginY / s), Width: int(a), Height: int(b)}
}
func (w *window) ContentBounds() backend.Rect {
	if g, space, supported, err := w.desktopGeometry(); supported {
		if err != nil {
			w.a.serviceError = err
			return backend.Rect{}
		}
		content := g.ContentBounds
		if g.HasComponentBounds {
			content = g.ComponentBounds
		}
		r, _ := space.RectOnDisplay(g.DisplayID, content)
		return backend.Rect(r)
	}
	return w.Bounds()
}
func (w *window) IsVisible() bool { return w.visible && !w.closed }
func (w *window) Show() {
	w.wantShow, w.wantFocus = true, w.opts.Focusable
	if w.logical {
		w.visible = true
		if w.page != nil && w.a.activeMobileWindow() == w {
			w.syncPage()
		}
		if w.a.activeMobileWindow() == w {
			w.RequestFrame()
		}
		return
	}
	w.refreshSeededDisplay()
	w.queueWindow(services.WindowRequest{Action: services.WindowShow}, func() {
		w.visible = true
		if w.page != nil {
			w.syncPage()
		}
		w.RequestFrame()
	})
}
func (w *window) ShowInactive() { w.Show(); w.wantFocus = false }
func (w *window) Hide() {
	if w.logical {
		w.visible = false
		if w.page != nil {
			w.syncPage()
		}
		return
	}
	w.queueWindow(services.WindowRequest{Action: services.WindowHide}, func() {
		w.visible = false
		if w.page != nil {
			w.syncPage()
		}
	})
}
func (w *window) IsFocused() bool { return w.focused && !w.closed }
func (w *window) Focus() {
	if !w.logical {
		w.queueWindow(services.WindowRequest{Action: services.WindowFocus}, nil)
	}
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
func (w *window) Close()            { w.close(true) }
func (w *window) close(destroy bool) {
	if w.closed {
		return
	}
	w.closed = true
	if w.a.popupWait != nil && w.a.popupWait.window == w {
		w.a.popupWait.done = true
		w.a.Wake()
	}
	if w.a.editMenuWindow == w {
		w.a.editMenuGen++
		w.a.editMenuWindow = nil
	}
	if w.backAvailable || w.stackDepth > 1 || w.pushedParent != nil {
		w.backAvailable = false
		w.stackDepth = 0
		w.pushedParent = nil
		w.a.syncBackAvailable()
	}
	w.a.unshowMobile(w)
	w.CancelDataDrag()
	if len(w.dragState.formats) > 0 {
		if n, ok := w.a.session.Platform().(services.Drag); ok {
			w.a.serviceError = n.SetDropEnabled(false)
		}
	}
	if w.accessTree != nil && w.id >= 0 {
		if n, ok := w.a.session.Platform().(services.AccessibilityTree); ok {
			w.a.serviceError = n.UpdateAccessibilityTree(w.id, nil)
		}
	}
	for _, v := range w.webViews {
		v.Close()
	}
	for _, pv := range w.pluginViews {
		pv.Close()
	}
	w.pluginViews = nil
	if w.prewarmedRenderer != nil {
		w.prewarmedRenderer.Release()
		w.prewarmedRenderer = nil
	}
	// Content releases its renderer through the renderer-owned resource lease.
	// No outer lease is held when a UI callback closes its own window.
	w.a.removeWindow(w)
	w.handler.Closed()
	w.pendingWindow = nil
	w.surface = host.Surface{WindowID: w.id}
	if destroy && !w.logical && w.id > 0 && w.a.session != nil {
		if mw, ok := w.a.session.Platform().(services.MultiWindow); ok && w.created {
			w.a.serviceError = mw.DestroySubWindow(w.id)
		}
	}
	w.created = false
}
func (w *window) Handle() uintptr {
	if w.handle != 0 {
		return w.handle
	}
	return uintptr(w.id + 1)
}
func (w *window) Native() backend.SurfaceNative { return backend.SurfaceNative{} }
func (w *window) prewarmRenderer() {
	if w.closed || w.id <= 0 || !w.opts.Surface || w.prewarmedRenderer != nil || w.a.device == nil {
		return
	}
	if _, ok := w.a.device.(gpu.ResourceGLES); !ok {
		return
	}
	if r, err := w.makeRenderer(); err == nil {
		w.prewarmedRenderer = r
	}
}
func (w *window) NewRenderer() (render.Renderer, error) {
	if r := w.prewarmedRenderer; r != nil {
		w.prewarmedRenderer = nil
		return r, nil
	}
	return w.makeRenderer()
}
func (w *window) makeRenderer() (render.Renderer, error) {
	if _, ok := w.a.device.(gpu.ColorGLES); !ok {
		return newLeasedRenderer(w, func() (render.Renderer, error) { return gles.New(glContext{w.a.device}, false) })
	}
	r, err := newLeasedRenderer(w, func() (render.Renderer, error) {
		c, err := gles.NewColor(glContext{w.a.device}, false)
		if err != nil {
			return nil, err
		}
		if err = c.SetExtendedVideoUpload(func(token uintptr, texture uint32, white, peak float32) error {
			return w.a.videos.uploadExtended(token, texture, white, peak)
		}); err != nil {
			c.Release()
			return nil, err
		}
		return c, nil
	})
	if err == nil {
		r.(*leasedRenderer).colorAware = true
	}
	return r, err
}

type glContext struct{ device gpu.NativeGLES }

func (c glContext) Resolve(n string) uintptr { return c.device.GLESProcAddress(n) }
func (c glContext) Identity() uintptr        { return c.device.GLESIdentity() }
func (w *window) Size() (float64, float64, float64) {
	s := w.currentSurface()
	if !s.Valid() {
		return 0, 0, 1
	}
	a, b := s.LogicalSize()
	return a, b, s.Scale
}

// Detached native content has no drawable target; framework layout may still
// receive focus/blur and posted callbacks without attempting CPU presentation.
func (w *window) Occluded() bool { return !w.currentSurface().Valid() || !w.visible || w.closed }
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
func (a *Adapter) setActive(active bool) {
	if a.closed || a.handler == nil {
		return
	}
	if a.activeKnown && a.active == active {
		return
	}
	a.active, a.activeKnown = active, true
	if active {
		a.handler.DidBecomeActive()
	} else {
		a.handler.DidResignActive()
	}
}
func ohosKeyCode(code int32) backend.KeyCode {
	if code == 2000 {
		return backend.CodeDigit0
	}
	if code >= 2001 && code <= 2009 {
		return backend.CodeDigit1 + backend.KeyCode(code-2001)
	}
	if code >= 2017 && code <= 2042 {
		return backend.CodeKeyA + backend.KeyCode(code-2017)
	}
	if code >= 2090 && code <= 2101 {
		return backend.CodeF1 + backend.KeyCode(code-2090)
	}
	if code >= 2104 && code <= 2112 {
		return backend.CodeNumpad1 + backend.KeyCode(code-2104)
	}
	switch code {
	case 2012:
		return backend.CodeArrowUp
	case 2013:
		return backend.CodeArrowDown
	case 2014:
		return backend.CodeArrowLeft
	case 2015:
		return backend.CodeArrowRight
	case 2043:
		return backend.CodeComma
	case 2044:
		return backend.CodePeriod
	case 2045:
		return backend.CodeAltLeft
	case 2046:
		return backend.CodeAltRight
	case 2047:
		return backend.CodeShiftLeft
	case 2048:
		return backend.CodeShiftRight
	case 2049:
		return backend.CodeTab
	case 2050:
		return backend.CodeSpace
	case 2054:
		return backend.CodeEnter
	case 2055:
		return backend.CodeBackspace
	case 2056:
		return backend.CodeBackquote
	case 2057:
		return backend.CodeMinus
	case 2058:
		return backend.CodeEqual
	case 2059:
		return backend.CodeBracketLeft
	case 2060:
		return backend.CodeBracketRight
	case 2061:
		return backend.CodeBackslash
	case 2062:
		return backend.CodeSemicolon
	case 2063:
		return backend.CodeQuote
	case 2064:
		return backend.CodeSlash
	case 2067:
		return backend.CodeContextMenu
	case 2068:
		return backend.CodePageUp
	case 2069:
		return backend.CodePageDown
	case 2070:
		return backend.CodeEscape
	case 2071:
		return backend.CodeDelete
	case 2072:
		return backend.CodeControlLeft
	case 2073:
		return backend.CodeControlRight
	case 2074:
		return backend.CodeCapsLock
	case 2075:
		return backend.CodeScrollLock
	case 2076:
		return backend.CodeSuperLeft
	case 2077:
		return backend.CodeSuperRight
	case 2079:
		return backend.CodePrintScreen
	case 2080:
		return backend.CodePause
	case 2081:
		return backend.CodeHome
	case 2082:
		return backend.CodeEnd
	case 2083:
		return backend.CodeInsert
	case 2102:
		return backend.CodeNumLock
	case 2103:
		return backend.CodeNumpad0
	case 2113:
		return backend.CodeNumpadDivide
	case 2114:
		return backend.CodeNumpadMultiply
	case 2115:
		return backend.CodeNumpadSubtract
	case 2116:
		return backend.CodeNumpadAdd
	case 2117:
		return backend.CodeNumpadDecimal
	case 2118:
		return backend.CodeNumpadComma
	case 2119:
		return backend.CodeNumpadEnter
	case 2120:
		return backend.CodeNumpadEqual
	}
	return backend.CodeUnknown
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
	if k.Code >= 2090 && k.Code <= 2101 {
		return backend.KeyF1 + backend.Key(k.Code-2090)
	}
	return backend.KeyForRune(k.Rune)
}

var _ backend.Backend = (*Adapter)(nil)
var _ backend.Window = (*window)(nil)
var _ backend.Surface = (*window)(nil)
