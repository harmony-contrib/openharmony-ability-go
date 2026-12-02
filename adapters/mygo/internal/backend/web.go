//go:build mygo_host && !js

package mygo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	backend "github.com/egoist/mygo/host"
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
	incognito, embedded       bool
	messageBound              bool
	audible, audioMuted       bool
	url, title, userAgent     string
	unaskedURL, reloadURL     string
	htmlURL                   string
	initialBlank, htmlLoading bool
	droppedFiles              []string
	frame                     backend.RectF
	placed                    bool
}

type webDataStore struct {
	controller *appController
	ephemeral  bool
	closed     bool
}

func (s *webDataStore) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	if s.ephemeral && s.controller != nil && s.controller.a != nil {
		a := s.controller.a
		if a.ephemeralStore == s {
			a.ephemeralStore = nil
			if store, ok := a.session.Platform().(services.EphemeralWebStore); ok {
				if cookies := store.EphemeralCookieStore(); cookies != nil {
					_ = cookies.ClearCookies()
				}
				_ = store.ClearEphemeralWebStorage()
			}
		}
	}
}

func (a *Adapter) WebViewAvailable() bool {
	_, ok := a.session.Platform().(services.WebView)
	return ok
}
func (w *window) NewWebView(o *backend.WindowOptions, h backend.WindowHandler) (backend.WebView, error) {
	return w.createWebView(o, h, true)
}
func (w *window) createWebView(o *backend.WindowOptions, h backend.WindowHandler, embedded bool) (*webView, error) {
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
	incognito := false
	if o.DataStore != nil {
		ds, ok := o.DataStore.(*webDataStore)
		if !ok || ds.closed || ds != w.a.ephemeralStore || !ds.ephemeral {
			return nil, fmt.Errorf("%w: isolated webview data store is unavailable or closed", backend.ErrUnsupported)
		}
		incognito = true
	}
	w.a.nextView++
	v := &webView{
		w:            w,
		native:       n,
		id:           "mygo-web-" + strconv.FormatUint(w.a.nextView, 10),
		handler:      h,
		userAgent:    strings.TrimSpace(o.UserAgent + " " + o.UserAgentSuffix),
		devtools:     o.DevTools,
		incognito:    incognito,
		embedded:     embedded,
		initialBlank: true,
	}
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
	if err := n.CreateWebView(services.WebViewSpec{
		InitializationScripts: scripts,
		ID:                    v.id,
		WindowID:              w.hostWindowID(),
		Bounds:                services.Bounds{Width: max(1, o.Width), Height: max(1, o.Height)},
		URL:                   "about:blank",
		UserAgent:             v.userAgent,
		BackgroundColor:       color,
		JavaScriptEnabled:     true,
		DOMStorage:            true,
		DevTools:              o.DevTools,
		Incognito:             incognito,
		Embedded:              embedded,
		Underlay:              embedded,
	}); err != nil {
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
		PointerDown: func(event services.WebViewPointer) {
			_ = w.a.session.Post(func() {
				if v.closed || w.closed || w.a.closed || !v.placed || v == w.page || w.handler == nil {
					return
				}
				if math.IsNaN(event.X) || math.IsInf(event.X, 0) || math.IsNaN(event.Y) || math.IsInf(event.Y, 0) || event.Button < 0 || event.Button > 4 || event.Modifiers > 7 {
					return
				}
				w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.WebViewPress, WebView: v,
					X: v.frame.X + event.X, Y: v.frame.Y + event.Y, Button: event.Button, Mods: backend.Modifiers(event.Modifiers)})
			})
		},
		PageBegin: func(u string) {
			dispatch(func() {
				if v.initialBlank && u == "about:blank" {
					return
				}
				if v.htmlLoading && strings.HasPrefix(u, "data:text/html") {
					u = v.htmlURL
				}
				v.url = u
				v.loading = true
				h.NavigationStarted(u)
			})
		},
		PageEnd: func(u string) {
			dispatch(func() {
				if v.initialBlank && u == "about:blank" {
					v.initialBlank = false
					return
				}
				if v.htmlLoading && strings.HasPrefix(u, "data:text/html") {
					v.htmlLoading = false
					u = v.htmlURL
				}
				v.url = u
				v.loading = false
				h.NavigationCommitted(u)
				h.LoadFinished()
			})
		},
		TitleChange: func(title string) { dispatch(func() { v.title = title; h.TitleChanged(title) }) },
		LoadError: func(u string, code int, description string) {
			dispatch(func() { v.loading = false; h.LoadFailed(u, code, description) })
		},
		WillNavigate: func(u string) bool {
			if v.closed || w.closed || w.a.closed || h == nil {
				return true
			}
			unasked := v.unaskedURL != "" && u == v.unaskedURL
			if unasked {
				v.unaskedURL = ""
			}
			reload := v.reloadURL != "" && u == v.reloadURL
			if reload {
				v.reloadURL = ""
				unasked = true
			}
			return h.WillNavigate(backend.Navigation{URL: u, IsMainFrame: true, UserInitiated: !unasked, Unasked: unasked, Reload: reload})
		},
		NewWindowFull: func(targetURL string, _, isUserTrigger bool) {
			dispatch(func() {
				win := h.NewWindow(backend.NewWindowRequest{URL: targetURL, UserInitiated: isUserTrigger})
				if win != nil && targetURL != "" {
					win.LoadURL(targetURL)
				}
			})
		},
		DownloadStartFull: func(u, _, suggestedName, downloadID string) bool {
			dispatch(func() {
				path := h.DownloadStarted(u, suggestedName)
				if controls, ok := v.native.(services.WebViewControls); ok {
					_ = controls.WebViewResolveDownload(v.id, downloadID, path != "", path)
				}
			})
			return true
		},
		DownloadEnd: func(u, path string, success bool) {
			dispatch(func() {
				var dlErr error
				if !success {
					dlErr = fmt.Errorf("mygo: download failed")
				}
				h.DownloadFinished(u, path, dlErr)
			})
		},
		AudioState: func(playing bool) {
			dispatch(func() {
				if v.audible != playing {
					v.audible = playing
					h.AudibleChanged(playing)
				}
			})
		},
		WindowExit: func() { dispatch(func() { h.ClosedByPage() }) },
		RenderExited: func(reason string, code int) {
			dispatch(func() {
				msg := reason
				if msg == "" {
					msg = fmt.Sprintf("code %d", code)
				}
				h.RenderProcessGone(msg)
			})
		},
		Drop: func(_ float64, _ float64, paths []string) {
			dispatch(func() {
				if len(paths) > 0 {
					v.droppedFiles = slices.Clone(paths)
				}
			})
		},
		PermissionRequest: func(requestID, origin string, resources []string) {
			dispatch(func() {
				allow := h.PermissionRequested(webviewPermissionKinds(resources), origin)
				if controls, ok := v.native.(services.WebViewControls); ok {
					_ = controls.WebViewResolvePermission(v.id, requestID, allow, resources)
				}
			})
		},
		HTTPAuthRequest: func(requestID, hostPort, realm string) {
			dispatch(func() {
				authHost, port := hostPort, 0
				if hName, pStr, splitErr := net.SplitHostPort(hostPort); splitErr == nil {
					authHost = hName
					if n, convErr := strconv.Atoi(pStr); convErr == nil {
						port = n
					}
				}
				resp := h.AuthRequested(backend.AuthRequest{Host: authHost, Port: port, Realm: realm, Scheme: "basic"})
				action := "cancel"
				if !resp.Default && (resp.Username != "" || resp.Password != "") {
					action = "confirm"
				}
				if controls, ok := v.native.(services.WebViewControls); ok {
					_ = controls.WebViewResolveHTTPAuth(v.id, requestID, action, resp.Username, resp.Password)
				}
			})
		},
		SSLError: func(ev services.WebViewSSLError) {
			dispatch(func() {
				allow := false
				if h.HandlesCertificateErrors() {
					certHost := ""
					if parsed, parseErr := url.Parse(ev.URL); parseErr == nil {
						certHost = parsed.Hostname()
					}
					allow = h.CertificateError(backend.CertificateError{URL: ev.URL, Host: certHost, Error: ev.ErrorName, Certificate: ev.CertDER})
				}
				if controls, ok := v.native.(services.WebViewControls); ok {
					_ = controls.WebViewResolveSSLError(v.id, ev.RequestID, allow)
				}
			})
		},
		KeyEvent: func(ev services.WebViewKeyEvent) {
			dispatch(func() {
				if v == w.page || w.handler == nil {
					return
				}
				var mods backend.Modifiers
				if ev.Shift {
					mods |= backend.ModShift
				}
				if ev.Ctrl {
					mods |= backend.ModCtrl
				}
				if ev.Alt {
					mods |= backend.ModAlt
				}
				if ev.Meta {
					mods |= backend.ModSuper
				}
				if ev.Kind == "tab-out" {
					if sf, ok := w.a.session.Platform().(services.SurfaceFocus); ok {
						_ = sf.FocusSurface(w.id)
					}
					w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.WebViewTabOut, WebView: v, Mods: mods & backend.ModShift})
					return
				}
				if ev.Kind == "key" {
					if k := domKeyToBackend(ev.Key, ev.Code); k != backend.KeyUnknown {
						w.handler.SurfaceEvent(backend.SurfaceEvent{
							Kind:    backend.WebViewKey,
							WebView: v,
							Key:     k,
							Code:    backend.KeyCodeForDOM(ev.Code),
							Mods:    mods,
							Repeat:  ev.Repeat,
						})
					}
				}
			})
		},
	})
	if pointer, ok := n.(services.WebViewPointerInput); ok {
		if err := pointer.SetWebViewPointerEvents(v.id, true); err != nil {
			v.Close()
			return nil, err
		}
	}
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
			v.frame = p.Frame
		}
		seen[v.id] = true
		if err := v.native.SetWebViewVisible(v.id, visible); err != nil {
			w.a.serviceError = err
		} else {
			v.placed = visible
		}
	}
	for id, v := range w.webViews {
		if v != w.page && !seen[id] {
			if err := v.native.SetWebViewVisible(id, false); err != nil {
				w.a.serviceError = err
			} else {
				v.placed = false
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
func (v *webView) LoadURL(u string) {
	v.initialBlank = false
	v.htmlLoading = false
	v.unaskedURL = u
	v.do(func() error { return v.native.WebViewLoadURL(v.id, u) })
}
func (v *webView) LoadHTML(content, base string) {
	v.htmlLoading = true
	if base != "" {
		v.htmlURL = base
		v.unaskedURL = base
		content = "<base href=\"" + html.EscapeString(base) + "\">" + content
	} else {
		v.htmlURL = "about:blank"
	}
	v.do(func() error { return v.native.WebViewLoadHTML(v.id, content) })
}
func (v *webView) LoadFile(path, _ string) {
	u := url.URL{Scheme: "file", Path: path}
	v.LoadURL(u.String())
}
func (v *webView) Reload(ignoreCache bool) {
	v.reloadURL = v.url
	if ignoreCache {
		if controls, ok := v.native.(services.WebViewControls); ok {
			v.do(func() error { return controls.WebViewReloadIgnoreCache(v.id) })
			return
		}
	}
	v.do(func() error { return v.native.WebViewReload(v.id) })
}
func (v *webView) Eval(script string) {
	v.do(func() error { _, err := v.native.WebViewEvaluateScript(v.id, script); return err })
}
func (v *webView) CallAsyncFunction(body string, done func(string, error)) {
	if done == nil {
		return
	}
	if v.closed {
		done("", host.ErrClosed)
		return
	}
	if controls, ok := v.native.(services.WebViewControls); ok {
		value, err := controls.WebViewEvaluateAsyncScript(v.id, body)
		done(value, err)
		return
	}
	value, err := v.native.WebViewEvaluateScript(v.id, body)
	done(value, err)
}
func (v *webView) IsAudible() bool { return v.audible }
func (v *webView) SetAudioMuted(muted bool) {
	v.audioMuted = muted
	if controls, ok := v.native.(services.WebViewControls); ok {
		v.do(func() error { return controls.SetWebViewAudioMuted(v.id, muted) })
	} else {
		v.w.a.serviceError = backend.ErrUnsupported
	}
}
func (v *webView) IsAudioMuted() bool { return v.audioMuted }
func (v *webView) SessionState() []byte {
	if v.closed {
		return nil
	}
	controls, ok := v.native.(services.WebViewControls)
	if !ok {
		return nil
	}
	state, err := controls.WebViewSerializeState(v.id)
	if err != nil {
		v.w.a.serviceError = err
		return nil
	}
	return state
}
func (v *webView) RestoreSessionState(state []byte) bool {
	if v.closed || len(state) == 0 {
		return false
	}
	controls, ok := v.native.(services.WebViewControls)
	if !ok {
		return false
	}
	restored, err := controls.WebViewRestoreState(v.id, state)
	if err != nil {
		v.w.a.serviceError = err
		return false
	}
	return restored
}
func (v *webView) DroppedFiles() []string {
	files := v.droppedFiles
	v.droppedFiles = nil
	return files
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
func (v *webView) Print() {
	v.do(func() error {
		f, err := os.CreateTemp("", "mygo-print-*.pdf")
		if err != nil {
			return err
		}
		path := f.Name()
		_ = f.Close()
		options := services.WebViewPDFOptions{Width: 8.5, Height: 11, Background: true}
		if err := v.native.WebViewCreatePDF(v.id, path, options); err != nil {
			_ = os.Remove(path)
			return err
		}
		if err := v.native.WebViewPrint(v.id, path); err != nil {
			_ = os.Remove(path)
			return err
		}
		// On success, WebviewPlugin.printPdf owns deleting path after spooling.
		return nil
	})
}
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
func (v *webView) Focus() {
	v.do(func() error {
		if native, ok := v.native.(services.WebViewFocus); ok {
			return native.FocusWebView(v.id)
		}
		return host.ErrUnsupported
	})
}
func (v *webView) TabInto(back bool) {
	v.Focus()
	v.Eval(services.WebViewTabIntoScript(back))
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
	stream    services.WebViewProtocolStream
	responded bool
	response  services.WebViewProtocolResponse
	done      bool
	err       error
}

func (r *schemeResponse) Respond(status int, h map[string][]string) {
	if r.done || r.responded {
		return
	}
	r.responded = true
	r.response.Status = status
	r.response.Header = make(map[string][]string, len(h))
	for k, values := range h {
		r.response.Header[k] = append([]string(nil), values...)
	}
	for k, values := range h {
		if strings.EqualFold(k, "Content-Type") && len(values) > 0 {
			r.response.MIMEType = values[0]
		}
	}
	if r.stream != nil {
		if err := r.stream.Respond(status, h); err != nil {
			r.Fail(err)
		}
	}
}
func (r *schemeResponse) Write(b []byte) {
	if r.done {
		return
	}
	if !r.responded {
		r.Respond(200, nil)
	}
	if r.done {
		return
	}
	if r.stream != nil {
		if err := r.stream.Write(b); err != nil {
			r.Fail(err)
		}
		return
	}
	if len(b) > 64<<20-len(r.response.Body) {
		r.Fail(fmt.Errorf("mygo: scheme response too large"))
		return
	}
	r.response.Body = append(r.response.Body, b...)
}
func (r *schemeResponse) Finish() {
	if r.done {
		return
	}
	if !r.responded {
		r.Respond(200, nil)
	}
	if r.done {
		return
	}
	r.done = true
	if r.stream != nil {
		r.err = r.stream.Finish()
	}
}
func (r *schemeResponse) Fail(err error) {
	if r.done {
		return
	}
	r.err, r.done = err, true
	if r.stream != nil {
		_ = r.stream.Fail()
	}
}
func (v *webView) serve(req services.WebViewProtocolRequest) (services.WebViewProtocolResponse, error) {
	if v.closed || v.handler == nil {
		return services.WebViewProtocolResponse{}, host.ErrClosed
	}
	parent := req.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	r := &schemeResponse{stream: req.Stream, response: services.WebViewProtocolResponse{Status: 200, Handled: req.Stream != nil}}
	stop := context.AfterFunc(ctx, func() {
		if req.Upload != nil {
			_ = req.Upload.Close()
		}
		_ = v.w.a.session.Post(func() {
			if !r.done {
				r.Fail(ctx.Err())
			}
		})
	})
	defer stop()
	var body io.ReadCloser = req.Upload
	if body != nil {
		defer body.Close()
	}
	if body == nil && len(req.Body) > 0 {
		body = io.NopCloser(bytes.NewReader(req.Body))
	}
	v.handler.SchemeRequest(&backend.SchemeRequest{Context: ctx, URL: req.URL, Method: req.Method, Header: req.Header, Body: body, Responder: r})
	for !r.done {
		if err := v.w.a.session.StepPosted(); err != nil {
			r.Fail(err)
			break
		}
		if v.closed {
			r.Fail(host.ErrClosed)
		}
	}
	return r.response, r.err
}

type controllerCookies struct {
	native services.WebView
	id     string
}

func (c controllerCookies) Cookies(target string) ([]services.WebViewCookie, error) {
	return c.native.WebViewCookies(c.id, target)
}
func (c controllerCookies) SetCookie(target string, cookie services.WebViewCookie) error {
	return c.native.SetWebViewCookie(c.id, target, cookie)
}
func (c controllerCookies) DeleteCookie(target string, cookie services.WebViewCookie) error {
	return c.native.DeleteWebViewCookie(c.id, target, cookie)
}
func (c controllerCookies) ClearCookies() error { return c.native.ClearWebViewCookies(c.id) }
func (c appController) NewDataStore(opts backend.DataStoreOptions) (backend.DataStore, error) {
	if !opts.Ephemeral {
		return nil, fmt.Errorf("%w: persistent isolated webview data stores", backend.ErrUnsupported)
	}
	eph, ok := c.a.session.Platform().(services.EphemeralWebStore)
	if !ok {
		return nil, backend.ErrUnsupported
	}
	if c.a.ephemeralStore != nil && !c.a.ephemeralStore.closed {
		return nil, fmt.Errorf("%w: only one active ephemeral webview data store is supported", backend.ErrUnsupported)
	}
	if cookies := eph.EphemeralCookieStore(); cookies != nil {
		_ = cookies.ClearCookies()
	}
	_ = eph.ClearEphemeralWebStorage()
	ds := &webDataStore{controller: &c, ephemeral: true}
	c.a.ephemeralStore = ds
	return ds, nil
}
func (c appController) webStore(store backend.DataStore) (services.CookieStore, error) {
	if store != nil {
		ds, ok := store.(*webDataStore)
		if !ok || ds.closed || ds != c.a.ephemeralStore || !ds.ephemeral {
			return nil, backend.ErrUnsupported
		}
		if eph, ok := c.a.session.Platform().(services.EphemeralWebStore); ok {
			if cookies := eph.EphemeralCookieStore(); cookies != nil {
				return cookies, nil
			}
		}
		return nil, backend.ErrUnsupported
	}
	if n, ok := c.a.session.Platform().(services.DefaultCookieStore); ok {
		return n.DefaultCookieStore(), nil
	}
	for _, w := range c.a.windows {
		if w.closed {
			continue
		}
		for id, v := range w.webViews {
			if !v.closed && !v.incognito {
				return controllerCookies{v.native, id}, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: no default cookie store or active webview", backend.ErrUnsupported)
}
func (c appController) ClearBrowsingData(store backend.DataStore, kinds backend.SiteData, done func(error)) {
	if kinds == 0 {
		if done != nil {
			done(nil)
		}
		return
	}
	var err error
	if store != nil {
		ds, ok := store.(*webDataStore)
		if !ok || ds.closed || ds != c.a.ephemeralStore || !ds.ephemeral {
			err = backend.ErrUnsupported
		} else if eph, ok := c.a.session.Platform().(services.EphemeralWebStore); !ok {
			err = backend.ErrUnsupported
		} else if !kinds.All() && kinds&^(backend.SiteDataCookies|backend.SiteDataLocalStorage|backend.SiteDataIndexedDB) != 0 {
			err = fmt.Errorf("%w: ephemeral store cannot selectively clear caches or service workers", backend.ErrUnsupported)
		} else if !kinds.All() && ((kinds&backend.SiteDataLocalStorage != 0) != (kinds&backend.SiteDataIndexedDB != 0)) {
			err = fmt.Errorf("%w: ArkWeb clears localStorage and IndexedDB together", backend.ErrUnsupported)
		} else {
			var errs []error
			if kinds&backend.SiteDataCookies != 0 || kinds.All() {
				if cookies := eph.EphemeralCookieStore(); cookies != nil {
					if e := cookies.ClearCookies(); e != nil {
						errs = append(errs, e)
					}
				}
			}
			if kinds&(backend.SiteDataLocalStorage|backend.SiteDataIndexedDB) != 0 || kinds.All() {
				if e := eph.ClearEphemeralWebStorage(); e != nil {
					errs = append(errs, e)
				}
			}
			err = errors.Join(errs...)
		}
	} else if kinds.All() || kinds&backend.SiteDataServiceWorkers != 0 {
		err = fmt.Errorf("%w: complete browsing-data deletion including service workers, CacheStorage and HSTS", backend.ErrUnsupported)
	} else if (kinds&backend.SiteDataLocalStorage != 0) != (kinds&backend.SiteDataIndexedDB != 0) {
		err = fmt.Errorf("%w: ArkWeb clears localStorage and IndexedDB together", backend.ErrUnsupported)
	} else {
		wd, hasWD := c.a.session.Platform().(services.DefaultWebData)
		var errs []error
		if kinds&backend.SiteDataCookies != 0 {
			n, storeErr := c.webStore(nil)
			if storeErr != nil {
				errs = append(errs, storeErr)
			} else if e := n.ClearCookies(); e != nil {
				errs = append(errs, e)
			}
		}
		if kinds&backend.SiteDataCaches != 0 {
			if !hasWD {
				errs = append(errs, backend.ErrUnsupported)
			} else if e := wd.ClearDefaultResourceCache(); e != nil {
				errs = append(errs, e)
			}
		}
		if kinds&(backend.SiteDataLocalStorage|backend.SiteDataIndexedDB) != 0 {
			if !hasWD {
				errs = append(errs, backend.ErrUnsupported)
			} else if e := wd.ClearDefaultWebStorage(); e != nil {
				errs = append(errs, e)
			}
		}
		err = errors.Join(errs...)
	}
	if done != nil {
		done(err)
	}
}
func (c appController) ClearCookies(store backend.DataStore, done func(error)) {
	n, err := c.webStore(store)
	if err == nil {
		err = n.ClearCookies()
	}
	if done != nil {
		done(err)
	}
}
func webviewPermissionKinds(resources []string) []string {
	var kinds []string
	add := func(k string) {
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	for _, r := range resources {
		switch r {
		case "TYPE_VIDEO_CAPTURE", "camera":
			add("camera")
		case "TYPE_AUDIO_CAPTURE", "microphone":
			add("microphone")
		case "geolocation":
			add("geolocation")
		case "notifications":
			add("notifications")
		default:
			if s := strings.ToLower(strings.TrimPrefix(r, "TYPE_")); s != "" {
				add(s)
			}
		}
	}
	return kinds
}
func domKeyToBackend(key, code string) backend.Key {
	switch key {
	case "Enter":
		return backend.KeyEnter
	case "Escape":
		return backend.KeyEscape
	case "Backspace":
		return backend.KeyBackspace
	case "Tab":
		return backend.KeyTab
	case " ", "Spacebar":
		return backend.KeySpace
	case "Delete":
		return backend.KeyDelete
	case "Insert":
		return backend.KeyInsert
	case "Home":
		return backend.KeyHome
	case "End":
		return backend.KeyEnd
	case "PageUp":
		return backend.KeyPageUp
	case "PageDown":
		return backend.KeyPageDown
	case "ArrowUp":
		return backend.KeyUp
	case "ArrowDown":
		return backend.KeyDown
	case "ArrowLeft":
		return backend.KeyLeft
	case "ArrowRight":
		return backend.KeyRight
	case "ContextMenu":
		return backend.KeyContextMenu
	case "BrowserBack":
		return backend.KeyBack
	case "BrowserForward":
		return backend.KeyForward
	case "F1":
		return backend.KeyF1
	case "F2":
		return backend.KeyF2
	case "F3":
		return backend.KeyF3
	case "F4":
		return backend.KeyF4
	case "F5":
		return backend.KeyF5
	case "F6":
		return backend.KeyF6
	case "F7":
		return backend.KeyF7
	case "F8":
		return backend.KeyF8
	case "F9":
		return backend.KeyF9
	case "F10":
		return backend.KeyF10
	case "F11":
		return backend.KeyF11
	case "F12":
		return backend.KeyF12
	}
	if len(code) == 4 && strings.HasPrefix(code, "Key") {
		c := code[3]
		if c >= 'A' && c <= 'Z' {
			return backend.KeyA + backend.Key(c-'A')
		}
	}
	if len(code) == 6 && strings.HasPrefix(code, "Digit") {
		c := code[5]
		if c >= '0' && c <= '9' {
			return backend.Key0 + backend.Key(c-'0')
		}
	}
	runes := []rune(key)
	if len(runes) == 1 {
		return backend.KeyForRune(runes[0])
	}
	return backend.KeyUnknown
}
func (c appController) ListCookies(store backend.DataStore, u string, done func([]backend.Cookie, error)) {
	if done == nil {
		return
	}
	n, err := c.webStore(store)
	var result []backend.Cookie
	if err == nil {
		var values []services.WebViewCookie
		values, err = n.Cookies(u)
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
	n, err := c.webStore(store)
	if err == nil {
		age := 0
		if !cookie.Expires.IsZero() {
			age = max(-1, int(math.Ceil(time.Until(cookie.Expires).Seconds())))
			if age == 0 {
				age = -1
			}
		}
		err = n.SetCookie(cookieURL(cookie.Domain, cookie.Path, cookie.Secure), services.WebViewCookie{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly, SameSite: cookie.SameSite, MaxAge: age})
	}
	if done != nil {
		done(err)
	}
}
func (c appController) DeleteCookie(store backend.DataStore, key backend.CookieKey, done func(error)) {
	n, err := c.webStore(store)
	if err == nil {
		err = n.DeleteCookie(cookieURL(key.Domain, key.Path, true), services.WebViewCookie{Name: key.Name, Domain: key.Domain, Path: key.Path})
	}
	if done != nil {
		done(err)
	}
}

var _ backend.WebView = (*webView)(nil)
