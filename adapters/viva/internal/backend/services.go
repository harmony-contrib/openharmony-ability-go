package viva

import (
	"errors"
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	backend "github.com/vivaui/viva/host"
	filter "golang.org/x/image/draw"
	"image"
	"image/draw"
	"math"
	"strconv"
	"sync"
)

type activeNotification struct {
	onActivate func()
}

func (a *Adapter) nativeSystem() (services.System, error) {
	if s, ok := a.session.Platform().(services.System); ok {
		return s, nil
	}
	return nil, host.ErrUnsupported
}
func (a *Adapter) queueWindow(r services.WindowRequest) error {
	s, err := a.nativeSystem()
	if err != nil {
		return err
	}
	return a.postWindow(func() {
		r.WindowID = a.id
		if a.closed {
			return
		}
		if e := s.WindowOperation(r); e != nil {
			a.serviceError = e
		}
	})
}
func (a *Adapter) systemServices(result backend.Services) backend.Services {
	result.WatchAppearance = func() {}
	result.WatchSettings = a.watchSettings
	result.StoreSecret = func(service, account string, data []byte) error {
		if n, ok := a.session.Platform().(services.Secrets); ok {
			return secretError(n.SetSecret(service, account, data))
		}
		return app.ErrSecretStoreUnavailable
	}
	result.LoadSecret = func(service, account string) ([]byte, error) {
		if n, ok := a.session.Platform().(services.Secrets); ok {
			data, err := n.Secret(service, account)
			return data, secretError(err)
		}
		return nil, app.ErrSecretStoreUnavailable
	}
	result.DeleteSecret = func(service, account string) error {
		if n, ok := a.session.Platform().(services.Secrets); ok {
			return secretError(n.DeleteSecret(service, account))
		}
		return app.ErrSecretStoreUnavailable
	}
	result.PlaySystemSound = func(sound app.SystemSound) error {
		if n, ok := a.session.Platform().(services.Audio); ok {
			return vivaError(n.PlaySystemSound(int(sound)))
		}
		return app.ErrUnsupported
	}
	result.RequestClipboardImage = func(done func([]byte, error)) {
		if done == nil {
			return
		}
		if result.ClipboardImagePNG == nil {
			done(nil, app.ErrUnsupported)
			return
		}
		data, err := result.ClipboardImagePNG()
		done(data, err)
	}

	result.SetAutostart = func(entry app.Autostart, enabled bool) error {
		if len(entry.Args) != 0 {
			return fmt.Errorf("%w: startup arguments", app.ErrUnsupported)
		}
		if n, ok := a.session.Platform().(services.Autostart); ok {
			return vivaError(n.SetAutostart(enabled))
		}
		return app.ErrUnsupported
	}
	result.AutostartEnabled = func(_ string) (bool, error) {
		if n, ok := a.session.Platform().(services.Autostart); ok {
			value, err := n.AutostartEnabled()
			return value, vivaError(err)
		}
		return false, app.ErrUnsupported
	}
	result.HighContrast = func() bool {
		if n, ok := a.session.Platform().(services.Environment); ok {
			c := n.Configuration()
			return c.HighContrast
		}
		return false
	}
	result.ReduceMotion = func() bool {
		if n, ok := a.session.Platform().(services.Environment); ok {
			return n.Configuration().ReduceMotion
		}
		return false
	}
	// The host draws native buttons. Custom-header support is requested separately.
	result.DrawsWindowControls = func() bool { return false }
	result.TitlebarInsets = func() (float32, float32) {
		if a.config != nil && a.config.WindowMode == backend.WindowCustomTitlebar {
			if controls, ok := a.session.Platform().(services.WindowControls); ok {
				if rect, err := controls.WindowTitleButtonRect(max(0, a.id)); err == nil && rect.Width > 0 {
					return 0, float32(max(0, rect.X) + rect.Width)
				}
			}
			return 0, 3 * app.WindowControlWidth
		}
		return 0, 0
	}
	result.FileIcon = func(path string, pixels int) ([]byte, error) {
		fm, ok := a.session.Platform().(services.FileManager)
		if !ok {
			return nil, fmt.Errorf("%w: file icon", app.ErrUnsupported)
		}
		data, err := fm.FileIcon(path, "", pixels)
		return data, vivaError(err)
	}

	if e, ok := a.session.Platform().(services.Environment); ok {
		result.PreferredLanguages = func() []string {
			var values []string
			seen := map[string]bool{}
			addTag := func(tag string) {
				if tag != "" && !seen[tag] {
					seen[tag] = true
					values = append(values, tag)
				}
			}
			if details, ok := a.session.Platform().(services.SystemDetails); ok {
				if info, err := details.LocaleRegion(); err == nil {
					addTag(info.Locale)
					addTag(info.PreferredLanguage)
				}
			}
			if native, ok := a.session.Platform().(services.PreferredLanguages); ok {
				extra, err := native.PreferredLanguages()
				if err == nil {
					for _, tag := range extra {
						addTag(tag)
					}
				} else {
					a.serviceError = err
				}
			}
			if len(values) > 0 {
				return values
			}
			c := e.Configuration()
			if c.Language != "" {
				return []string{c.Language}
			}
			return nil
		}
		result.Appearance = func() app.Appearance {
			c := e.Configuration()
			if !c.Known {
				return app.AppearanceUnknown
			}
			if c.Dark {
				return app.AppearanceDark
			}
			return app.AppearanceLight
		}
	}
	system, err := a.nativeSystem()
	if err != nil {
		return result
	}
	filters := func(values []app.FileFilter) []services.FileFilter {
		var out []services.FileFilter
		for _, f := range values {
			out = append(out, services.FileFilter{Name: f.Name, Pattern: f.Pattern})
		}
		return out
	}
	result.OpenURL = system.OpenURL
	result.OpenInBrowser = func(path string) error {
		return vivaError(system.OpenFile(path))
	}
	result.RevealPath = system.RevealFile
	result.SchemeHandlerAvailable = system.CheckURLScheme
	result.OpenFiles = func(o app.OpenFileOptions) ([]string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "open-file", Multiple: o.AllowMultiple, Filters: filters(o.Filters)})
		if err == nil && len(paths) == 0 {
			err = app.ErrCanceled
		}
		return paths, err
	}
	result.OpenDirectories = func(o app.OpenDirectoryOptions, multiple bool) ([]string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "open-folder", Multiple: multiple})
		if err == nil && len(paths) == 0 {
			err = app.ErrCanceled
		}
		return paths, err
	}
	result.SaveFileWithCheckbox = func(app.SaveFileOptions, app.SaveFileCheckbox) (app.SaveFileSelection, error) {
		return app.SaveFileSelection{}, fmt.Errorf("%w: native save picker checkbox", app.ErrUnsupported)
	}
	result.SaveFile = func(o app.SaveFileOptions) (string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "save-file", SuggestedName: o.SuggestedName, Filters: filters(o.Filters)})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", app.ErrCanceled
		}
		return paths[0], nil
	}
	result.SendNotification = func(n app.Notification) error {
		return system.ShowNotification(services.Notification{Tag: "viva", Title: n.Title, Body: n.Body})
	}
	result.ShowNotification = func(n app.Notification, events app.NotificationEvents) (func(), error) {
		root := a.root()
		if root.closed {
			return nil, host.ErrClosed
		}
		root.notificationID++
		tag := "viva-notif-" + strconv.FormatUint(root.notificationID, 10)
		if err := system.ShowNotification(services.Notification{Tag: tag, Title: n.Title, Body: n.Body}); err != nil {
			if events.OnError != nil {
				events.OnError(vivaError(err))
			}
			return nil, vivaError(err)
		}
		if root.notifications == nil {
			root.notifications = make(map[string]*activeNotification)
		}
		root.notifications[tag] = &activeNotification{onActivate: events.OnActivate}
		root.syncDeepLinkHandlers()
		var once sync.Once
		return func() {
			once.Do(func() {
				_ = root.session.Post(func() {
					if root.closed {
						return
					}
					delete(root.notifications, tag)
					root.syncDeepLinkHandlers()
					if err := system.DismissNotification(tag); err != nil {
						root.serviceError = err
					}
				})
			})
		}, nil
	}
	result.ShowFatalError = func(title, message string) {
		_, err := system.ShowPrompt(services.Prompt{Message: title, Detail: message, Level: 2, Buttons: []string{"OK"}, CancelIndex: 0})
		if err != nil {
			a.serviceError = err
		}
	}
	result.SetAppearance = func(v app.Appearance) {
		mode := -1
		if v == app.AppearanceDark {
			mode = 0
		} else if v == app.AppearanceLight {
			mode = 1
		}
		if err := system.SetColorMode(mode); err != nil {
			a.serviceError = err
		}
	}
	result.SetCursor = func(cursor app.Cursor) error {
		styles := map[app.Cursor]int{app.CursorArrow: 0, app.CursorText: 26, app.CursorHand: 19, app.CursorCrosshair: 13, app.CursorWait: 42, app.CursorResizeHorizontal: 5, app.CursorResizeVertical: 6, app.CursorResizeNWSE: 12, app.CursorResizeNESW: 11, app.CursorNotAllowed: 15}
		return a.session.Post(func() {
			if err := a.cursorState.Apply(system, cursor == app.CursorHidden, styles[cursor]); err != nil {
				a.serviceError = err
			}
		})
	}

	result.SetCursorImage = func(v *gfx.CursorImage) error {
		if v == nil {
			return fmt.Errorf("viva: nil cursor image")
		}
		w, h := v.Size()
		x, y := v.Hotspot()
		pixels := v.Pixels()
		rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(pixels); i += 4 {
			rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2], rgba.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], pixels[i+3]
		}
		scale := a.windowScale()
		if scale <= 0 {
			scale = 1
		}
		factor := scale / float64(v.Scale())
		target := image.NewNRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(w)*factor))), max(1, int(math.Round(float64(h)*factor)))))
		filter.ApproxBiLinear.Scale(target, target.Bounds(), rgba, rgba.Bounds(), draw.Src, nil)
		img := services.CursorImage{WindowID: max(0, a.id), RGBA: target.Pix, Width: target.Bounds().Dx(), Height: target.Bounds().Dy(), HotX: int(math.Round(float64(x) * factor)), HotY: int(math.Round(float64(y) * factor))}
		return a.session.Post(func() { a.serviceError = system.SetCursorImage(img) })
	}
	return result
}
func (w window) SetFullscreen(on bool) error {
	if w.closed {
		return host.ErrClosed
	}
	system, err := w.nativeSystem()
	if err != nil {
		return err
	}
	r := services.WindowRequest{WindowID: w.id, Action: services.WindowFullscreen, On: on}
	if w.id < 0 {
		err = w.queueWindow(r)
	} else {
		err = system.WindowOperation(r)
	}
	if err != nil {
		return err
	}
	w.fullscreen = on
	if w.config != nil && w.config.OnFullscreen != nil {
		w.config.OnFullscreen(on)
	}
	return nil
}
func (w window) Fullscreen() bool { return w.fullscreen }
func (w window) SetAlwaysOnTop(on bool) error {
	if w.closed {
		return host.ErrClosed
	}
	system, err := w.nativeSystem()
	if err != nil {
		return vivaError(err)
	}
	r := services.WindowRequest{WindowID: w.id, Action: services.WindowTopmost, On: on}
	if w.id < 0 {
		return w.queueWindow(r)
	}
	return vivaError(system.WindowOperation(r))
}
func (w window) MoveTo(origin gfx.Point) {
	if w.closed {
		return
	}
	apply := func() {
		if w.closed {
			return
		}
		if _, ok := w.session.Platform().(services.DesktopWindows); ok {
			if err := w.placeDesktopBounds(&origin, 0, 0, false); err != nil {
				w.serviceError = err
				return
			}
			w.refreshDesktopFrame()
			return
		}
		system, err := w.nativeSystem()
		if err != nil {
			w.serviceError = err
			return
		}
		scale := w.windowScale()
		if scale <= 0 {
			scale = 1
		}
		if err := system.WindowOperation(services.WindowRequest{
			WindowID: w.id,
			Action:   services.WindowMove,
			A:        int(math.Round(float64(origin.X) * scale)),
			B:        int(math.Round(float64(origin.Y) * scale)),
		}); err != nil {
			w.serviceError = err
			return
		}
		w.frameMu.Lock()
		w.bounds.X = origin.X
		w.bounds.Y = origin.Y
		w.frameMu.Unlock()
	}
	if w.id < 0 {
		_ = w.postWindow(apply)
		return
	}
	apply()
}
func (w window) SetSize(width, height int) error {
	if w.closed {
		return host.ErrClosed
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("viva: invalid window size %dx%d", width, height)
	}
	system, err := w.nativeSystem()
	if err != nil {
		return vivaError(err)
	}
	return vivaError(w.postWindow(func() {
		if _, ok := w.session.Platform().(services.DesktopWindows); ok {
			if err := w.placeDesktopBounds(nil, width, height, true); err != nil {
				w.serviceError = err
				return
			}
			w.refreshDesktopFrame()
			return
		}
		scale := w.windowScale()
		if scale <= 0 {
			scale = 1
		}
		if err := system.WindowOperation(services.WindowRequest{
			WindowID: w.id,
			Action:   services.WindowResize,
			A:        int(math.Round(float64(width) * scale)),
			B:        int(math.Round(float64(height) * scale)),
		}); err != nil {
			w.serviceError = err
			return
		}
		w.frameMu.Lock()
		w.bounds.Width = float32(width)
		w.bounds.Height = float32(height)
		w.frameMu.Unlock()
	}))
}
func (w window) SetTitle(title string) error {
	if w.closed {
		return host.ErrClosed
	}
	system, err := w.nativeSystem()
	if err != nil {
		return vivaError(err)
	}
	r := services.WindowRequest{WindowID: w.id, Action: services.WindowTitle, Text: title}
	if w.id < 0 {
		return vivaError(w.queueWindow(r))
	}
	return vivaError(system.WindowOperation(r))
}
func (w window) SetIcon(icon backend.WindowIcon) error {
	if w.closed {
		return host.ErrClosed
	}
	native, ok := w.session.Platform().(services.WindowIcon)
	if !ok {
		return fmt.Errorf("%w: window icons", app.ErrUnsupported)
	}
	pixels := append([]byte(nil), icon.RGBA...)
	return vivaError(native.SetWindowIcon(pixels, icon.Size, icon.Size))
}
func (w window) SetDecorated(decorated bool, done func(error)) error {
	if w.closed {
		return host.ErrClosed
	}
	system, err := w.nativeSystem()
	if err != nil {
		return backend.ErrWindowDecorationUnsupported
	}
	return vivaError(w.postWindow(func() {
		applyErr := vivaError(system.WindowOperation(services.WindowRequest{
			WindowID: w.id,
			Action:   services.WindowDecorations,
			On:       decorated,
		}))
		if applyErr != nil {
			w.serviceError = applyErr
		}
		if done != nil {
			done(applyErr)
		}
	}))
}
func (w window) Monitors() ([]backend.Monitor, error) {
	if w.closed {
		return nil, host.ErrClosed
	}
	system, err := w.nativeSystem()
	if err != nil {
		return nil, vivaError(err)
	}
	displays, err := system.Displays()
	if err != nil {
		return nil, vivaError(err)
	}
	if len(displays) == 0 {
		return nil, nil
	}
	space := services.NewDisplaySpace(displays)
	out := make([]backend.Monitor, 0, len(displays))
	for _, d := range displays {
		scale := d.Scale
		if scale <= 0 {
			scale = 1
		}
		bounds, ok := space.RectOnDisplay(d.ID, services.Bounds{Width: d.Width, Height: d.Height})
		if !ok {
			bounds = services.Bounds{
				X:      int(math.Round(float64(d.X) / scale)),
				Y:      int(math.Round(float64(d.Y) / scale)),
				Width:  int(math.Round(float64(d.Width) / scale)),
				Height: int(math.Round(float64(d.Height) / scale)),
			}
		}
		m := backend.Monitor{
			X:       bounds.X,
			Y:       bounds.Y,
			Width:   bounds.Width,
			Height:  bounds.Height,
			Scale:   float32(scale),
			Primary: d.Primary,
		}
		if m.Primary {
			out = append([]backend.Monitor{m}, out...)
		} else {
			out = append(out, m)
		}
	}
	return out, nil
}
func (w window) SetFullscreenAllMonitors(bool) error {
	return backend.ErrFullscreenAllMonitorsUnsupported
}

var (
	_ backend.Window            = window{}
	_ backend.WindowSizer       = window{}
	_ backend.WindowMover       = window{}
	_ backend.WindowIconSetter  = window{}
	_ backend.WindowFullscreen  = window{}
	_ backend.WindowMonitors    = window{}
	_ backend.WindowTitle       = window{}
	_ backend.WindowAlwaysOnTop = window{}
	_ backend.WindowDecoration  = window{}
)

func secretError(err error) error {
	if errors.Is(err, services.ErrSecretNotFound) {
		return app.ErrSecretNotFound
	}
	if errors.Is(err, host.ErrUnsupported) {
		return app.ErrSecretStoreUnavailable
	}
	return err
}
func (a *Adapter) watchSettings(fn func(backend.DesktopSetting)) func() {
	if fn == nil {
		return func() {}
	}
	a.settingsMu.Lock()
	if a.settingsObservers == nil {
		a.settingsObservers = make(map[uint64]func(backend.DesktopSetting))
	}
	if len(a.settingsObservers) == 0 {
		if e, ok := a.session.Platform().(services.Environment); ok {
			a.settingsConfig = e.Configuration()
		}
	}
	a.settingsNext++
	id := a.settingsNext
	a.settingsObservers[id] = fn
	a.settingsMu.Unlock()
	return func() { a.settingsMu.Lock(); delete(a.settingsObservers, id); a.settingsMu.Unlock() }
}
func (a *Adapter) settingsChanged(c host.Configuration) {
	a.settingsMu.Lock()
	old := a.settingsConfig
	a.settingsConfig = c
	var changed backend.DesktopSetting
	if old.FontScale != c.FontScale || old.TextScale != c.TextScale {
		changed |= backend.SettingFonts
	}
	if old.ReduceMotion != c.ReduceMotion {
		changed |= backend.SettingMotion
	}
	var ids []uint64
	for id := range a.settingsObservers {
		ids = append(ids, id)
	}
	a.settingsMu.Unlock()
	if changed == 0 {
		return
	}
	for _, id := range ids {
		a.settingsMu.Lock()
		fn := a.settingsObservers[id]
		a.settingsMu.Unlock()
		if fn != nil {
			fn(changed)
		}
	}
}
