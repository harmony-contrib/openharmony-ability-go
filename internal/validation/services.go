//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func Services(s *host.Session) (string, error) {
	// Independent probes all run before reporting failures, so one unavailable
	// desktop service cannot hide a video or WebView regression in the same HAP.
	detail, basic := basicServices(s)
	capabilities := capabilityProbe(s)
	extras, extrasErr := extrasProbe(s)
	mainline := mainlineProbe(s)
	video := videoProbe(s)
	wrap := func(name string, err error) error {
		if err == nil {
			return nil
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := errors.Join(wrap("basic", basic), wrap("capabilities", capabilities), wrap("extras", extrasErr), wrap("mainline", mainline), wrap("video", video)); err != nil {
		return "", err
	}
	return "mainline-native=1 video-native=1 video-gpu=1 " + detail + " " + extras, nil
}

func basicServices(s *host.Session) (string, error) {
	native, ok := s.Platform().(services.System)
	if !ok {
		return "", host.ErrUnsupported
	}
	displays, err := native.Displays()
	if err != nil {
		return "", err
	}
	if len(displays) == 0 {
		return "", fmt.Errorf("plugin probe: no displays")
	}
	desktop, ok := s.Platform().(services.DesktopWindows)
	if !ok {
		return "", fmt.Errorf("plugin probe desktop geometry: %w", host.ErrUnsupported)
	}
	geometry, err := desktop.WindowGeometry(0)
	if err != nil {
		return "", fmt.Errorf("plugin probe desktop geometry: %w", err)
	}
	if geometry.Bounds.Width <= 0 || geometry.Bounds.Height <= 0 || !geometry.HasComponentBounds || geometry.ComponentBounds.Width <= 0 || geometry.ComponentBounds.Height <= 0 {
		return "", fmt.Errorf("plugin probe: invalid window/component geometry: %+v", geometry)
	}
	if _, ok := services.NewDisplaySpace(displays).RectOnDisplay(geometry.DisplayID, geometry.ComponentBounds); !ok {
		return "", fmt.Errorf("plugin probe: window references unknown display %d", geometry.DisplayID)
	}
	path, err := native.BundleCodeDir()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", fmt.Errorf("plugin probe: empty bundle directory")
	}
	if _, err := native.WindowState(true); err != nil {
		return "", err
	}
	if _, err := native.CheckURLScheme("abilitygo"); err != nil {
		return "", err
	}
	clipboard, ok := s.Platform().(services.Clipboard)
	if !ok {
		return "", host.ErrUnsupported
	}
	formats, err := clipboard.ClipboardFormats()
	if err != nil {
		return "", err
	}
	if err := clipboard.WatchClipboard(func() {}); err != nil {
		return "", fmt.Errorf("plugin probe clipboard observer: %w", err)
	}
	if err := clipboard.WatchClipboard(nil); err != nil {
		return "", err
	}

	accessibility := "unsupported"
	if a, ok := s.Platform().(services.Accessibility); ok {
		state, err := a.AccessibilityState()
		if err != nil && !errors.Is(err, host.ErrUnsupported) {
			return "", err
		}
		if err == nil {
			accessibility = fmt.Sprintf("font-scale:%g,enabled:%t,touch-explore:%t", state.FontScale, state.Enabled, state.TouchExploreEnabled)
		}
	}
	autostart, ok := s.Platform().(services.Autostart)
	if !ok {
		return "", fmt.Errorf("plugin probe autostart: %w", host.ErrUnsupported)
	}
	autostartEnabled, err := autostart.AutostartEnabled()
	if err != nil {
		return "", fmt.Errorf("plugin probe autostart: %w", err)
	}
	deepLink, ok := s.Platform().(services.DeepLink)
	if !ok {
		return "", fmt.Errorf("plugin probe deeplink: %w", host.ErrUnsupported)
	}
	if _, err := deepLink.InitialURL(); err != nil {
		return "", fmt.Errorf("plugin probe deeplink initial URL: %w", err)
	}
	if _, err := deepLink.LatestURL(); err != nil {
		return "", fmt.Errorf("plugin probe deeplink latest URL: %w", err)
	}
	menu, ok := s.Platform().(services.Menu)
	if !ok {
		return "", fmt.Errorf("plugin probe menu: %w", host.ErrUnsupported)
	}
	if err := menu.SetMenubarItems(0, []services.MenuItem{{ID: "file", Title: "File", Enabled: true, Children: []services.MenuItem{{ID: "hello", Title: "Hello Go", Enabled: true}}}}); err != nil {
		return "", fmt.Errorf("plugin probe menu items: %w", err)
	}
	if err := menu.SetMenubarVisible(0, false); err != nil {
		return "", fmt.Errorf("plugin probe menu visibility: %w", err)
	}
	if err := menu.SetMenubarItems(0, nil); err != nil {
		return "", fmt.Errorf("plugin probe menu clear: %w", err)
	}
	shortcut, ok := s.Platform().(services.GlobalShortcut)
	if !ok {
		return "", fmt.Errorf("plugin probe shortcut: %w", host.ErrUnsupported)
	}
	const probeShortcut = "Control+Shift+F12"
	if err := shortcut.RegisterShortcut(probeShortcut); err != nil {
		return "", fmt.Errorf("plugin probe shortcut register: %w", err)
	}
	registered, err := shortcut.IsShortcutRegistered(probeShortcut)
	unregisterErr := shortcut.UnregisterShortcut(probeShortcut)
	if err := errors.Join(err, unregisterErr); err != nil {
		return "", fmt.Errorf("plugin probe shortcut: %w", err)
	}
	if !registered {
		return "", fmt.Errorf("plugin probe shortcut: registration not found")
	}
	statusbar, ok := s.Platform().(services.Statusbar)
	if !ok {
		return "", fmt.Errorf("plugin probe statusbar: %w", host.ErrUnsupported)
	}
	statusbar.WatchStatusItems(func(string) {}, func(string, string) {})
	statusbar.WatchStatusItems(nil, nil)
	webview, ok := s.Platform().(services.WebView)
	if !ok {
		return "", fmt.Errorf("plugin probe webview: %w", host.ErrUnsupported)
	}
	webview.WatchWebView("probe", services.WebViewCallbacks{})
	return fmt.Sprintf("ability-c-plugins=4/4 displays=%d clipboard-formats=%d clipboard-watch=1 accessibility=%s autostart=%t deeplink=1 menu=1 shortcut=1 statusbar=1 webview=1 secrets=1 a11y-tree=1 drag=1 audio=1 permission=present process=present multi-window=1", len(displays), len(formats), accessibility, autostartEnabled), nil
}

func capabilityProbe(s *host.Session) error {
	p := s.Platform()
	secrets, ok := p.(services.Secrets)
	if !ok {
		return fmt.Errorf("plugin probe secrets: %w", host.ErrUnsupported)
	}
	const service = "ability-go.validation"
	account := fmt.Sprintf("roundtrip-%d", time.Now().UnixNano())
	data := []byte{0, 1, 2, 127, 255}
	if err := secrets.SetSecret(service, account, data); err != nil {
		return fmt.Errorf("plugin probe secret set: %w", err)
	}
	defer secrets.DeleteSecret(service, account)
	got, err := secrets.Secret(service, account)
	if err != nil {
		return fmt.Errorf("plugin probe secret get: %w", err)
	}
	if !bytes.Equal(got, data) {
		return fmt.Errorf("plugin probe secrets: roundtrip differs")
	}
	if err := secrets.DeleteSecret(service, account); err != nil {
		return fmt.Errorf("plugin probe secret delete: %w", err)
	}
	if _, err := secrets.Secret(service, account); !errors.Is(err, services.ErrSecretNotFound) {
		return fmt.Errorf("plugin probe secrets: missing entry returned %v", err)
	}

	tree, ok := p.(services.AccessibilityTree)
	if !ok {
		return fmt.Errorf("plugin probe accessibility tree: %w", host.ErrUnsupported)
	}
	if err := tree.UpdateAccessibilityTree([]services.AccessibilityNode{
		{ID: 0, ParentID: -1, ChildIDs: []int64{1}, Role: "group", Width: 100, Height: 100},
		{ID: 1, ParentID: 0, Role: "button", Label: "Probe", Width: 40, Height: 20, Actions: services.AccessClick},
	}); err != nil {
		return fmt.Errorf("plugin probe accessibility tree: %w", err)
	}
	if err := tree.UpdateAccessibilityTree(nil); err != nil {
		return fmt.Errorf("plugin probe accessibility clear: %w", err)
	}

	drag, ok := p.(services.Drag)
	if !ok {
		return fmt.Errorf("plugin probe drag: %w", host.ErrUnsupported)
	}
	if err := drag.SetDropEnabled(true); err != nil {
		return fmt.Errorf("plugin probe drag enable: %w", err)
	}
	if err := drag.SetDropEnabled(false); err != nil {
		return fmt.Errorf("plugin probe drag disable: %w", err)
	}

	audio, ok := p.(services.Audio)
	if !ok {
		return fmt.Errorf("plugin probe audio: %w", host.ErrUnsupported)
	}
	stream, err := audio.OpenAudioStream(48000, 2)
	if err != nil {
		return fmt.Errorf("plugin probe audio open: %w", err)
	}
	if err := errors.Join(stream.Write(make([]float32, 960*2)), stream.Close()); err != nil {
		return fmt.Errorf("plugin probe audio: %w", err)
	}
	// Presence only: the probe must not prompt for permissions or restart itself.
	if _, ok := p.(services.Permission); !ok {
		return fmt.Errorf("plugin probe permission: %w", host.ErrUnsupported)
	}
	if _, ok := p.(services.Process); !ok {
		return fmt.Errorf("plugin probe process: %w", host.ErrUnsupported)
	}
	mw, ok := p.(services.MultiWindow)
	if !ok {
		return fmt.Errorf("plugin probe multi-window: %w", host.ErrUnsupported)
	}
	device, ok := p.(gpu.NativeGLES)
	if !ok {
		return fmt.Errorf("plugin probe multi-window GLES: %w", host.ErrUnsupported)
	}
	winID, err := mw.CreateSubWindow(services.SubWindowConfig{Name: "ability-go-probe", Width: 240, Height: 160, X: 40, Y: 40, Decorations: true, Show: true, Focus: false})
	if err != nil {
		return fmt.Errorf("plugin probe create sub-window: %w", err)
	}
	destroyed := false
	defer func() {
		if !destroyed {
			_ = mw.DestroySubWindow(winID)
		}
	}()
	var surface host.Surface
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if ready, ok := mw.SubWindowSurface(winID); ok && ready.Valid() {
			surface = ready
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !surface.Valid() {
		return fmt.Errorf("plugin probe sub-window %d: surface readiness timed out", winID)
	}
	if err := device.BeginGLES(surface); err != nil {
		return fmt.Errorf("plugin probe sub-window GLES begin: %w", err)
	}
	if err := device.EndGLES(true); err != nil {
		return fmt.Errorf("plugin probe sub-window GLES present: %w", err)
	}
	if err := mw.DestroySubWindow(winID); err != nil {
		return fmt.Errorf("plugin probe destroy sub-window: %w", err)
	}
	destroyed = true
	return nil
}

func extrasProbe(s *host.Session) (string, error) {
	p := s.Platform()

	details, ok := p.(services.SystemDetails)
	if !ok {
		return "", fmt.Errorf("plugin probe system-details: %w", host.ErrUnsupported)
	}
	localeInfo, err := details.LocaleRegion()
	if err != nil {
		return "", fmt.Errorf("plugin probe locale-region: %w", err)
	}
	if localeInfo.Locale == "" {
		return "", fmt.Errorf("plugin probe locale-region: empty locale %+v", localeInfo)
	}
	pkgInfo, err := details.PackageInfo()
	if err != nil {
		return "", fmt.Errorf("plugin probe package-info: %w", err)
	}
	if pkgInfo.Identifier != "dev.ability.go.examples" {
		return "", fmt.Errorf("plugin probe package-info: unexpected identifier %q", pkgInfo.Identifier)
	}
	netStatus, err := details.NetworkStatus()
	if err != nil {
		return "", fmt.Errorf("plugin probe network-status: %w", err)
	}
	powerStatus, err := details.PowerStatus()
	if err != nil {
		return "", fmt.Errorf("plugin probe power-status: %w", err)
	}
	delayID, err := details.RequestSuspendDelay("ability-go-validation")
	if err != nil {
		return "", fmt.Errorf("plugin probe request-suspend-delay: %w", err)
	}
	if delayID <= 0 {
		return "", fmt.Errorf("plugin probe request-suspend-delay: invalid id %d", delayID)
	}
	if err := details.CancelSuspendDelay(delayID); err != nil {
		return "", fmt.Errorf("plugin probe cancel-suspend-delay: %w", err)
	}
	details.WatchSystemEvents(services.SystemEventCallbacks{StateChanged: func(string) {}})
	details.WatchSystemEvents(services.SystemEventCallbacks{})

	fm, ok := p.(services.FileManager)
	if !ok {
		return "", fmt.Errorf("plugin probe file-manager: %w", host.ErrUnsupported)
	}
	for _, tc := range []struct {
		name string
		path string
		ext  string
	}{
		{"path", "/tmp/probe.txt", ""},
		{"ext", "", "pdf"},
	} {
		raw, err := fm.FileIcon(tc.path, tc.ext, 32)
		if err != nil {
			return "", fmt.Errorf("plugin probe file-icon (%s): %w", tc.name, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return "", fmt.Errorf("plugin probe file-icon (%s) decode: %w", tc.name, err)
		}
		if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			return "", fmt.Errorf("plugin probe file-icon (%s) size=%v", tc.name, img.Bounds())
		}
	}
	_, trashErr := fm.TrashItem("file://docs/storage/Users/currentUser/Download/__ability_go_missing_probe__.txt")
	if trashErr != nil {
		if errors.Is(trashErr, host.ErrUnsupported) ||
			strings.Contains(trashErr.Error(), "Unsupported ohos.files") ||
			strings.Contains(trashErr.Error(), "requires bridge type") {
			return "", fmt.Errorf("plugin probe trash-item contract failure: %w", trashErr)
		}
	}

	wc, ok := p.(services.WindowControls)
	if !ok {
		return "", fmt.Errorf("plugin probe window-controls: %w", host.ErrUnsupported)
	}
	if err := wc.SetWindowPrivacyMode(0, true); err != nil {
		return "", fmt.Errorf("plugin probe window-privacy enable: %w", err)
	}
	if err := wc.SetWindowPrivacyMode(0, false); err != nil {
		return "", fmt.Errorf("plugin probe window-privacy disable: %w", err)
	}
	if err := wc.SetWindowShadow(0, true, 16); err != nil {
		return "", fmt.Errorf("plugin probe window-shadow enable: %w", err)
	}
	if err := wc.SetWindowShadow(0, false, 0); err != nil {
		return "", fmt.Errorf("plugin probe window-shadow disable: %w", err)
	}
	titleRect, err := wc.WindowTitleButtonRect(0)
	if err != nil {
		return "", fmt.Errorf("plugin probe title-button-rect: %w", err)
	}
	if titleRect.Width < 0 || titleRect.Height < 0 {
		return "", fmt.Errorf("plugin probe title-button-rect invalid: %+v", titleRect)
	}
	if err := wc.SetWindowInputRegion(0, nil, true); err != nil {
		return "", fmt.Errorf("plugin probe window-input-region: %w", err)
	}
	if err := wc.SetWindowBlur(0, 16); err != nil {
		return "", fmt.Errorf("plugin probe window-blur enable: %w", err)
	}
	if err := wc.SetWindowBlur(0, 0); err != nil {
		return "", fmt.Errorf("plugin probe window-blur disable: %w", err)
	}

	eph, ok := p.(services.EphemeralWebStore)
	if !ok {
		return "", fmt.Errorf("plugin probe ephemeral-web-store: %w", host.ErrUnsupported)
	}
	store := eph.EphemeralCookieStore()
	if store == nil {
		return "", fmt.Errorf("plugin probe ephemeral-cookie-store: nil")
	}
	const ephTarget = "https://ability-go-ephemeral.invalid/probe"
	ephCookie := services.WebViewCookie{Name: "eph", Value: "v1", Domain: "ability-go-ephemeral.invalid", Path: "/probe"}
	if err := store.SetCookie(ephTarget, ephCookie); err != nil {
		return "", fmt.Errorf("plugin probe ephemeral-cookie set: %w", err)
	}
	if list, err := store.Cookies(ephTarget); err != nil {
		return "", fmt.Errorf("plugin probe ephemeral-cookie get: %w", err)
	} else if len(list) == 0 {
		return "", fmt.Errorf("plugin probe ephemeral-cookie missing after set")
	}
	if err := store.DeleteCookie(ephTarget, ephCookie); err != nil {
		return "", fmt.Errorf("plugin probe ephemeral-cookie delete: %w", err)
	}
	if err := store.ClearCookies(); err != nil {
		return "", fmt.Errorf("plugin probe ephemeral-cookie clear: %w", err)
	}
	if err := eph.ClearEphemeralWebStorage(); err != nil {
		return "", fmt.Errorf("plugin probe ephemeral-storage clear: %w", err)
	}

	return fmt.Sprintf("locale=%s net=%t:%t power=%t:%t titleRect=%dx%d extras=1 web-controls=1",
		localeInfo.Locale, netStatus.Online, netStatus.Metered, powerStatus.OnBattery, powerStatus.HasBattery, titleRect.Width, titleRect.Height), nil
}
