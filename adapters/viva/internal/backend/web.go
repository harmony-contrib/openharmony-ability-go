package viva

import (
	"context"
	"encoding/json"
	"fmt"
	backend "github.com/vivaui/viva/host"
	"html"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type webView struct {
	a              *Adapter
	native         services.WebView
	id             string
	config         backend.WebViewConfig
	title          string
	loading        bool
	canGoBack      bool
	canGoFwd       bool
	processFailure backend.WebProcessFailure
	closed         bool
}

func (a *Adapter) bindWeb(h *backend.WebHost) {
	if h == nil {
		return
	}
	h.Open = a.openWebView
	if h.Ready != nil {
		_ = a.postWindow(func() {
			if !a.closed && a.config != nil && a.config.Web == h {
				h.Ready()
			}
		})
	}
}
func (a *Adapter) openWebView(c backend.WebViewConfig) (backend.WebView, error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	native, ok := a.session.Platform().(services.WebView)
	if !ok {
		return nil, app.ErrUnsupported
	}
	if err := a.declareScheme(native, "viva-message"); err != nil {
		return nil, vivaError(err)
	}
	if a.webViews[c.ID] != nil {
		return nil, fmt.Errorf("viva: duplicate webview ID %d", c.ID)
	}
	if a.id < 0 {
		return nil, host.ErrSurfaceLost
	}
	root := a.root()
	root.webID++
	v := &webView{a: a, native: native, id: "viva-" + strconv.FormatUint(root.webID, 10), config: c}
	opened := false
	defer func() {
		if !opened {
			v.closed = true
		}
	}()
	if c.Scheme != nil {
		scheme := *c.Scheme
		if scheme.ServeAsync == nil && scheme.Respond == nil && scheme.Serve == nil {
			return nil, fmt.Errorf("viva: missing scheme handler")
		}
		if err := a.declareScheme(native, scheme.Name); err != nil {
			return nil, vivaError(err)
		}
		if err := native.BindWebViewProtocol(v.id, scheme.Name, func(r services.WebViewProtocolRequest) (services.WebViewProtocolResponse, error) {
			if v.closed || a.closed {
				return services.WebViewProtocolResponse{}, host.ErrClosed
			}
			u, err := url.Parse(r.URL)
			if err != nil {
				return services.WebViewProtocolResponse{}, err
			}
			// Viva's custom-scheme contract passes the URL path without a leading slash
			// across all platforms (macOS, Linux, Windows).
			path := strings.TrimPrefix(u.Path, "/")
			switch {
			case scheme.ServeAsync != nil:
				if r.Stream != nil {
					var once sync.Once
					var stopCancel func() bool
					finish := func(resp backend.WebResponse) {
						once.Do(func() {
							if stopCancel != nil {
								stopCancel()
							}
							writeProtocolStream(r.Stream, toProtocolResponse(resp, true))
						})
					}
					if r.Context != nil {
						stopCancel = context.AfterFunc(r.Context, func() {
							once.Do(func() { _ = r.Stream.Fail() })
						})
					}
					scheme.ServeAsync(backend.WebRequest{Path: path}, finish)
					return services.WebViewProtocolResponse{Handled: true}, nil
				}
				ch := make(chan backend.WebResponse, 1)
				var once sync.Once
				respond := func(resp backend.WebResponse) {
					once.Do(func() { ch <- resp })
				}
				scheme.ServeAsync(backend.WebRequest{Path: path}, respond)
				if r.Context != nil {
					select {
					case resp := <-ch:
						return toProtocolResponse(resp, true), nil
					case <-r.Context.Done():
						return services.WebViewProtocolResponse{}, r.Context.Err()
					}
				}
				return toProtocolResponse(<-ch, true), nil
			case scheme.Respond != nil:
				resp, ok := scheme.Respond(backend.WebRequest{Path: path})
				return toProtocolResponse(resp, ok), nil
			default:
				mime, data, ok := scheme.Serve(path)
				return toProtocolResponse(backend.WebResponse{MIME: mime, Data: data}, ok), nil
			}
		}); err != nil {
			return nil, vivaError(err)
		}
	}
	script, err := v.bridgeScript()
	if err != nil {
		return nil, err
	}
	scripts := []string{script}
	content := c.HTML
	if content != "" && c.BaseURL != "" {
		content = "<base href=\"" + html.EscapeString(c.BaseURL) + "\">" + content
	}
	if err := native.CreateWebView(services.WebViewSpec{
		WindowID:              a.id,
		InitializationScripts: scripts,
		ID:                    v.id,
		Bounds:                services.Bounds{Width: 1, Height: 1},
		URL:                   c.URL,
		HTML:                  content,
		JavaScriptEnabled:     true,
		DOMStorage:            true,
		Incognito:             c.Ephemeral,
		Underlay:              true,
	}); err != nil {
		return nil, vivaError(err)
	}
	if a.webViews == nil {
		a.webViews = map[uint32]*webView{}
	}
	a.webViews[c.ID] = v
	notify := func(phase backend.WebLoadPhase, u string, code backend.WebLoadError, desc string) {
		_ = a.session.Post(func() {
			if v.closed || a.closed {
				return
			}
			if phase == backend.WebLoadStarted {
				v.processFailure = backend.WebProcessNoFailure
			}
			v.loading = phase != backend.WebLoadFinished
			if phase == backend.WebLoadFinished {
				if back, err := native.WebViewCanGoBack(v.id); err == nil {
					v.canGoBack = back
				}
				if fwd, err := native.WebViewCanGoForward(v.id); err == nil {
					v.canGoFwd = fwd
				}
			}
			if c.OnLoad != nil {
				c.OnLoad(backend.WebLoad{Phase: phase, URL: u, Title: v.title, Code: code, Description: desc})
			}
		})
	}
	callbacks := services.WebViewCallbacks{
		PageBegin: func(u string) { notify(backend.WebLoadStarted, u, backend.WebLoadNoError, "") },
		PageEnd: func(u string) {
			notify(backend.WebLoadCommitted, u, backend.WebLoadNoError, "")
			notify(backend.WebLoadFinished, u, backend.WebLoadNoError, "")
		},
		LoadError: func(u string, code int, desc string) {
			notify(backend.WebLoadFinished, u, mapWebLoadError(code, desc), desc)
		},
		TitleChange: func(title string) {
			_ = a.session.Post(func() {
				if !v.closed && !a.closed {
					v.title = title
				}
			})
		},
		RenderExited: func(reason string, code int) {
			failure := mapWebProcessFailure(reason)
			_ = a.session.Post(func() {
				if v.closed || a.closed {
					return
				}
				v.processFailure = failure
				v.loading = false
				if c.OnProcessFailed != nil {
					c.OnProcessFailed(failure)
				}
			})
		},
	}
	if c.Navigate != nil {
		callbacks.WillNavigate = func(targetURL string) bool {
			if v.closed || a.closed {
				return false
			}
			return c.Navigate(backend.WebNavigation{URL: targetURL, MainFrame: true})
		}
	}
	if c.NewWindow != nil {
		callbacks.NewWindowFull = func(targetURL string, _, _ bool) {
			_ = a.session.Post(func() {
				if v.closed || a.closed || targetURL == "" {
					return
				}
				if c.NewWindow(targetURL) {
					if sys, err := a.nativeSystem(); err == nil {
						if err := sys.OpenURL(targetURL); err != nil {
							a.serviceError = err
						}
					}
				}
			})
		}
	}
	if c.Download != nil {
		callbacks.DownloadStartFull = func(targetURL, _, _, _ string) bool {
			if v.closed || a.closed {
				return false
			}
			return c.Download(targetURL)
		}
	}
	native.WatchWebView(v.id, callbacks)
	if err := a.syncWebViews(); err != nil {
		v.Close()
		return nil, err
	}
	opened = true
	return v, nil
}
func (a *Adapter) syncWebViews() error {
	placed := map[uint32]backend.NativeView{}
	for _, p := range a.nativeViews {
		placed[p.ID] = p
	}
	// Plugin bounds are logical vp units, matching Viva's window coordinates.
	for id, v := range a.webViews {
		p, ok := placed[id]
		visible := ok && p.Bounds.Width > 0 && p.Bounds.Height > 0
		if visible {
			rect := func(r gfx.Rect) services.WebViewRect {
				return services.WebViewRect{X: float64(r.X), Y: float64(r.Y), Width: float64(r.Width), Height: float64(r.Height)}
			}
			covers := make([]services.WebViewRect, len(p.Covers))
			for i, c := range p.Covers {
				covers[i] = rect(c)
			}
			viewport, err := services.ComposeWebView(rect(p.Bounds), rect(p.Bounds), covers)
			if err == nil {
				err = v.native.SetWebViewViewport(v.id, viewport)
			}
			if err != nil {
				return vivaError(err)
			}
		}

		if err := v.native.SetWebViewVisible(v.id, visible); err != nil {
			return vivaError(err)
		}
	}
	return nil
}
func (v *webView) do(f func() error) {
	if !v.closed {
		v.a.serviceError = vivaError(f())
	}
}
func (v *webView) Load(u string) {
	v.processFailure = backend.WebProcessNoFailure
	v.do(func() error { return v.native.WebViewLoadURL(v.id, u) })
}
func (v *webView) LoadHTML(content, base string) {
	v.processFailure = backend.WebProcessNoFailure
	if base != "" {
		content = "<base href=\"" + html.EscapeString(base) + "\">" + content
	}
	v.do(func() error { return v.native.WebViewLoadHTML(v.id, content) })
}
func (v *webView) Reload() {
	v.processFailure = backend.WebProcessNoFailure
	v.do(func() error { return v.native.WebViewReload(v.id) })
}
func (v *webView) Eval(script string) {
	v.do(func() error { _, err := v.native.WebViewEvaluateScript(v.id, script); return err })
}
func (v *webView) Back()    { v.do(func() error { return v.native.WebViewGoBack(v.id) }) }
func (v *webView) Forward() { v.do(func() error { return v.native.WebViewGoForward(v.id) }) }
func (v *webView) Focus() {
	v.do(func() error {
		if native, ok := v.native.(services.WebViewFocus); ok {
			return native.FocusWebView(v.id)
		}
		return host.ErrUnsupported
	})
}
func (v *webView) PostMessage(text string) {
	b, _ := json.Marshal(text)
	v.Eval("window.viva && (window.viva.deliver ? window.viva.deliver(" + string(b) + ") : window.viva.onmessage && window.viva.onmessage({data:" + string(b) + "}))")
}
func (v *webView) Title() string {
	if v.closed {
		return ""
	}
	return v.title
}
func (v *webView) CanGoBack() bool {
	if v.closed {
		return false
	}
	if back, err := v.native.WebViewCanGoBack(v.id); err == nil {
		v.canGoBack = back
	}
	return v.canGoBack
}
func (v *webView) CanGoForward() bool {
	if v.closed {
		return false
	}
	if fwd, err := v.native.WebViewCanGoForward(v.id); err == nil {
		v.canGoFwd = fwd
	}
	return v.canGoFwd
}
func (v *webView) IsLoading() bool {
	if v.closed {
		return false
	}
	return v.loading
}
func (v *webView) ProcessFailure() backend.WebProcessFailure {
	return v.processFailure
}
func (v *webView) ShowDevTools() error {
	if v.closed {
		return host.ErrClosed
	}
	return vivaError(v.native.WebViewOpenDevTools(v.id))
}
func (v *webView) Close() {
	if v.closed {
		return
	}
	v.closed = true
	v.native.WatchWebView(v.id, services.WebViewCallbacks{})
	v.a.serviceError = v.native.RemoveWebView(v.id)
	delete(v.a.webViews, v.config.ID)
}

var (
	_ backend.WebView     = (*webView)(nil)
	_ backend.WebDevTools = (*webView)(nil)
)

func toProtocolResponse(resp backend.WebResponse, ok bool) services.WebViewProtocolResponse {
	status := resp.Status
	if status == 0 {
		if ok {
			status = 200
		} else {
			status = 404
		}
	}
	mime := resp.MIME
	if mime == "" {
		if status == 404 {
			mime = "text/plain"
		} else {
			mime = "application/octet-stream"
		}
	}
	var hdr map[string][]string
	if len(resp.Headers) > 0 {
		hdr = make(map[string][]string, len(resp.Headers))
		for k, v := range resp.Headers {
			hdr[k] = []string{v}
		}
	}
	body := resp.Data
	if status == 204 || status == 304 {
		body = nil
	}
	return services.WebViewProtocolResponse{Status: status, MIMEType: mime, Header: hdr, Body: body}
}

func writeProtocolStream(stream services.WebViewProtocolStream, resp services.WebViewProtocolResponse) {
	status := resp.Status
	if status < 200 || status > 599 {
		status = 500
	}
	hdr := make(map[string][]string, len(resp.Header)+1)
	hasContentType := false
	for name, values := range resp.Header {
		hdr[name] = values
		if strings.EqualFold(name, "Content-Type") {
			hasContentType = true
		}
	}
	if !hasContentType {
		mime := resp.MIMEType
		if mime == "" {
			mime = "application/octet-stream"
		}
		hdr["Content-Type"] = []string{mime}
	}
	err := stream.Respond(status, hdr)
	if err == nil {
		err = stream.Write(resp.Body)
	}
	if err == nil {
		_ = stream.Finish()
	} else {
		_ = stream.Fail()
	}
}

func mapWebLoadError(code int, desc string) backend.WebLoadError {
	lower := strings.ToLower(desc)
	switch {
	case code == -3 || strings.Contains(lower, "abort") || strings.Contains(lower, "cancel"):
		return backend.WebLoadCancelled
	case code == -7 || strings.Contains(lower, "timed_out") || strings.Contains(lower, "timeout"):
		return backend.WebLoadTimeout
	case code == -105 || strings.Contains(lower, "name_not_resolved") || strings.Contains(lower, "host"):
		return backend.WebLoadHostNotFound
	case code == -102 || code == -109 || strings.Contains(lower, "refused") || strings.Contains(lower, "unreachable"):
		return backend.WebLoadServerUnreachable
	case code == -106 || code == -100 || code == -101 || strings.Contains(lower, "disconnected") || strings.Contains(lower, "connection"):
		return backend.WebLoadConnectionLost
	case strings.Contains(lower, "cert") || strings.Contains(lower, "ssl") || strings.Contains(lower, "tls"):
		return backend.WebLoadBadCertificate
	case strings.Contains(lower, "redirect"):
		return backend.WebLoadRedirectFailed
	default:
		return backend.WebLoadUnknownError
	}
}

func mapWebProcessFailure(reason string) backend.WebProcessFailure {
	lower := strings.ToLower(reason)
	switch {
	case strings.Contains(lower, "crash") || strings.Contains(lower, "abnormal"):
		return backend.WebProcessCrashed
	case strings.Contains(lower, "kill") || strings.Contains(lower, "oom") || strings.Contains(lower, "memory") || strings.Contains(lower, "normal"):
		return backend.WebProcessKilled
	case strings.Contains(lower, "unresponsive") || strings.Contains(lower, "hung"):
		return backend.WebProcessUnresponsive
	case strings.Contains(lower, "launch") || strings.Contains(lower, "start"):
		return backend.WebProcessLaunchFailed
	default:
		return backend.WebProcessUnknown
	}
}

func copyNativeViews(views []backend.NativeView) []backend.NativeView {
	out := append([]backend.NativeView(nil), views...)
	for i := range out {
		out[i].Covers = append([]gfx.Rect(nil), out[i].Covers...)
	}
	return out
}
