//go:build mygo_host && !js

package mygo

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo/audio"
	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func (a *Adapter) system() (services.System, error) {
	if s, ok := a.session.Platform().(services.System); ok {
		return s, nil
	}
	return nil, host.ErrUnsupported
}
func (a *Adapter) queueWindow(r services.WindowRequest, applied func()) {
	_ = a.session.Post(func() {
		if a.closed {
			return
		}
		s, e := a.system()
		if e == nil {
			e = s.WindowOperation(r)
		}
		if e != nil {
			a.serviceError = e
			return
		}
		if applied != nil {
			applied()
		}
	})
}

func (w *window) configure(r services.WindowRequest) error {
	if err := w.ensureSubWindow(); err != nil {
		return err
	}
	r.WindowID = w.id
	system, err := w.a.system()
	if err != nil {
		return err
	}
	return system.WindowOperation(r)
}
func (w *window) WindowOperation(r services.WindowRequest) error { return w.configure(r) }
func (w *window) queueWindow(r services.WindowRequest, applied func()) {
	w.queueMutation(func() error { return w.configure(r) }, applied)
}

func (w *window) queueMutation(apply func() error, applied func()) {
	var run func()
	run = func() {
		if w.closed || w.a.closed {
			return
		}
		if err := apply(); err != nil {
			if errors.Is(err, host.ErrSurfaceLost) && w.id < 0 {
				w.pendingWindow = append(w.pendingWindow, run)
			} else {
				w.a.serviceError = err
			}
			return
		}
		if applied != nil {
			applied()
		}
	}
	_ = w.a.session.Post(run)
}
func (w *window) queryState(maximized bool) (bool, error) {
	if err := w.ensureSubWindow(); err != nil {
		return false, err
	}
	if mw, ok := w.a.session.Platform().(services.MultiWindow); ok {
		return mw.WindowStateFor(w.id, maximized)
	}
	if w.id != 0 {
		return false, host.ErrUnsupported
	}
	system, err := w.a.system()
	if err != nil {
		return false, err
	}
	return system.WindowState(maximized)
}

type dialogs struct{ a *Adapter }

func (a *Adapter) Dialogs() backend.Dialogs { return dialogs{a} }
func filters(values []backend.FileFilter) []services.FileFilter {
	var out []services.FileFilter
	for _, f := range values {
		var patterns []string
		for _, ext := range f.Extensions {
			ext = strings.TrimSpace(ext)
			if ext == "*" || ext == "*.*" {
				patterns = append(patterns, "*")
			} else if ext = strings.TrimPrefix(strings.TrimPrefix(ext, "*"), "."); ext != "" {
				patterns = append(patterns, "."+ext)
			}
		}
		out = append(out, services.FileFilter{Name: f.Name, Pattern: strings.Join(patterns, ";")})
	}
	return out
}
func (d dialogs) dialogParent(parent backend.Window) (int, bool) {
	if w, ok := parent.(*window); ok && !w.closed && w.id >= 0 {
		return w.id, true
	}
	for _, w := range d.a.windows {
		if !w.closed && w.focused && w.id >= 0 {
			return w.id, true
		}
	}
	return 0, false
}
func (d dialogs) ShowOpenDialog(parent backend.Window, o *backend.OpenDialogOptions, done func([]string, error)) {
	_ = d.a.session.Post(func() {
		s, e := d.a.system()
		if e != nil {
			done(nil, e)
			return
		}
		kind := "open-file"
		if o.OpenDirectories {
			kind = "open-folder"
			if o.OpenFiles {
				kind = "open-mixed"
			}
		}
		parentID, hasParent := d.dialogParent(parent)
		paths, e := s.ChooseFiles(services.FileDialog{Kind: kind, Multiple: o.Multiple, DefaultLocation: o.DefaultPath, Filters: filters(o.Filters), HasParentWindow: hasParent, ParentWindowID: parentID})
		done(paths, e)
	})
}
func (d dialogs) ShowSaveDialog(parent backend.Window, o *backend.SaveDialogOptions, done func(string, error)) {
	_ = d.a.session.Post(func() {
		s, e := d.a.system()
		if e != nil {
			done("", e)
			return
		}
		parentID, hasParent := d.dialogParent(parent)
		paths, e := s.ChooseFiles(services.FileDialog{Kind: "save-file", DefaultLocation: filepath.Dir(o.DefaultPath), SuggestedName: filepath.Base(o.DefaultPath), Filters: filters(o.Filters), HasParentWindow: hasParent, ParentWindowID: parentID})
		value := ""
		if len(paths) > 0 {
			value = paths[0]
		}
		done(value, e)
	})
}
func (d dialogs) ShowMessageBox(parent backend.Window, o *backend.MessageBoxOptions, done func(backend.MessageBoxResult, error)) {
	_ = d.a.session.Post(func() {
		s, e := d.a.system()
		if e != nil {
			done(backend.MessageBoxResult{}, e)
			return
		}
		level := uint32(0)
		if o.Type == "warning" {
			level = 1
		} else if o.Type == "error" {
			level = 2
		}
		buttons := o.Buttons
		if len(buttons) == 0 {
			buttons = []string{"OK"}
		}
		prompt := services.Prompt{Message: o.Message, Detail: o.Detail, Level: level, Buttons: buttons, CancelIndex: o.CancelID}
		if w, ok := parent.(*window); ok {
			prompt.WindowID = w.id
		}
		if o.CheckboxLabel != "" {
			native, ok := d.a.session.Platform().(services.PromptChoices)
			if !ok {
				done(backend.MessageBoxResult{}, backend.ErrUnsupported)
				return
			}
			result, err := native.ShowPromptChoice(prompt, services.PromptChoice{Label: o.CheckboxLabel, Checked: o.CheckboxChecked})
			done(backend.MessageBoxResult{Response: result.Index, CheckboxChecked: result.Checked}, err)
			return
		}
		index, e := s.ShowPrompt(prompt)
		done(backend.MessageBoxResult{Response: index}, e)
	})
}

type shell struct {
	backend.Shell
	a *Adapter
}

func (a *Adapter) Shell() backend.Shell { return shell{Shell: a.Base.Shell(), a: a} }
func (s shell) OpenExternal(url string) error {
	system, e := s.a.system()
	if e != nil {
		return e
	}
	return system.OpenURL(url)
}
func (s shell) OpenPath(path string) error {
	system, e := s.a.system()
	if e != nil {
		return e
	}
	return system.OpenFile(path)
}
func (s shell) ShowItemInFolder(path string) {
	system, e := s.a.system()
	if e == nil {
		s.a.serviceError = system.RevealFile(path)
	}
}
func (s shell) TrashItem(path string) error {
	fm, ok := s.a.session.Platform().(services.FileManager)
	if !ok {
		return backend.ErrUnsupported
	}
	_, err := fm.TrashItem(path)
	return err
}
func (s shell) FileIcon(path string, size int) ([]byte, error) {
	fm, ok := s.a.session.Platform().(services.FileManager)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	return fm.FileIcon(path, "", size)
}
func (s shell) TypeIcon(ext string, size int) ([]byte, error) {
	fm, ok := s.a.session.Platform().(services.FileManager)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	return fm.FileIcon("", strings.TrimPrefix(ext, "."), size)
}

type screen struct{ a *Adapter }

func (a *Adapter) Screen() backend.Screen { return screen{a} }
func (s screen) Displays() []backend.Display {
	system, e := s.a.system()
	if e != nil {
		return nil
	}
	values, e := system.Displays()
	if e != nil {
		s.a.serviceError = e
		return nil
	}
	var out []backend.Display
	space := services.NewDisplaySpace(values)
	for _, v := range values {
		bounds, work, scale, _ := space.DisplayBounds(v.ID)
		out = append(out, backend.Display{ID: v.ID, Bounds: backend.Rect(bounds), WorkArea: backend.Rect(work), ScaleFactor: scale, Primary: v.Primary})
	}
	return out
}
func (s screen) CursorPoint() backend.Point {
	n, ok := s.a.session.Platform().(services.SystemPointer)
	if !ok {
		s.a.serviceError = backend.ErrUnsupported
		return backend.Point{}
	}
	point, err := n.PointerLocation()
	if err != nil {
		s.a.serviceError = err
		return backend.Point{}
	}
	system, err := s.a.system()
	if err != nil {
		s.a.serviceError = err
		return backend.Point{}
	}
	displays, err := system.Displays()
	if err != nil {
		s.a.serviceError = err
		return backend.Point{}
	}
	if x, y, ok := services.NewDisplaySpace(displays).Pointer(point); ok {
		return backend.Point{X: x, Y: y}
	}
	s.a.serviceError = fmt.Errorf("mygo: pointer display unavailable")
	return backend.Point{}
}

type theme struct {
	backend.Theme
	a *Adapter
}

func (a *Adapter) Theme() backend.Theme { return theme{Theme: a.Base.Theme(), a: a} }
func (t theme) IsDark() bool {
	if e, ok := t.a.session.Platform().(services.Environment); ok {
		return e.Configuration().Dark
	}
	return false
}
func (t theme) SetSource(source string) {
	s, e := t.a.system()
	if e != nil {
		t.a.serviceError = e
		return
	}
	mode := -1
	if source == "dark" {
		mode = 0
	} else if source == "light" {
		mode = 1
	}
	t.a.serviceError = s.SetColorMode(mode)
}
func (t theme) UIFont() string                       { return "sans-serif" }
func (t theme) FontRendering() backend.FontRendering { return backend.FontRendering{Antialias: "gray"} }
func (t theme) Preferences() backend.Preferences {
	if e, ok := t.a.session.Platform().(services.Environment); ok {
		c := e.Configuration()
		return backend.Preferences{TextScale: c.TextScale, HighContrast: c.HighContrast, ReduceMotion: c.ReduceMotion}
	}
	return backend.Preferences{}
}

type appController struct {
	backend.AppController
	a *Adapter
}

func (a *Adapter) App() backend.AppController {
	return appController{AppController: a.Base.App(), a: a}
}
func (c appController) Activate() {
	c.a.queueWindow(services.WindowRequest{Action: services.WindowFocus}, nil)
}
func (c appController) Hide() {
	if c.a.mainWindow() != nil {
		c.a.mainWindow().Hide()
	}
}
func (c appController) Unhide() {
	if c.a.mainWindow() != nil {
		c.a.mainWindow().Show()
	}
}
func (c appController) IsHidden() bool { return c.a.mainWindow() != nil && !c.a.mainWindow().visible }
func (c appController) IsActive() bool { return c.a.mainWindow() != nil && c.a.mainWindow().focused }
func (a *Adapter) localeRegion() (services.LocaleRegionInfo, bool) {
	if a.localeKnown {
		return a.localeInfo, true
	}
	sd, ok := a.session.Platform().(services.SystemDetails)
	if !ok {
		return services.LocaleRegionInfo{}, false
	}
	info, err := sd.LocaleRegion()
	if err != nil {
		return services.LocaleRegionInfo{}, false
	}
	a.localeInfo = info
	a.localeKnown = true
	return info, true
}
func (c appController) PreferredLanguages() []string {
	if info, ok := c.a.localeRegion(); ok && info.Locale != "" {
		return []string{info.Locale}
	}
	if e, ok := c.a.session.Platform().(services.Environment); ok {
		v := e.Configuration().Language
		if v != "" {
			return []string{v}
		}
	}
	return nil
}
func (c appController) Region() backend.Region {
	if info, ok := c.a.localeRegion(); ok {
		first := info.FirstWeekday
		if first < 0 || first > 6 {
			first = -1
		}
		hc := info.HourCycle
		if hc != 12 && hc != 24 {
			hc = 0
		}
		return backend.Region{Locale: info.Locale, FirstWeekday: first, HourCycle: hc}
	}
	v := c.PreferredLanguages()
	locale := ""
	if len(v) > 0 {
		locale = v[0]
	}
	return backend.Region{Locale: locale, FirstWeekday: -1}
}
func (c appController) SavedLocale() (string, bool) {
	info, ok := c.a.localeRegion()
	if !ok {
		return "", false
	}
	if info.PreferredLanguage != "" {
		return info.PreferredLanguage, true
	}
	if c.a.savedLocale != "" {
		return c.a.savedLocale, true
	}
	return "", true
}
func (c appController) SaveLocale(tag string) bool {
	sd, ok := c.a.session.Platform().(services.SystemDetails)
	if !ok {
		return false
	}
	kept, err := sd.SetAppPreferredLanguage(tag)
	if err != nil || !kept {
		return false
	}
	c.a.savedLocale = tag
	c.a.localeKnown = false
	return true
}
func (c appController) Package() (backend.PackageInfo, bool) {
	if c.a.packageKnown {
		info := c.a.packageInfo
		return backend.PackageInfo{Name: info.Name, Version: info.Version, Identifier: info.Identifier}, true
	}
	sd, ok := c.a.session.Platform().(services.SystemDetails)
	if !ok {
		return backend.PackageInfo{}, false
	}
	info, err := sd.PackageInfo()
	if err != nil || (info.Identifier == "" && info.Name == "") {
		return backend.PackageInfo{}, false
	}
	c.a.packageInfo = info
	c.a.packageKnown = true
	return backend.PackageInfo{Name: info.Name, Version: info.Version, Identifier: info.Identifier}, true
}
func (c appController) IsURLSchemeRegistered(scheme, _, _ string) bool {
	s, e := c.a.system()
	if e != nil {
		return false
	}
	value, _ := s.CheckURLScheme(scheme)
	return value
}
func (c appController) ShowAboutPanel(o backend.AboutPanelOptions) {
	s, e := c.a.system()
	if e != nil {
		c.a.serviceError = e
		return
	}
	_, c.a.serviceError = s.ShowPrompt(services.Prompt{Message: o.ApplicationName, Detail: strings.Join([]string{o.ApplicationVersion, o.Copyright, o.Credits}, "\n"), Buttons: []string{"OK"}, CancelIndex: 0})
}

type power struct {
	backend.Power
	a *Adapter
}

func (a *Adapter) Power() backend.Power { return power{Power: a.Base.Power(), a: a} }
func (p power) Watch() {
	p.a.powerWatched = true
	p.a.watchSystemEvents()
}
func (p power) OnBattery() bool {
	sd, ok := p.a.session.Platform().(services.SystemDetails)
	if !ok {
		return false
	}
	st, err := sd.PowerStatus()
	if err != nil {
		p.a.serviceError = err
		return false
	}
	return st.OnBattery
}
func (p power) KeepRunning(reason string) func() {
	sd, ok := p.a.session.Platform().(services.SystemDetails)
	if !ok {
		p.a.serviceError = backend.ErrUnsupported
		return func() {}
	}
	id, err := sd.RequestSuspendDelay(reason)
	if err != nil {
		p.a.serviceError = err
		return func() {}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = p.a.session.Post(func() {
				if !p.a.closed {
					if err := sd.CancelSuspendDelay(id); err != nil {
						p.a.serviceError = err
					}
				}
			})
		})
	}
}
func (p power) KeepAwake(display bool, reason string) func() {
	if !display {
		native, ok := p.a.session.Platform().(services.SleepPrevention)
		if !ok {
			p.a.serviceError = backend.ErrUnsupported
			return func() {}
		}
		release, err := native.PreventSleep(reason)
		if err != nil {
			p.a.serviceError = err
			return func() {}
		}
		var once sync.Once
		return func() {
			once.Do(func() {
				_ = p.a.session.Post(func() {
					if err := release(); err != nil {
						p.a.serviceError = err
					}
				})
			})
		}
	}
	p.a.awake++
	if p.a.awake == 1 {
		p.a.queueWindow(services.WindowRequest{Action: services.WindowKeepAwake, On: true}, nil)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = p.a.session.Post(func() {
				p.a.awake--
				if p.a.awake == 0 {
					p.a.queueWindow(services.WindowRequest{Action: services.WindowKeepAwake, On: false}, nil)
				}
			})
		})
	}
}

type network struct {
	backend.Network
	a *Adapter
}

func (a *Adapter) Network() backend.Network { return network{Network: a.Base.Network(), a: a} }
func (n network) Watch() {
	n.a.networkWatched = true
	n.a.watchSystemEvents()
}
func (n network) Status() backend.NetworkStatus {
	sd, ok := n.a.session.Platform().(services.SystemDetails)
	if !ok {
		return n.Network.Status()
	}
	st, err := sd.NetworkStatus()
	if err != nil {
		n.a.serviceError = err
		return backend.NetworkStatus{}
	}
	return backend.NetworkStatus{Online: st.Online, Metered: st.Metered}
}

type nowPlaying struct {
	backend.NowPlaying
	a *Adapter
}

func (a *Adapter) NowPlaying() backend.NowPlaying {
	return nowPlaying{NowPlaying: a.Base.NowPlaying(), a: a}
}
func (n nowPlaying) Set(info *backend.NowPlayingInfo) {
	sd, ok := n.a.session.Platform().(services.SystemDetails)
	if !ok {
		return
	}
	n.a.watchSystemEvents()
	if info == nil {
		if err := sd.SetNowPlaying(services.NowPlayingSpec{Active: false}); err != nil {
			n.a.serviceError = err
		} else {
			n.a.nowPlayingActive = false
		}
		return
	}
	spec := services.NowPlayingSpec{
		Active:     true,
		Title:      info.Title,
		Artist:     info.Artist,
		Album:      info.Album,
		Artwork:    info.Artwork,
		DurationMS: info.Duration.Milliseconds(),
		PositionMS: info.Position.Milliseconds(),
		Rate:       info.Rate,
		State:      info.State,
		Commands:   uint32(info.Commands),
	}
	if err := sd.SetNowPlaying(spec); err != nil {
		n.a.serviceError = err
	} else {
		n.a.nowPlayingActive = true
	}
}

func (a *Adapter) watchSystemEvents() {
	if a.systemWatched || a.session == nil {
		return
	}
	sd, ok := a.session.Platform().(services.SystemDetails)
	if !ok {
		return
	}
	a.systemWatched = true
	sd.WatchSystemEvents(services.SystemEventCallbacks{
		StateChanged: func(kind string) {
			if a.closed || a.handler == nil {
				return
			}
			switch kind {
			case "locale":
				a.localeKnown = false
				a.handler.LocaleChanged()
			case "network":
				if a.networkWatched {
					if st, err := sd.NetworkStatus(); err == nil {
						a.handler.NetworkChanged(backend.NetworkStatus{Online: st.Online, Metered: st.Metered})
					}
				}
			case "sleep":
				if a.powerWatched {
					a.handler.PowerEvent("suspend")
				}
			case "wake":
				if a.powerWatched {
					a.handler.PowerEvent("resume")
				}
			case "lock-screen":
				if a.powerWatched {
					a.handler.PowerEvent("lock-screen")
				}
			case "unlock-screen":
				if a.powerWatched {
					a.handler.PowerEvent("unlock-screen")
				}
			}
		},
		MediaCommand: func(cmd string, posMS int64) {
			if a.closed || a.handler == nil || !a.nowPlayingActive {
				return
			}
			var mc backend.MediaCommand
			switch cmd {
			case "play":
				mc = backend.MediaPlay
			case "pause":
				mc = backend.MediaPause
			case "toggle":
				mc = backend.MediaTogglePlayPause
			case "stop":
				mc = backend.MediaStop
			case "next":
				mc = backend.MediaNext
			case "previous":
				mc = backend.MediaPrevious
			case "seek":
				mc = backend.MediaSeek
			default:
				return
			}
			a.handler.MediaCommand(mc, time.Duration(posMS)*time.Millisecond)
		},
	})
}
func (a *Adapter) NotificationsSupported() bool { _, e := a.system(); return e == nil }
func (a *Adapter) ShowNotification(n *backend.Notification, done func(error)) {
	_ = a.session.Post(func() {
		s, e := a.system()
		if e != nil {
			done(e)
			return
		}
		body := n.Body
		if n.Subtitle != "" {
			body = n.Subtitle + "\n" + body
		}
		sender := ""
		var avatar []byte
		// MyGo leaves notifications ordinary when sender ID or avatar is absent.
		social := n.Sender != nil && n.Sender.ID != "" && len(n.Sender.Avatar) > 0
		if social {
			sender = n.Sender.Name
			if sender == "" {
				sender = n.Title
			}
			avatar = append([]byte(nil), n.Sender.Avatar...)
		}
		err := s.ShowNotification(services.Notification{Tag: n.ID, Title: n.Title, Body: body, Silent: n.Silent, Group: n.Group, Image: append([]byte(nil), n.Image...), SenderName: sender, SenderAvatar: avatar, Social: social})
		done(err)
		if err != nil {
			return
		}
		if a.notifications == nil {
			a.notifications = map[string]bool{}
		}
		a.notifications[n.ID] = true
	})
}
func (a *Adapter) RemoveNotification(id string) {
	_ = a.session.Post(func() {
		s, e := a.system()
		if e == nil {
			e = s.DismissNotification(id)
		}
		a.serviceError = e
		delete(a.notifications, id)
	})
}
func (a *Adapter) RemoveAllNotifications() {
	if n, ok := a.session.Platform().(services.NotificationResponses); ok {
		_ = a.session.Post(func() {
			a.serviceError = n.DismissAllNotifications()
			if a.serviceError == nil {
				clear(a.notifications)
			}
		})
		return
	}
	for id := range a.notifications {
		a.RemoveNotification(id)
	}
}
func (w *window) Minimize() {
	w.queueWindow(services.WindowRequest{Action: services.WindowMinimize}, func() { w.minimized = true; w.handler.Minimized() })
}
func (w *window) IsMinimized() bool {
	if state, err := w.queryState(false); err == nil {
		w.minimized = state
	} else {
		w.a.serviceError = err
	}
	return w.minimized
}
func (w *window) Maximize() {
	w.queueWindow(services.WindowRequest{Action: services.WindowMaximize}, func() { w.maximized = true; w.handler.Maximized() })
}
func (w *window) Unmaximize() {
	w.queueWindow(services.WindowRequest{Action: services.WindowRestore}, func() { w.maximized = false; w.handler.Unmaximized() })
}
func (w *window) IsMaximized() bool {
	if state, err := w.queryState(true); err == nil {
		w.maximized = state
	} else {
		w.a.serviceError = err
	}
	return w.maximized
}
func (w *window) Restore() {
	w.queueWindow(services.WindowRequest{Action: services.WindowRestore}, func() { w.minimized = false; w.maximized = false; w.handler.Restored() })
}
func (w *window) SetFullScreen(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowFullscreen, On: on}, func() {
		w.fullscreen = on
		if on {
			w.handler.EnteredFullScreen()
		} else {
			w.handler.LeftFullScreen()
		}
	})
}
func (w *window) IsFullScreen() bool { return w.fullscreen }
func (w *window) SetAlwaysOnTop(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowTopmost, On: on}, func() { w.opts.AlwaysOnTop = on })
}
func (w *window) IsAlwaysOnTop() bool { return w.opts.AlwaysOnTop }
func (w *window) SetMovable(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowDraggable, On: on}, func() { w.opts.Movable = on })
}
func (w *window) IsMovable() bool { return w.opts.Movable }
func (w *window) SetIgnoreMouseEvents(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowTouchable, On: !on}, func() { w.ignoresMouse = on })
}
func (w *window) SetBounds(bounds backend.Rect) {
	w.placeBounds(bounds, false, false)
}
func (w *window) SetContentBounds(r backend.Rect) { w.placeBounds(r, false, true) }
func (w *window) Center() {
	if list := w.a.Screen().Displays(); len(list) > 0 {
		d := list[0]
		for _, v := range list {
			if v.Primary {
				d = v
				break
			}
		}
		r := w.Bounds()
		r.X = d.WorkArea.X + (d.WorkArea.Width-r.Width)/2
		r.Y = d.WorkArea.Y + (d.WorkArea.Height-r.Height)/2
		w.SetBounds(r)
	}
}
func (w *window) SetMinimumSize(s backend.Size) { w.minimum = s; w.applyLimits() }
func (w *window) SetMaximumSize(s backend.Size) { w.maximum = s; w.applyLimits() }
func (w *window) SetResizable(on bool) {
	w.queueWindow(services.WindowRequest{Action: services.WindowResizable, On: on}, func() { w.opts.Resizable = on })
}
func (w *window) applyLimits() {
	s := w.currentSurface().Scale
	if s <= 0 {
		s = 1
	}
	lo, hi := w.minimum, w.maximum
	px := func(n int) int { return int(math.Round(float64(n) * s)) }
	w.queueWindow(services.WindowRequest{Action: services.WindowLimits, A: px(lo.Width), B: px(lo.Height), C: px(hi.Width), D: px(hi.Height)}, nil)
}
func (w *window) FlashFrame(on bool) {
	if on {
		w.queueWindow(services.WindowRequest{Action: services.WindowAttention}, nil)
	}
}
func (w *window) SetCursor(cursor backend.Cursor) {
	icons := map[backend.Cursor]int{
		backend.CursorDefault:      0,
		backend.CursorPointer:      19,
		backend.CursorText:         26,
		backend.CursorMove:         21,
		backend.CursorResizeEW:     5,
		backend.CursorResizeNS:     6,
		backend.CursorResizeNWSE:   12,
		backend.CursorResizeNESW:   11,
		backend.CursorNotAllowed:   15,
		backend.CursorCrosshair:    13,
		backend.CursorGrab:         18,
		backend.CursorGrabbing:     17,
		backend.CursorResizeN:      4,
		backend.CursorResizeE:      1,
		backend.CursorResizeS:      3,
		backend.CursorResizeW:      2,
		backend.CursorResizeColumn: 22,
		backend.CursorResizeRow:    23,
		backend.CursorVerticalText: 39,
		backend.CursorCopy:         14,
		backend.CursorProgress:     43,
		backend.CursorWait:         42,
		backend.CursorHelp:         20,
		backend.CursorCell:         40,
		backend.CursorZoomIn:       27,
		backend.CursorZoomOut:      28,
		backend.CursorAllScroll:    38,
		backend.CursorNoDrop:       15,
	}
	_ = w.a.session.Post(func() {
		if w.closed || w.a.closed {
			return
		}
		if cursor == backend.CursorAlias || cursor == backend.CursorContextMenu {
			image := fallbackCursor(cursor == backend.CursorContextMenu, w.currentSurface().Scale)
			if w.customCursor == cursor && w.customCursorSize == image.Width {
				return
			}
			w.customCursorSize = 0
			if err := w.cursorState.Apply(w, false, 0); err != nil {
				w.a.serviceError = err
				return
			}
			native, err := w.a.system()
			if err != nil {
				w.a.serviceError = err
				return
			}
			image.WindowID = max(0, w.id)
			err = native.SetCursorImage(image)
			w.a.serviceError = err
			if err == nil {
				w.customCursor, w.customCursorSize = cursor, image.Width
				w.cursorState.InvalidateStyle()
			}
			return
		}
		w.customCursorSize = 0
		err := w.cursorState.Apply(w, cursor == backend.CursorNone, icons[cursor])
		if err != nil {
			w.a.serviceError = err
		}
	})
}

func (a *Adapter) Secrets() backend.Secrets { return a }
func (a *Adapter) SetSecret(service, account string, data []byte) error {
	if n, ok := a.session.Platform().(services.Secrets); ok {
		return mygoSecretError(n.SetSecret(service, account, data))
	}
	return backend.ErrUnsupported
}
func (a *Adapter) Secret(service, account string) ([]byte, error) {
	if n, ok := a.session.Platform().(services.Secrets); ok {
		data, err := n.Secret(service, account)
		return data, mygoSecretError(err)
	}
	return nil, backend.ErrUnsupported
}
func (a *Adapter) DeleteSecret(service, account string) error {
	if n, ok := a.session.Platform().(services.Secrets); ok {
		return mygoSecretError(n.DeleteSecret(service, account))
	}
	return backend.ErrUnsupported
}
func mygoSecretError(err error) error {
	if errors.Is(err, services.ErrSecretNotFound) {
		return backend.ErrSecretNotFound
	}
	if errors.Is(err, host.ErrUnsupported) {
		return backend.ErrUnsupported
	}
	return err
}

type audioDevice struct{ services.AudioStream }

func (d audioDevice) Close() { _ = d.AudioStream.Close() }
func audioOutput(n services.Audio) audio.OutputOpener {
	return func(time.Duration) (audio.Device, int, error) {
		stream, err := n.OpenAudioStream(48000, 2)
		if err != nil {
			return nil, 0, err
		}
		return audioDevice{stream}, 960, nil
	}
}
func installAudioOutput(n services.Audio) { audio.UseOutput(audioOutput(n)) }
func (s shell) Beep() {
	if n, ok := s.a.session.Platform().(services.Audio); ok {
		s.a.serviceError = n.PlaySystemSound(0)
	} else {
		s.a.serviceError = backend.ErrUnsupported
	}
}

func (w *window) IgnoresMouseEvents() bool { return w.ignoresMouse }

func (c appController) SetBadge(label string) {
	if err := services.SetBadgeLabel(c.a.session.Platform(), label); err != nil {
		c.a.serviceError = err
		return
	}
	c.a.badge = label
}
func (c appController) Badge() string { return c.a.badge }
