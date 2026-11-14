//go:build mygo_custom_backend && !js

package mygo

import (
	"context"
	"fmt"
	"html"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type webView struct {
	backend.WindowBase
	w                         *window
	native                    services.WebView
	id                        string
	handler                   backend.WindowHandler
	closed, loading, devtools bool
	url, title, userAgent     string
}

func (a *Adapter) WebViewAvailable() bool {
	_, ok := a.session.Platform().(services.WebView)
	return ok
}
func (w *window) NewWebView(o *backend.WindowOptions, h backend.WindowHandler) (backend.WebView, error) {
	return w.createWebView(o, h)
}
func (w *window) createWebView(o *backend.WindowOptions, h backend.WindowHandler) (*webView, error) {
	if w.closed || w.a.closed {
		return nil, host.ErrClosed
	}
	n, ok := w.a.session.Platform().(services.WebView)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	if o == nil {
		return nil, fmt.Errorf("mygo: nil webview options")
	}
	if o.DataStore != nil {
		return nil, fmt.Errorf("%w: isolated webview data stores", backend.ErrUnsupported)
	}
	w.a.nextView++
	v := &webView{w: w, native: n, id: "mygo-web-" + strconv.FormatUint(w.a.nextView, 10), handler: h, userAgent: strings.TrimSpace(o.UserAgent + " " + o.UserAgentSuffix), devtools: o.DevTools}
	opened := false
	defer func() {
		if !opened {
			v.closed = true
		}
	}()
	for _, scheme := range o.Schemes {
		if err := w.a.declareScheme(n, scheme); err != nil {
			return nil, err
		}
		if err := n.BindWebViewProtocol(v.id, scheme, v.serve); err != nil {
			return nil, err
		}
	}
	scripts, err := v.scripts(o.UserScripts)
	if err != nil {
		return nil, err
	}
	color := ""
	if o.BackgroundColor != nil {
		color = webColor(*o.BackgroundColor)
	}
	if err := n.CreateWebView(services.WebViewSpec{InitializationScripts: scripts, ID: v.id, WindowID: w.id, Bounds: services.Bounds{Width: max(1, o.Width), Height: max(1, o.Height)}, UserAgent: v.userAgent, BackgroundColor: color, JavaScriptEnabled: true, DOMStorage: true, DevTools: o.DevTools}); err != nil {
		return nil, err
	}
	if w.webViews == nil {
		w.webViews = map[string]*webView{}
	}
	w.webViews[v.id] = v
	dispatch := func(f func()) {
		_ = w.a.session.Post(func() {
			if !v.closed && !w.closed && !w.a.closed && h != nil {
				f()
			}
		})
	}
	n.WatchWebView(v.id, services.WebViewCallbacks{
		PageBegin: func(u string) { dispatch(func() { v.url = u; v.loading = true; h.NavigationStarted(u) }) },
		PageEnd: func(u string) {
			dispatch(func() { v.url = u; v.loading = false; h.NavigationCommitted(u); h.LoadFinished() })
		},
		TitleChange: func(title string) { dispatch(func() { v.title = title; h.TitleChanged(title) }) },
	})
	if o.Zoom > 0 {
		if err := n.SetWebViewZoom(v.id, o.Zoom); err != nil {
			v.Close()
			return nil, err
		}
	}
	opened = true
	return v, nil
}
func webColor(c backend.Color) string { return fmt.Sprintf("#%02x%02x%02x%02x", c.A, c.R, c.G, c.B) }
func (w *window) PlaceWebViews(items []backend.WebViewPlacement) {
	seen := map[string]bool{}
	for _, p := range items {
		v, ok := p.WebView.(*webView)
		if !ok || v.w != w || v.closed {
			w.a.serviceError = backend.ErrUnsupported
			continue
		}
		visible := p.Frame.W > 0 && p.Frame.H > 0 && p.Clip.W > 0 && p.Clip.H > 0
		if visible {
			rect := func(r backend.RectF) services.WebViewRect {
				return services.WebViewRect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}
			}
			covers := make([]services.WebViewRect, len(p.Covers))
			for i, c := range p.Covers {
				covers[i] = rect(c)
			}
			viewport, err := services.ComposeWebView(rect(p.Frame), rect(p.Clip), covers)
			if err == nil {
				err = v.native.SetWebViewViewport(v.id, viewport)
			}
			if err != nil {
				w.a.serviceError = err
				continue
			}

		}
		seen[v.id] = true
		w.a.serviceError = v.native.SetWebViewVisible(v.id, visible)
	}
	for id, v := range w.webViews {
		if v != w.page && !seen[id] {
			if err := v.native.SetWebViewVisible(id, false); err != nil {
				w.a.serviceError = err
			}
		}
	}
}
func (v *webView) do(f func() error) {
	if !v.closed {
		if err := f(); err != nil {
			v.w.a.serviceError = err
		}
	}
}
func (v *webView) LoadURL(u string) { v.do(func() error { return v.native.WebViewLoadURL(v.id, u) }) }
func (v *webView) LoadHTML(content, base string) {
	if base != "" {
		content = "<base href=\"" + html.EscapeString(base) + "\">" + content
	}
	v.do(func() error { return v.native.WebViewLoadHTML(v.id, content) })
}
func (v *webView) LoadFile(path, fragment string) {
	u := url.URL{Scheme: "file", Path: path, Fragment: fragment}
	v.LoadURL(u.String())
}
func (v *webView) Reload(bool) { v.do(func() error { return v.native.WebViewReload(v.id) }) }
func (v *webView) Eval(script string) {
	v.do(func() error { _, err := v.native.WebViewEvaluateScript(v.id, script); return err })
}
func (v *webView) CallAsyncFunction(script string, done func(string, error)) {
	if done == nil {
		return
	}
	if v.closed {
		done("", host.ErrClosed)
		return
	}
	value, err := v.native.WebViewEvaluateScript(v.id, script)
	done(value, err)
}
func (v *webView) StopLoading() { v.do(func() error { return v.native.WebViewStopLoading(v.id) }) }
func (v *webView) GoBack()      { v.do(func() error { return v.native.WebViewGoBack(v.id) }) }
func (v *webView) GoForward()   { v.do(func() error { return v.native.WebViewGoForward(v.id) }) }
func (v *webView) canNavigate(direction string) bool {
	if v.closed {
		return false
	}
	var value bool
	var err error
	if direction == "Back" {
		value, err = v.native.WebViewCanGoBack(v.id)
	} else {
		value, err = v.native.WebViewCanGoForward(v.id)
	}
	if err != nil {
		v.w.a.serviceError = err
		return false
	}
	return value
}
func (v *webView) CanGoBack() bool    { return v.canNavigate("Back") }
func (v *webView) CanGoForward() bool { return v.canNavigate("Forward") }
func (v *webView) URL() string        { return v.url }
func (v *webView) IsLoading() bool    { return v.loading }
func (v *webView) SetZoom(value float64) {
	v.do(func() error { return v.native.SetWebViewZoom(v.id, value) })
}
func (v *webView) Zoom() float64 {
	if v.closed {
		return 1
	}
	value, err := v.native.WebViewZoom(v.id)
	v.w.a.serviceError = err
	return value
}
func (v *webView) SetUserAgent(value string) {
	v.do(func() error {
		err := v.native.SetWebViewUserAgent(v.id, value)
		if err == nil {
			v.userAgent = value
		}
		return err
	})
}
func (v *webView) UserAgent() string { return v.userAgent }
func (v *webView) OpenDevTools() {
	v.do(func() error {
		err := v.native.WebViewOpenDevTools(v.id)
		if err == nil {
			v.devtools = true
		}
		return err
	})
}
func (v *webView) IsDevToolsOpened() bool { return v.devtools }
func (v *webView) Print()                 { v.do(func() error { return v.native.WebViewPrint(v.id) }) }
func (v *webView) CapturePage(done func([]byte, error)) {
	if done == nil {
		return
	}
	if v.closed {
		done(nil, host.ErrClosed)
		return
	}
	b, e := v.native.WebViewCaptureScreenshot(v.id)
	done(b, e)
}
func (v *webView) PrintToPDF(o backend.PDFOptions, done func([]byte, error)) {
	if done == nil {
		return
	}
	if v.closed {
		done(nil, host.ErrClosed)
		return
	}
	f, err := os.CreateTemp("", "mygo-page-*.pdf")
	if err != nil {
		done(nil, err)
		return
	}
	path := f.Name()
	_ = f.Close()
	defer os.Remove(path)
	width, height := o.PageWidth, o.PageHeight
	if width <= 0 {
		width = 8.5
	}
	if height <= 0 {
		height = 11
	}
	if o.Landscape {
		width, height = height, width
	}
	options := services.WebViewPDFOptions{Width: width, Height: height, MarginTop: o.MarginTop, MarginRight: o.MarginRight, MarginBottom: o.MarginBottom, MarginLeft: o.MarginLeft, Background: o.Background}
	if err = v.native.WebViewCreatePDF(v.id, path, options); err != nil {
		done(nil, err)
		return
	}
	data, err := os.ReadFile(path)
	if err == nil && !strings.HasPrefix(string(data), "%PDF-") {
		err = fmt.Errorf("mygo: PDF not ready or invalid")
	}
	done(data, err)
}
func (v *webView) Focus() { v.Eval("window.focus()") }
func (v *webView) TabInto(back bool) {
	script := "document.querySelector('a,button,input,select,textarea,[tabindex]')?.focus()"
	if back {
		script = "Array.from(document.querySelectorAll('a,button,input,select,textarea,[tabindex]')).pop()?.focus()"
	}
	v.Eval(script)
}
func (v *webView) SetBackgroundColor(c backend.Color) {
	v.do(func() error { return v.native.SetWebViewBackgroundColor(v.id, webColor(c)) })
}
func (v *webView) Close() {
	if v.closed {
		return
	}
	v.closed = true
	v.native.WatchWebView(v.id, services.WebViewCallbacks{})
	v.w.a.serviceError = v.native.RemoveWebView(v.id)
	delete(v.w.webViews, v.id)
}

// The generic framework protocol API uses an asynchronous responder. Pump only
// posted UI work while awaiting it; no rendering lease is held here.
type schemeResponse struct {
	response services.WebViewProtocolResponse
	done     bool
	err      error
}

func (r *schemeResponse) Respond(status int, h map[string][]string) {
	r.response.Status = status
	for k, v := range h {
		if strings.EqualFold(k, "Content-Type") && len(v) > 0 {
			r.response.MIMEType = v[0]
		}
	}
}
func (r *schemeResponse) Write(b []byte) {
	if !r.done {
		if len(b) > 64<<20-len(r.response.Body) {
			r.Fail(fmt.Errorf("mygo: scheme response too large"))
			return
		}
		r.response.Body = append(r.response.Body, b...)
	}
}
func (r *schemeResponse) Finish()        { r.done = true }
func (r *schemeResponse) Fail(err error) { r.err = err; r.done = true }
func (v *webView) serve(req services.WebViewProtocolRequest) (services.WebViewProtocolResponse, error) {
	if v.closed || v.handler == nil {
		return services.WebViewProtocolResponse{}, host.ErrClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r := &schemeResponse{response: services.WebViewProtocolResponse{Status: 200}}
	stop := context.AfterFunc(ctx, func() {
		_ = v.w.a.session.Post(func() {
			if !r.done {
				r.Fail(ctx.Err())
			}
		})
	})
	defer stop()
	v.handler.SchemeRequest(&backend.SchemeRequest{Context: ctx, URL: req.URL, Method: req.Method, Responder: r})
	for !r.done {
		if err := v.w.a.session.StepPosted(); err != nil {
			return services.WebViewProtocolResponse{}, err
		}
		if v.closed {
			return services.WebViewProtocolResponse{}, host.ErrClosed
		}
	}
	return r.response, r.err
}

func (c appController) webStore(store backend.DataStore) (services.WebView, string, error) {
	if store != nil {
		return nil, "", backend.ErrUnsupported
	}
	for _, w := range c.a.windows {
		if w.closed {
			continue
		}
		for id, v := range w.webViews {
			if !v.closed {
				return v.native, id, nil
			}
		}
	}
	return nil, "", fmt.Errorf("%w: no active webview", backend.ErrUnsupported)
}
func (c appController) ClearBrowsingData(store backend.DataStore, kinds backend.SiteData, done func(error)) {
	if kinds == 0 {
		if done != nil {
			done(nil)
		}
		return
	}
	n, id, err := c.webStore(store)
	if err == nil {
		switch {
		case kinds.All():
			err = n.ClearWebViewBrowsingData(id)
		case kinds == backend.SiteDataCookies:
			err = n.ClearWebViewCookies(id)
		default:
			err = fmt.Errorf("%w: ArkWeb does not expose selective storage/cache deletion", backend.ErrUnsupported)
		}
	}
	if done != nil {
		done(err)
	}
}
func (c appController) ListCookies(store backend.DataStore, u string, done func([]backend.Cookie, error)) {
	if done == nil {
		return
	}
	n, id, err := c.webStore(store)
	var result []backend.Cookie
	if err == nil {
		var values []services.WebViewCookie
		values, err = n.WebViewCookies(id, u)
		for _, v := range values {
			result = append(result, backend.Cookie{Name: v.Name, Value: v.Value, Domain: v.Domain, Path: v.Path, Secure: v.Secure, HTTPOnly: v.HTTPOnly, SameSite: v.SameSite, Expires: v.Expires})
		}
	}
	done(result, err)
}
func cookieURL(domain, path string, secure bool) string {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	u := url.URL{Scheme: scheme, Host: strings.TrimPrefix(domain, "."), Path: path}
	return u.String()
}
func (c appController) SetCookie(store backend.DataStore, cookie backend.Cookie, done func(error)) {
	n, id, err := c.webStore(store)
	if err == nil {
		age := 0
		if !cookie.Expires.IsZero() {
			age = max(-1, int(math.Ceil(time.Until(cookie.Expires).Seconds())))
			if age == 0 {
				age = -1
			}
		}
		err = n.SetWebViewCookie(id, cookieURL(cookie.Domain, cookie.Path, cookie.Secure), services.WebViewCookie{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly, SameSite: cookie.SameSite, MaxAge: age})
	}
	if done != nil {
		done(err)
	}
}
func (c appController) DeleteCookie(store backend.DataStore, key backend.CookieKey, done func(error)) {
	n, id, err := c.webStore(store)
	if err == nil {
		err = n.DeleteWebViewCookie(id, cookieURL(key.Domain, key.Path, true), services.WebViewCookie{Name: key.Name, Domain: key.Domain, Path: key.Path})
	}
	if done != nil {
		done(err)
	}
}

var _ backend.WebView = (*webView)(nil)
