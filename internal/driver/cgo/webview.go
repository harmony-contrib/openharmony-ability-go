//go:build openharmony && cgo

package cgo

/*
#include "services.h"
*/
import "C"
import (
	"encoding/base64"
	"fmt"
	"math"
	"strings"
	"time"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (p *Platform) CreateWebView(spec services.WebViewSpec) error {
	if spec.ID == "" || spec.Bounds.Width <= 0 || spec.Bounds.Height <= 0 {
		return fmt.Errorf("ability: invalid webview spec")
	}
	if _, exists := p.webviews[spec.ID]; exists {
		return fmt.Errorf("ability: duplicate webview ID")
	}
	if spec.URL == "" && spec.HTML == "" {
		// ohos.webview.create requires exactly one initial source (url or html).
		// Toolkits like MyGo and Viva create a WebView handle first and call
		// LoadURL/LoadHTML afterward, so seed an empty WebView with about:blank.
		spec.URL = "about:blank"
	}
	a := new(cArena)
	defer a.free()
	length := func(n int) C.OHAbility_Length {
		return C.OHAbility_Length{kind: C.OH_ABILITY_LENGTH_NUMBER, number: C.double(n)}
	}
	r := C.OHAbility_WebviewCreateRequest{id: a.str(spec.ID), has_window_id: true, window_id: C.int64_t(spec.WindowID), has_url: C.bool(spec.URL != ""), url: a.str(spec.URL), has_html: C.bool(spec.HTML != ""), html: a.str(spec.HTML), has_user_agent: C.bool(spec.UserAgent != ""), user_agent: a.str(spec.UserAgent), has_javascript_enabled: true, javascript_enabled: C.bool(spec.JavaScriptEnabled), has_devtools: true, devtools: C.bool(spec.DevTools), has_dom_storage_access: true, dom_storage_access: C.bool(spec.DOMStorage), has_underlay: C.bool(spec.Underlay || spec.Embedded), underlay: C.bool(spec.Underlay || spec.Embedded), has_incognito: true, incognito: C.bool(spec.Incognito), has_native_keyboard: true, native_keyboard: true,
		style: C.OHAbility_WebviewStyle{has_x: true, x: length(spec.Bounds.X), has_y: true, y: length(spec.Bounds.Y), has_width: true, width: length(spec.Bounds.Width), has_height: true, height: length(spec.Bounds.Height), has_visible: true, visible: C.bool(spec.Visible), has_background_color: C.bool(spec.BackgroundColor != ""), background_color: a.str(spec.BackgroundColor)},
		event_options: C.OHAbility_WebviewCallbackOptions{
			page_begin: true, page_end: true, title_change: true,
			load_error: true, key_event: C.bool(spec.Embedded),
			navigation_intercept: true, new_window: true,
			download_start: true, download_end: true,
			drag_drop: true, audio_state: true, window_exit: true,
			render_exited: true, permission_request: true,
			http_auth_request: true, ssl_error: true,
		}}
	if len(spec.InitializationScripts) > 256 {
		return fmt.Errorf("ability: too many webview scripts")
	}
	if len(spec.InitializationScripts) > 0 {
		mem := a.alloc(len(spec.InitializationScripts), unsafe.Sizeof(C.OHAbility_WebviewInitializationScript{}))
		if mem != nil {
			scripts := unsafe.Slice((*C.OHAbility_WebviewInitializationScript)(mem), len(spec.InitializationScripts))
			for i, script := range spec.InitializationScripts {
				rules := a.alloc(1, unsafe.Sizeof(uintptr(0)))
				if rules == nil {
					break
				}
				*(**C.char)(rules) = a.str("*")
				scripts[i] = C.OHAbility_WebviewInitializationScript{script: a.str(script), script_rules: C.OHAbility_StringList{data: (**C.char)(rules), length: 1}}
			}
			r.has_initialization_scripts = true
			r.initialization_scripts = C.OHAbility_WebviewInitializationScriptList{data: (*C.OHAbility_WebviewInitializationScript)(mem), length: C.size_t(len(scripts))}
		}
	}
	if a.err != nil {
		return a.err
	}
	// Custom hosts do not run MainPage's pre-IME synthesizer. Preserve native
	// ArkWeb key events instead of injecting its paired suppression shim.
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_Create(t, &r) })
	if err == nil && out.text != spec.ID {
		err = fmt.Errorf("ability: unexpected webview ID %q", out.text)
	}
	if err == nil {
		p.webviews[spec.ID] = 1
	}
	return err
}
func (p *Platform) webview(id string) error {
	if _, exists := p.webviews[id]; !exists {
		return fmt.Errorf("ability: unknown webview %q", id)
	}
	return nil
}

type webControllerCall func(C.uint64_t, *C.OHAbility_WebviewControllerRequest) C.int

func (p *Platform) webRequest(id string, fill func(*cArena, *C.OHAbility_WebviewControllerRequest), call webControllerCall) (pluginResult, error) {
	if err := p.webview(id); err != nil {
		return pluginResult{}, err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewControllerRequest{id: a.str(id)}
	if fill != nil {
		fill(a, &r)
	}
	if a.err != nil {
		return pluginResult{}, a.err
	}
	return invokePlugin(func(t C.uint64_t) C.int { return call(t, &r) })
}
func webAccepted(r pluginResult, err error) error {
	if err == nil && r.value == 0 {
		return fmt.Errorf("ability: webview operation rejected")
	}
	return err
}
func (p *Platform) RemoveWebView(id string) error {
	err := webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_Remove(t, r) }))
	if err == nil {
		delete(p.webviews, id)
		p.webMu.Lock()
		delete(p.webCallbacks, id)
		p.webMu.Unlock()
		for key := range p.protocols {
			if strings.HasPrefix(key, id+"\x00") {
				delete(p.protocols, key)
			}
		}
	}
	return err
}
func (p *Platform) SetWebViewBounds(id string, bounds services.Bounds) error {
	frame := services.WebViewRect{X: float64(bounds.X), Y: float64(bounds.Y), Width: float64(bounds.Width), Height: float64(bounds.Height)}
	viewport, err := services.ComposeWebView(frame, frame, nil)
	if err != nil {
		return err
	}
	return p.SetWebViewViewport(id, viewport)
}
func (p *Platform) SetWebViewViewport(id string, viewport services.WebViewViewport) error {
	if err := p.webview(id); err != nil {
		return err
	}
	if len(viewport.InputRegions) > 256 {
		return fmt.Errorf("ability: too many WebView input regions")
	}
	a := new(cArena)
	defer a.free()
	rect := func(r services.WebViewRect) C.OHAbility_WebviewRegion {
		return C.OHAbility_WebviewRegion{x: C.double(r.X), y: C.double(r.Y), width: C.double(r.Width), height: C.double(r.Height)}
	}
	r := C.OHAbility_WebviewViewportRequest{id: a.str(id), frame: rect(viewport.Frame), clip: rect(viewport.Clip)}
	if len(viewport.InputRegions) > 0 {
		mem := a.alloc(len(viewport.InputRegions), unsafe.Sizeof(C.OHAbility_WebviewRegion{}))
		if mem != nil {
			regions := unsafe.Slice((*C.OHAbility_WebviewRegion)(mem), len(viewport.InputRegions))
			for i, v := range viewport.InputRegions {
				regions[i] = rect(v)
			}
			r.input_regions = C.OHAbility_WebviewRegionList{data: (*C.OHAbility_WebviewRegion)(mem), length: C.size_t(len(regions))}
		}
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_SetViewport(t, &r) })
}
func (p *Platform) SetWebViewVisible(id string, visible bool) error {
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) {
		r.has_visible, r.visible = true, C.bool(visible)
	}, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_SetVisible(t, r)
	}))
}
func (p *Platform) WebViewLoadURL(id, url string) error {
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_url, r.url = true, a.str(url) }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_LoadUrl(t, r) }))
}
func (p *Platform) WebViewLoadHTML(id, html string) error {
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_html, r.html = true, a.str(html) }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_LoadHtml(t, r) }))
}
func (p *Platform) WebViewReload(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_Reload(t, r) }))
}
func (p *Platform) WebViewEvaluateScript(id, script string) (string, error) {
	if err := p.webview(id); err != nil {
		return "", err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewScriptRequest{id: a.str(id), script: a.str(script)}
	if a.err != nil {
		return "", a.err
	}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_EvaluateScript(t, &r) })
	return out.text, err
}
func (p *Platform) WebViewZoom(id string) (float64, error) { return p.webviews[id], p.webview(id) }
func (p *Platform) SetWebViewZoom(id string, zoom float64) error {
	if zoom <= 0 || math.IsNaN(zoom) || math.IsInf(zoom, 0) {
		return fmt.Errorf("ability: invalid webview zoom")
	}
	err := webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_zoom, r.zoom = true, C.double(zoom) }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_SetZoom(t, r) }))
	if err == nil {
		p.webviews[id] = zoom
	}
	return err
}
func (p *Platform) SetWebViewUserAgent(id, userAgent string) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewUserAgentRequest{id: a.str(id), user_agent: a.str(userAgent)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_SetUserAgent(t, &r) })
}
func (p *Platform) SetWebViewBackgroundColor(id, color string) error {
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_color, r.color = true, a.str(color) }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_SetBackgroundColor(t, r)
	}))
}

// WebViewOpenDevTools enables the platform's remote debugging access.
func (p *Platform) WebViewOpenDevTools(id string) error {
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_visible, r.visible = true, true }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_SetWebDebuggingAccess(t, r)
	}))
}
func (p *Platform) webPrint(id, path string, options *services.WebViewPDFOptions) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewPrintRequest{id: a.str(id), path: a.str(path)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int {
		if options != nil {
			r.has_pdf_config = true
			r.pdf_config = C.OHAbility_WebviewPdfConfig{has_width: true, width: C.double(options.Width), has_height: true, height: C.double(options.Height), has_margin_top: true, margin_top: C.double(options.MarginTop), has_margin_right: true, margin_right: C.double(options.MarginRight), has_margin_bottom: true, margin_bottom: C.double(options.MarginBottom), has_margin_left: true, margin_left: C.double(options.MarginLeft), has_should_print_background: true, should_print_background: C.bool(options.Background)}
			return C.og_Webview_CreatePdf(t, &r)
		}
		return C.og_Webview_Print(t, &r)
	})
}
func (p *Platform) WebViewPrint(id, path string) error {
	if path == "" {
		return fmt.Errorf("ability: empty print PDF path")
	}
	return p.webPrint(id, path, nil)
}
func (p *Platform) WebViewCreatePDF(id, path string, options services.WebViewPDFOptions) error {
	if path == "" {
		return fmt.Errorf("ability: empty PDF path")
	}
	return p.webPrint(id, path, &options)
}
func (p *Platform) WebViewCaptureScreenshot(id string) ([]byte, error) {
	r, err := p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_CaptureWebview(t, r)
	})
	if err != nil {
		return nil, err
	}
	if len(r.text) > 128<<20 {
		return nil, fmt.Errorf("ability: oversized webview screenshot")
	}
	text := strings.TrimPrefix(r.text, "data:image/png;base64,")
	png, err := base64.StdEncoding.DecodeString(text)
	if err == nil && (len(png) < 8 || string(png[:8]) != "\x89PNG\r\n\x1a\n") {
		err = fmt.Errorf("ability: invalid PNG screenshot")
	}
	if err != nil {
		return nil, err
	}
	return png, nil
}

//export GoAbilityPluginCookies
func GoAbilityPluginCookies(token C.uint64_t, status C.int, cookies *C.OHAbility_WebviewCookie, count C.size_t, errorText *C.char) {
	result := pluginResult{err: pluginError(int(status), C.GoString(errorText))}
	if uint64(count) > 100000 || count > 0 && cookies == nil {
		result.err = fmt.Errorf("ability: invalid cookie list")
	} else if cookies != nil {
		for _, c := range unsafe.Slice(cookies, int(count)) {
			v := services.WebViewCookie{Name: C.GoString(c.name), Value: C.GoString(c.value), Domain: C.GoString(c.domain), Path: C.GoString(c.path), Secure: bool(c.secure), HTTPOnly: bool(c.http_only), SameSite: C.GoString(c.same_site)}
			if bool(c.has_expires) {
				v.Expires = time.UnixMilli(int64(c.expires))
			}
			result.cookies = append(result.cookies, v)
		}
	}
	finishPlugin(uint64(token), result)
}
func (p *Platform) WebViewCookies(id, target string) ([]services.WebViewCookie, error) {
	r, err := p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_CookiesDetails(t, r)
	})
	if err != nil {
		return nil, err
	}
	return services.FilterWebViewCookies(r.cookies, target)
}
func (p *Platform) ClearWebViewCookies(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_ClearCookies(t, r)
	}))
}
func (p *Platform) SetWebViewCookie(id, url string, cookie services.WebViewCookie) error {
	if id != "" {
		if err := p.webview(id); err != nil {
			return err
		}
	}
	header, err := services.WebViewCookieHeader(cookie)
	if err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	if id == "" {
		request := C.OHAbility_WebviewDefaultSetCookieRequest{url: a.str(url), value: a.str(header)}
		if a.err != nil {
			return a.err
		}
		return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultSetCookie(t, &request) })
	}
	r := C.OHAbility_WebviewSetCookieRequest{id: a.str(id), url: a.str(url), value: a.str(header)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_SetCookie(t, &r) })
}
func (p *Platform) DeleteWebViewCookie(id, url string, cookie services.WebViewCookie) error {
	cookie.Value, cookie.MaxAge = "", -1
	return p.SetWebViewCookie(id, url, cookie)
}
func (p *Platform) ClearWebViewBrowsingData(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_ClearAllBrowsingData(t, r)
	}))
}
func (p *Platform) DeclareWebViewScheme(scheme string, options uint32) error {
	a := new(cArena)
	defer a.free()
	name := a.str(scheme)
	if a.err != nil {
		return a.err
	}
	return pluginError(int(C.OHAbility_Webview_DeclareScheme(name, C.uint32_t(options))), "declare webview scheme")
}

func (p *Platform) WebViewGoBack(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_GoBack(t, r) }))
}

func (p *Platform) WebViewGoForward(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_GoForward(t, r) }))
}

func (p *Platform) WebViewStopLoading(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_StopLoading(t, r)
	}))
}

func (p *Platform) WebViewCanGoBack(id string) (bool, error) {
	r, err := p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_CanGoBack(t, r) })
	return r.value != 0, err
}

func (p *Platform) WebViewCanGoForward(id string) (bool, error) {
	r, err := p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_CanGoForward(t, r)
	})
	return r.value != 0, err
}

func (p *Platform) SetWebViewPointerEvents(id string, enabled bool) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewPointerEventsRequest{id: a.str(id), enabled: C.bool(enabled)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_SetPointerEvents(t, &r) })
}

//export GoAbilityWebViewPointer
func GoAbilityWebViewPointer(id *C.char, x, y C.double, button C.int, modifiers C.uint32_t) C.int {
	// All values are copied inside the native callback; no borrowed storage is queued.
	key := C.GoString(id)
	event := services.WebViewPointer{X: float64(x), Y: float64(y), Button: int(button), Modifiers: uint32(modifiers)}
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[key].PointerDown
		p.webMu.RUnlock()
		if cb != nil {
			cb(event)
		}
	}); err != nil {
		return 0
	}
	return 1
}

func (p *Platform) FocusWebView(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_Focus(t, r) }))
}

type defaultCookieStore struct{ p *Platform }

func (p *Platform) DefaultCookieStore() services.CookieStore { return defaultCookieStore{p} }
func (s defaultCookieStore) Cookies(target string) ([]services.WebViewCookie, error) {
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultCookies(t) })
	if err != nil {
		return nil, err
	}
	return services.FilterWebViewCookies(r.cookies, target)
}
func (s defaultCookieStore) SetCookie(target string, cookie services.WebViewCookie) error {
	return s.p.SetWebViewCookie("", target, cookie)
}
func (s defaultCookieStore) DeleteCookie(target string, cookie services.WebViewCookie) error {
	cookie.Value, cookie.MaxAge = "", -1
	return s.SetCookie(target, cookie)
}
func (s defaultCookieStore) ClearCookies() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultClearCookies(t) })
}

func (*Platform) ClearDefaultResourceCache() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultClearResourceCache(t) })
}

func (*Platform) ClearDefaultWebStorage() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultClearWebStorage(t) })
}

func (*Platform) ClearDefaultHTTPAuth() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_DefaultClearHttpAuth(t) })
}

type ephemeralCookieStore struct{ p *Platform }

func (p *Platform) EphemeralCookieStore() services.CookieStore { return ephemeralCookieStore{p} }
func (s ephemeralCookieStore) Cookies(target string) ([]services.WebViewCookie, error) {
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_EphemeralCookies(t) })
	if err != nil {
		return nil, err
	}
	return services.FilterWebViewCookies(r.cookies, target)
}
func (s ephemeralCookieStore) SetCookie(target string, cookie services.WebViewCookie) error {
	header, err := services.WebViewCookieHeader(cookie)
	if err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	u, v := a.str(target), a.str(header)
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_EphemeralSetCookie(t, u, v) })
}
func (s ephemeralCookieStore) DeleteCookie(target string, cookie services.WebViewCookie) error {
	cookie.Value, cookie.MaxAge = "", -1
	return s.SetCookie(target, cookie)
}
func (s ephemeralCookieStore) ClearCookies() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_EphemeralClearCookies(t) })
}
func (*Platform) ClearEphemeralWebStorage() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_EphemeralClearWebStorage(t) })
}

//export GoAbilityWebViewWillNavigate
func GoAbilityWebViewWillNavigate(id, target *C.char) C.int {
	key, u := C.GoString(id), C.GoString(target)
	s := activeSession()
	if s == nil {
		return 0
	}
	p, ok := s.Platform().(*Platform)
	if !ok {
		return 0
	}
	p.webMu.RLock()
	cb := p.webCallbacks[key]
	p.webMu.RUnlock()
	if inPluginCall.Load() > 0 || cb.WillNavigate == nil {
		if cb.Navigation != nil {
			_ = s.Post(func() { cb.Navigation(u) })
		}
		return 0
	}
	reply := make(chan bool, 1)
	if err := s.Post(func() {
		p.webMu.RLock()
		currentCB := p.webCallbacks[key]
		p.webMu.RUnlock()
		if currentCB.Navigation != nil {
			currentCB.Navigation(u)
		}
		allow := true
		if currentCB.WillNavigate != nil {
			allow = currentCB.WillNavigate(u)
		}
		reply <- allow
	}); err != nil {
		return 0
	}
	select {
	case allow := <-reply:
		if !allow {
			return 1
		}
		return 0
	case <-time.After(1200 * time.Millisecond):
		return 0
	}
}

//export GoAbilityWebViewNewWindow
func GoAbilityWebViewNewWindow(id, target *C.char, isAlert, isUserTrigger C.bool) C.int {
	key, u := C.GoString(id), C.GoString(target)
	alert, trigger := bool(isAlert), bool(isUserTrigger)
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[key]
		p.webMu.RUnlock()
		if cb.NewWindowFull != nil {
			cb.NewWindowFull(u, alert, trigger)
		} else if cb.NewWindow != nil {
			cb.NewWindow(u)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewDownloadStart
func GoAbilityWebViewDownloadStart(id, target, tempPath, suggestedName, downloadID *C.char) C.int {
	key, u := C.GoString(id), C.GoString(target)
	tmp, sugg, dlID := C.GoString(tempPath), C.GoString(suggestedName), C.GoString(downloadID)
	s := activeSession()
	if s == nil {
		return 0
	}
	p, ok := s.Platform().(*Platform)
	if !ok {
		return 0
	}
	p.webMu.RLock()
	cb := p.webCallbacks[key]
	p.webMu.RUnlock()
	if cb.DownloadStartFull != nil && dlID != "" {
		if err := s.Post(func() {
			p.webMu.RLock()
			currentCB := p.webCallbacks[key]
			p.webMu.RUnlock()
			if currentCB.DownloadStartFull != nil {
				currentCB.DownloadStartFull(u, tmp, sugg, dlID)
			}
		}); err != nil {
			return 0
		}
		return 1
	}
	if cb.DownloadStart != nil {
		_ = s.Post(func() {
			p.webMu.RLock()
			currentCB := p.webCallbacks[key]
			p.webMu.RUnlock()
			if currentCB.DownloadStart != nil {
				currentCB.DownloadStart(u)
			}
		})
	}
	return 0
}

//export GoAbilityWebViewLoadError
func GoAbilityWebViewLoadError(id, target *C.char, code C.int32_t, description *C.char) C.int {
	key, u, desc, errCode := C.GoString(id), C.GoString(target), C.GoString(description), int(code)
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[key].LoadError
		p.webMu.RUnlock()
		if cb != nil {
			cb(u, errCode, desc)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewKeyEvent
func GoAbilityWebViewKeyEvent(id, kind, key, code *C.char, keyCode C.int32_t, shift, ctrl, alt, meta, repeat C.bool) C.int {
	wvID := C.GoString(id)
	ev := services.WebViewKeyEvent{
		Kind: C.GoString(kind), Key: C.GoString(key), Code: C.GoString(code),
		KeyCode: int32(keyCode),
		Shift:   bool(shift), Ctrl: bool(ctrl), Alt: bool(alt), Meta: bool(meta), Repeat: bool(repeat),
	}
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[wvID].KeyEvent
		p.webMu.RUnlock()
		if cb != nil {
			cb(ev)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewDrop
func GoAbilityWebViewDrop(id *C.char, x, y C.double, paths **C.char, count C.size_t) C.int {
	wvID := C.GoString(id)
	dx, dy := float64(x), float64(y)
	var list []string
	if paths != nil && uint64(count) > 0 && uint64(count) <= 4096 {
		list = make([]string, 0, int(count))
		for _, p := range unsafe.Slice(paths, int(count)) {
			list = append(list, C.GoString(p))
		}
	}
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[wvID].Drop
		p.webMu.RUnlock()
		if cb != nil {
			cb(dx, dy, list)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewPermissionRequest
func GoAbilityWebViewPermissionRequest(id, requestID, origin *C.char, resources **C.char, count C.size_t) C.int {
	wvID, reqID, orig := C.GoString(id), C.GoString(requestID), C.GoString(origin)
	var list []string
	if resources != nil && uint64(count) > 0 && uint64(count) <= 64 {
		list = make([]string, 0, int(count))
		for _, r := range unsafe.Slice(resources, int(count)) {
			list = append(list, C.GoString(r))
		}
	}
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[wvID].PermissionRequest
		p.webMu.RUnlock()
		if cb != nil {
			cb(reqID, orig, list)
		} else {
			_ = p.WebViewResolvePermission(wvID, reqID, false, nil)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewHTTPAuthRequest
func GoAbilityWebViewHTTPAuthRequest(id, requestID, host, realm *C.char) C.int {
	wvID, reqID, h, rl := C.GoString(id), C.GoString(requestID), C.GoString(host), C.GoString(realm)
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[wvID].HTTPAuthRequest
		p.webMu.RUnlock()
		if cb != nil {
			cb(reqID, h, rl)
		} else {
			_ = p.WebViewResolveHTTPAuth(wvID, reqID, "cancel", "", "")
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewSSLError
func GoAbilityWebViewSSLError(id, requestID, target *C.char, errorCode C.int32_t, errorName *C.char, isMainFrame C.bool, certB64 *C.char) C.int {
	wvID := C.GoString(id)
	ev := services.WebViewSSLError{
		RequestID:   C.GoString(requestID),
		URL:         C.GoString(target),
		ErrorCode:   int32(errorCode),
		ErrorName:   C.GoString(errorName),
		IsMainFrame: bool(isMainFrame),
	}
	if b64 := C.GoString(certB64); b64 != "" {
		if der, err := base64.StdEncoding.DecodeString(b64); err == nil {
			ev.CertDER = der
		}
	}
	s := activeSession()
	if s == nil {
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		p.webMu.RLock()
		cb := p.webCallbacks[wvID].SSLError
		p.webMu.RUnlock()
		if cb != nil {
			cb(ev)
		} else {
			_ = p.WebViewResolveSSLError(wvID, ev.RequestID, false)
		}
	}); err != nil {
		return 0
	}
	return 1
}

//export GoAbilityWebViewAsyncScript
func GoAbilityWebViewAsyncScript(token C.uint64_t, status C.int, ok, isSyntaxErr C.bool, value, scriptErr, bridgeErr *C.char) {
	if status != 0 {
		finishPlugin(uint64(token), pluginResult{err: pluginError(int(status), C.GoString(bridgeErr))})
		return
	}
	if !bool(ok) {
		msg := C.GoString(scriptErr)
		if bool(isSyntaxErr) && !strings.HasPrefix(msg, "SyntaxError") {
			msg = "SyntaxError: " + msg
		}
		if msg == "" {
			msg = "async script failed"
		}
		finishPlugin(uint64(token), pluginResult{err: fmt.Errorf("%s", msg)})
		return
	}
	finishPlugin(uint64(token), pluginResult{value: 1, text: C.GoString(value)})
}

func (p *Platform) WebViewEvaluateAsyncScript(id, script string) (string, error) {
	if err := p.webview(id); err != nil {
		return "", err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewScriptRequest{id: a.str(id), script: a.str(script)}
	if a.err != nil {
		return "", a.err
	}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_EvaluateAsyncScript(t, &r) })
	return out.text, err
}

func (p *Platform) WebViewReloadIgnoreCache(id string) error {
	return webAccepted(p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_ReloadIgnoreCache(t, r)
	}))
}

func (p *Platform) WebViewSerializeState(id string) ([]byte, error) {
	out, err := p.webRequest(id, nil, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_SerializeState(t, r)
	})
	if err != nil {
		return nil, err
	}
	if out.value == 0 || out.text == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(out.text)
}

func (p *Platform) WebViewRestoreState(id string, state []byte) (bool, error) {
	if err := p.webview(id); err != nil {
		return false, err
	}
	if len(state) == 0 {
		return false, nil
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewRestoreStateRequest{
		id:           a.str(id),
		state_base64: a.str(base64.StdEncoding.EncodeToString(state)),
	}
	if a.err != nil {
		return false, a.err
	}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Webview_RestoreState(t, &r) })
	return out.value != 0, err
}

func (p *Platform) SetWebViewAudioMuted(id string, muted bool) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewAudioMutedRequest{id: a.str(id), muted: C.bool(muted)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_SetAudioMuted(t, &r) })
}

func (p *Platform) UpdateWebViewDocumentOptions(id string, jsEnabled *bool, scripts []string) error {
	if err := p.webview(id); err != nil {
		return err
	}
	if len(scripts) > 256 {
		return fmt.Errorf("ability: too many webview scripts")
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewDocumentOptionsRequest{id: a.str(id)}
	if jsEnabled != nil {
		r.has_javascript_enabled = true
		r.javascript_enabled = C.bool(*jsEnabled)
	}
	if scripts != nil {
		r.has_initialization_scripts = true
		if len(scripts) > 0 {
			mem := a.alloc(len(scripts), unsafe.Sizeof(C.OHAbility_WebviewInitializationScript{}))
			if mem != nil {
				slice := unsafe.Slice((*C.OHAbility_WebviewInitializationScript)(mem), len(scripts))
				for i, s := range scripts {
					rules := a.alloc(1, unsafe.Sizeof(uintptr(0)))
					if rules == nil {
						break
					}
					*(**C.char)(rules) = a.str("*")
					slice[i] = C.OHAbility_WebviewInitializationScript{
						script:       a.str(s),
						script_rules: C.OHAbility_StringList{data: (**C.char)(rules), length: 1},
					}
				}
				r.initialization_scripts = C.OHAbility_WebviewInitializationScriptList{
					data:   (*C.OHAbility_WebviewInitializationScript)(mem),
					length: C.size_t(len(scripts)),
				}
			}
		}
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_UpdateDocumentOptions(t, &r) })
}

func (p *Platform) WebViewResolveDownload(id, downloadID string, allow bool, path string) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewResolveDownloadRequest{
		id:          a.str(id),
		download_id: a.str(downloadID),
		allow:       C.bool(allow),
		has_path:    C.bool(path != ""),
		path:        a.str(path),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_ResolveDownload(t, &r) })
}

func (p *Platform) WebViewResolvePermission(id, requestID string, allow bool, resources []string) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	resList, freeList, err := cstrings(resources)
	if err != nil {
		return err
	}
	defer freeList()
	r := C.OHAbility_WebviewResolvePermissionRequest{
		id:         a.str(id),
		request_id: a.str(requestID),
		allow:      C.bool(allow),
		resources:  resList,
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_ResolvePermissionRequest(t, &r) })
}

func (p *Platform) WebViewResolveHTTPAuth(id, requestID, action, username, password string) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewResolveHttpAuthRequest{
		id:           a.str(id),
		request_id:   a.str(requestID),
		action:       a.str(action),
		has_username: C.bool(username != ""),
		username:     a.str(username),
		has_password: C.bool(password != ""),
		password:     a.str(password),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_ResolveHttpAuth(t, &r) })
}

func (p *Platform) WebViewResolveSSLError(id, requestID string, allow bool) error {
	if err := p.webview(id); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewResolveSslErrorRequest{
		id:         a.str(id),
		request_id: a.str(requestID),
		allow:      C.bool(allow),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Webview_ResolveSslError(t, &r) })
}

var (
	_ services.WebViewControls   = (*Platform)(nil)
	_ services.EphemeralWebStore = (*Platform)(nil)
)
