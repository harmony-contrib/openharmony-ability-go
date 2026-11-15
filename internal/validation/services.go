//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"bytes"
	"errors"
	"fmt"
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
	mainline := mainlineProbe(s)
	video := videoProbe(s)
	wrap := func(name string, err error) error {
		if err == nil {
			return nil
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := errors.Join(wrap("basic", basic), wrap("capabilities", capabilities), wrap("mainline", mainline), wrap("video", video)); err != nil {
		return "", err
	}
	return "mainline-native=1 video-native=1 video-gpu=1 " + detail, nil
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
