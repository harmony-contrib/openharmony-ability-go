//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

// Runs against the packaged native/ArkTS stack, not the host fake platform.
// The clipboard snapshot is restored before returning, including on failure.
func mainlineProbe(s *host.Session) (err error) {
	p := s.Platform()
	permissions, ok := p.(services.Permission)
	if !ok {
		return fmt.Errorf("mainline clipboard permission interface missing")
	}
	codes, err := permissions.RequestPermissions([]string{"ohos.permission.READ_PASTEBOARD"})
	if err != nil {
		return fmt.Errorf("mainline clipboard permission: %w", err)
	}
	if len(codes) != 1 || codes[0] != 0 {
		return fmt.Errorf("mainline clipboard permission denied: %v", codes)
	}
	clipboard := p.(services.Clipboard)
	previous, err := clipboard.ReadClipboard(nil)
	if err != nil {
		return fmt.Errorf("mainline clipboard snapshot: %w", err)
	}
	defer func() {
		if restore := clipboard.WriteClipboard(previous); restore != nil && err == nil {
			err = fmt.Errorf("mainline clipboard restore: %w", restore)
		}
	}()
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	picture.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, picture); err != nil {
		return err
	}
	if err = clipboard.WriteClipboard([]services.Record{{{Format: "image/png", Bytes: encoded.Bytes()}}}); err != nil {
		return fmt.Errorf("mainline PNG write: %w", err)
	}
	data, err := services.ClipboardImage(clipboard)
	if err != nil {
		return fmt.Errorf("mainline PNG read: %w", err)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("mainline PNG decode: %w", err)
	}
	if decoded.Bounds().Dx() != 2 || decoded.Bounds().Dy() != 1 {
		return fmt.Errorf("mainline PNG dimensions: %v", decoded.Bounds())
	}
	red, _, _, _ := decoded.At(0, 0).RGBA()
	_, _, blue, _ := decoded.At(1, 0).RGBA()
	if red != 65535 || blue != 65535 {
		return fmt.Errorf("mainline PNG colors: %d,%d", red, blue)
	}
	notifications, ok := p.(services.NotificationResponses)
	if !ok {
		return fmt.Errorf("mainline notification interface missing")
	}
	tag, matched, err := notifications.ParseNotificationResponse("abilitygo://response?tag=probe%2Fmainline")
	if err != nil || !matched || tag != "probe/mainline" {
		return fmt.Errorf("mainline notification response: %q %t %v", tag, matched, err)
	}
	if _, matched, err = notifications.ParseNotificationResponse("https://example.invalid/response?tag=probe"); err != nil || matched {
		return fmt.Errorf("mainline ordinary URI: %t %v", matched, err)
	}
	web := p.(services.WebView)
	const id = "ability-go-mainline-probe"
	loaded, timedOut := false, false
	web.WatchWebView(id, services.WebViewCallbacks{PageEnd: func(string) { loaded = true }})
	defer web.WatchWebView(id, services.WebViewCallbacks{})
	if err = web.CreateWebView(services.WebViewSpec{ID: id, URL: "about:blank", Visible: true, JavaScriptEnabled: true, Bounds: services.Bounds{Width: 160, Height: 90}}); err != nil {
		return fmt.Errorf("mainline web create: %w", err)
	}
	defer func() {
		if remove := web.RemoveWebView(id); remove != nil && err == nil {
			err = fmt.Errorf("mainline web remove: %w", remove)
		}
	}()
	// Creation resolves when the controller attaches, before its initial
	// navigation finishes. Wait for the real page event on the serial executor;
	// focusing the old document cannot establish the new document's focus.
	deadline := time.AfterFunc(10*time.Second, func() { s.Post(func() { timedOut = true }) })
	defer deadline.Stop()
	for !loaded && !timedOut {
		if err = s.StepPosted(); err != nil {
			return fmt.Errorf("mainline web page wait: %w", err)
		}
	}
	if !loaded {
		return fmt.Errorf("mainline web page did not finish loading")
	}
	webFocus, ok := p.(services.WebViewFocus)
	if !ok {
		return fmt.Errorf("mainline web focus interface missing")
	}
	surfaceFocus, ok := p.(services.SurfaceFocus)
	if !ok {
		return fmt.Errorf("mainline surface focus interface missing")
	}
	if err = webFocus.FocusWebView(id); err != nil {
		return fmt.Errorf("mainline web focus: %w", err)
	}
	if focused, evalErr := waitWebFocusState(s, web, id, "true"); evalErr != nil || focused != "true" {
		return fmt.Errorf("mainline web focus state: %q %v", focused, evalErr)
	}
	if err = surfaceFocus.FocusSurface(0); err != nil {
		return fmt.Errorf("mainline surface focus: %w", err)
	}
	if focused, evalErr := waitWebFocusState(s, web, id, "false"); evalErr != nil || focused != "false" {
		return fmt.Errorf("mainline surface focus state: %q %v", focused, evalErr)
	}
	frame := services.WebViewRect{X: 2, Y: 4, Width: 160, Height: 90}
	viewport, err := services.ComposeWebView(frame, services.WebViewRect{X: 12, Y: 14, Width: 100, Height: 60}, []services.WebViewRect{{X: 30, Y: 20, Width: 20, Height: 20}})
	if err != nil {
		return err
	}
	if err = web.SetWebViewViewport(id, viewport); err != nil {
		return fmt.Errorf("mainline viewport: %w", err)
	}
	viewport.InputRegions = nil
	if err = web.SetWebViewViewport(id, viewport); err != nil {
		return fmt.Errorf("mainline occluded viewport: %w", err)
	}
	const target = "https://ability-go-parity.invalid/path/page"
	cookie := services.WebViewCookie{Name: "mainline", Value: "value", Domain: "ability-go-parity.invalid", Path: "/path", Secure: true, HTTPOnly: true, SameSite: "Strict", Expires: time.Now().Add(time.Hour)}
	if err = web.SetWebViewCookie(id, target, cookie); err != nil {
		return fmt.Errorf("mainline cookie set: %w", err)
	}
	defer web.DeleteWebViewCookie(id, target, cookie)
	cookies, err := web.WebViewCookies(id, target)
	if err != nil {
		return fmt.Errorf("mainline cookies: %w", err)
	}
	found := false
	for _, v := range cookies {
		if v.Name == cookie.Name {
			found = v.Value == cookie.Value && v.Path == cookie.Path && v.Secure && v.HTTPOnly && v.SameSite == "Strict" && !v.Expires.IsZero()
		}
	}
	if !found {
		return fmt.Errorf("mainline cookie attributes missing: %+v", cookies)
	}
	cookies, err = web.WebViewCookies(id, "https://ability-go-parity.invalid/path-other")
	if err != nil {
		return err
	}
	for _, v := range cookies {
		if v.Name == cookie.Name {
			return fmt.Errorf("mainline cookie path boundary ignored")
		}
	}
	controls, ok := p.(services.WebViewControls)
	if !ok {
		return fmt.Errorf("mainline web controls interface missing")
	}
	asyncVal, err := controls.WebViewEvaluateAsyncScript(id, "return await Promise.resolve('async-ok')")
	if err != nil || asyncVal != "async-ok" {
		return fmt.Errorf("mainline async eval: %q %v", asyncVal, err)
	}
	if err = controls.SetWebViewAudioMuted(id, true); err != nil {
		return fmt.Errorf("mainline audio mute: %w", err)
	}
	if err = controls.SetWebViewAudioMuted(id, false); err != nil {
		return fmt.Errorf("mainline audio unmute: %w", err)
	}
	state, err := controls.WebViewSerializeState(id)
	if err != nil {
		return fmt.Errorf("mainline serialize state: %w", err)
	}
	if len(state) > 0 {
		if _, err = controls.WebViewRestoreState(id, state); err != nil {
			return fmt.Errorf("mainline restore state: %w", err)
		}
	}
	return nil
}

func waitWebFocusState(s *host.Session, web services.WebView, id string, want string) (string, error) {
	deadline := time.Now().Add(time.Second)
	var last string
	var evalErr error
	for {
		last, evalErr = web.WebViewEvaluateScript(id, "document.hasFocus()")
		if evalErr == nil && last == want {
			return last, nil
		}
		if time.Now().After(deadline) {
			return last, evalErr
		}
		if stepErr := s.StepPosted(); stepErr != nil {
			return last, stepErr
		}
		time.Sleep(20 * time.Millisecond)
	}
}
