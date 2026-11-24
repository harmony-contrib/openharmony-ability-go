package viva

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strconv"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type webView struct {
	a         *Adapter
	native    services.WebView
	id        string
	config    app.BackendWebViewConfig
	title     string
	loading   bool
	canGoBack bool
	canGoFwd  bool
	closed    bool
}

func (a *Adapter) bindWeb(h *app.BackendWebHost) {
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
func (a *Adapter) openWebView(c app.BackendWebViewConfig) (app.BackendWebView, error) {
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
		if scheme.Serve == nil {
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
			mime, data, ok := scheme.Serve(u.Path)
			status := 200
			if !ok {
				status = 404
			}
			return services.WebViewProtocolResponse{Status: status, MIMEType: mime, Body: data}, nil
		}); err != nil {
			return nil, vivaError(err)
		}
	}
	var scripts []string
	if c.OnMessage != nil {
		script, err := v.messageScript()
		if err != nil {
			return nil, err
		}
		scripts = append(scripts, script)
	}
	content := c.HTML
	if content != "" && c.BaseURL != "" {
		content = "<base href=\"" + html.EscapeString(c.BaseURL) + "\">" + content
	}
	if err := native.CreateWebView(services.WebViewSpec{WindowID: a.id, InitializationScripts: scripts, ID: v.id, Bounds: services.Bounds{Width: 1, Height: 1}, URL: c.URL, HTML: content, JavaScriptEnabled: true, DOMStorage: true}); err != nil {
		return nil, vivaError(err)
	}
	if a.webViews == nil {
		a.webViews = map[uint32]*webView{}
	}
	a.webViews[c.ID] = v
	notify := func(phase app.BackendWebLoadPhase, u string) {
		_ = a.session.Post(func() {
			if v.closed || a.closed {
				return
			}
			v.loading = phase != app.BackendWebLoadFinished
			if phase == app.BackendWebLoadFinished {
				if back, err := native.WebViewCanGoBack(v.id); err == nil {
					v.canGoBack = back
				}
				if fwd, err := native.WebViewCanGoForward(v.id); err == nil {
					v.canGoFwd = fwd
				}
			}
			if c.OnLoad != nil {
				c.OnLoad(app.BackendWebLoad{Phase: phase, URL: u, Title: v.title})
			}
		})
	}
	native.WatchWebView(v.id, services.WebViewCallbacks{
		PageBegin: func(u string) { notify(app.BackendWebLoadStarted, u) },
		PageEnd:   func(u string) { notify(app.BackendWebLoadCommitted, u); notify(app.BackendWebLoadFinished, u) },
		TitleChange: func(title string) {
			_ = a.session.Post(func() {
				if !v.closed && !a.closed {
					v.title = title
				}
			})
		},
	})
	if err := a.syncWebViews(); err != nil {
		v.Close()
		return nil, err
	}
	opened = true
	return v, nil
}
func (a *Adapter) syncWebViews() error {
	placed := map[uint32]app.BackendNativeView{}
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
func (v *webView) Load(u string) { v.do(func() error { return v.native.WebViewLoadURL(v.id, u) }) }
func (v *webView) LoadHTML(content, base string) {
	if base != "" {
		content = "<base href=\"" + html.EscapeString(base) + "\">" + content
	}
	v.do(func() error { return v.native.WebViewLoadHTML(v.id, content) })
}
func (v *webView) Reload() { v.do(func() error { return v.native.WebViewReload(v.id) }) }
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
	v.Eval("window.viva && window.viva.onmessage && window.viva.onmessage(" + string(b) + ")")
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
func (v *webView) ProcessFailure() app.BackendWebProcessFailure {
	return app.BackendWebProcessNoFailure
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

var _ app.BackendWebView = (*webView)(nil)

func copyNativeViews(views []app.BackendNativeView) []app.BackendNativeView {
	out := append([]app.BackendNativeView(nil), views...)
	for i := range out {
		out[i].Covers = append([]gfx.Rect(nil), out[i].Covers...)
	}
	return out
}
