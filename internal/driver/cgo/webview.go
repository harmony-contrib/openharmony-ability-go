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
	"net/http"
	"strings"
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
	a := new(cArena)
	defer a.free()
	length := func(n int) C.OHAbility_Length {
		return C.OHAbility_Length{kind: C.OH_ABILITY_LENGTH_NUMBER, number: C.double(n)}
	}
	r := C.OHAbility_WebviewCreateRequest{id: a.str(spec.ID), has_window_id: true, window_id: C.int64_t(spec.WindowID), has_url: C.bool(spec.URL != ""), url: a.str(spec.URL), has_html: C.bool(spec.HTML != ""), html: a.str(spec.HTML), has_user_agent: C.bool(spec.UserAgent != ""), user_agent: a.str(spec.UserAgent), has_javascript_enabled: true, javascript_enabled: C.bool(spec.JavaScriptEnabled), has_devtools: true, devtools: C.bool(spec.DevTools), has_dom_storage_access: true, dom_storage_access: C.bool(spec.DOMStorage),
		style:         C.OHAbility_WebviewStyle{has_x: true, x: length(spec.Bounds.X), has_y: true, y: length(spec.Bounds.Y), has_width: true, width: length(spec.Bounds.Width), has_height: true, height: length(spec.Bounds.Height), has_visible: true, visible: C.bool(spec.Visible), has_background_color: C.bool(spec.BackgroundColor != ""), background_color: a.str(spec.BackgroundColor)},
		event_options: C.OHAbility_WebviewCallbackOptions{page_begin: true, page_end: true, title_change: true, navigation_intercept: true, new_window: true, download_start: true, download_end: true}}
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
		delete(p.webCallbacks, id)
		for key := range p.protocols {
			if strings.HasPrefix(key, id+"\x00") {
				delete(p.protocols, key)
			}
		}
	}
	return err
}
func (p *Platform) SetWebViewBounds(id string, bounds services.Bounds) error {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return fmt.Errorf("ability: invalid webview bounds")
	}
	return webAccepted(p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) {
		r.has_x, r.has_y, r.has_width, r.has_height = true, true, true, true
		r.x, r.y, r.width, r.height = C.double(bounds.X), C.double(bounds.Y), C.double(bounds.Width), C.double(bounds.Height)
	}, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int { return C.og_Webview_SetBounds(t, r) }))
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
func (p *Platform) webPrint(id, path string, pdf bool) error {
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
		if pdf {
			return C.og_Webview_CreatePdf(t, &r)
		}
		return C.og_Webview_Print(t, &r)
	})
}
func (p *Platform) WebViewPrint(id string) error { return p.webPrint(id, "", false) }
func (p *Platform) WebViewCreatePDF(id, path string) error {
	if path == "" {
		return fmt.Errorf("ability: empty PDF path")
	}
	return p.webPrint(id, path, true)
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
func (p *Platform) WebViewCookies(id, url string) ([]services.WebViewCookie, error) {
	r, err := p.webRequest(id, func(a *cArena, r *C.OHAbility_WebviewControllerRequest) { r.has_url, r.url = true, a.str(url) }, func(t C.uint64_t, r *C.OHAbility_WebviewControllerRequest) C.int {
		return C.og_Webview_CookiesWithUrl(t, r)
	})
	if err != nil {
		return nil, err
	}
	req := http.Request{Header: http.Header{"Cookie": []string{r.text}}}
	var cookies []services.WebViewCookie
	for _, c := range req.Cookies() {
		cookies = append(cookies, services.WebViewCookie{Name: c.Name, Value: c.Value})
	}
	return cookies, nil
}
func (p *Platform) SetWebViewCookie(id, url string, cookie services.WebViewCookie) error {
	if err := p.webview(id); err != nil {
		return err
	}
	c := http.Cookie{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HttpOnly: cookie.HTTPOnly, MaxAge: cookie.MaxAge}
	if err := c.Valid(); err != nil {
		return err
	}
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_WebviewSetCookieRequest{id: a.str(id), url: a.str(url), value: a.str(c.String())}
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
