//go:build mygo_custom_backend && !js

package mygo

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/egoist/mygo/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) declareScheme(n services.WebView, name string) error {
	if a.declaredSchemes[name] {
		return nil
	}
	if err := n.DeclareWebViewScheme(name, services.WebSchemeStandard|services.WebSchemeSecure|services.WebSchemeCORSEnabled|services.WebSchemeFetchEnabled); err != nil {
		return err
	}
	if a.declaredSchemes == nil {
		a.declaredSchemes = map[string]bool{}
	}
	a.declaredSchemes[name] = true
	return nil
}
func (v *webView) scripts(scripts []backend.UserScript) ([]string, error) {
	const scheme = "mygo-message"
	if err := v.w.a.declareScheme(v.native, scheme); err != nil {
		return nil, err
	}
	if !v.messageBound {
		if err := v.native.BindWebViewProtocol(v.id, scheme, func(req services.WebViewProtocolRequest) (services.WebViewProtocolResponse, error) {
			u, err := url.Parse(req.URL)
			if err != nil {
				return services.WebViewProtocolResponse{}, err
			}
			if u.Host != v.id || len(req.URL) > 1<<20 {
				return services.WebViewProtocolResponse{}, fmt.Errorf("mygo: invalid page message")
			}
			if !v.closed && !v.w.closed && !v.w.a.closed && v.handler != nil {
				v.handler.Message(u.Query().Get("message"))
			}
			return services.WebViewProtocolResponse{Status: 204}, nil
		}); err != nil {
			return nil, err
		}
		v.messageBound = true
	}
	endpoint := strconv.Quote(scheme + "://" + v.id + "/?message=")
	out := []string{"(()=>{if(window!==top)return;let queue=Promise.resolve();window.webkit=window.webkit||{};window.webkit.messageHandlers=window.webkit.messageHandlers||{};window.webkit.messageHandlers.mygo={postMessage:(text)=>{queue=queue.then(()=>fetch(" + endpoint + "+encodeURIComponent(String(text)),{mode:'no-cors'})).catch(()=>{});}};})();"}
	for _, s := range scripts {
		source := s.Source
		if s.AtDocumentEnd {
			source = "document.addEventListener('DOMContentLoaded',()=>{\n" + source + "\n},{once:true});"
		}
		if !s.AllFrames {
			source = "if(window===top){\n" + source + "\n}"
		}
		out = append(out, source)
	}
	return out, nil
}
func (v *webView) SetUserScripts(scripts []backend.UserScript) {
	v.do(func() error {
		controls, ok := v.native.(services.WebViewControls)
		if !ok {
			return backend.ErrUnsupported
		}
		prepared, err := v.scripts(scripts)
		if err != nil {
			return err
		}
		return controls.UpdateWebViewDocumentOptions(v.id, nil, prepared)
	})
}
func (w *window) syncPage() {
	v := w.page
	if v == nil || v.closed {
		return
	}
	width, height, _ := w.Size()
	if width <= 0 || height <= 0 {
		width, height = float64(w.opts.Width), float64(w.opts.Height)
	}
	if err := v.native.SetWebViewBounds(v.id, services.Bounds{Width: max(1, int(width)), Height: max(1, int(height))}); err != nil {
		w.a.serviceError = err
		return
	}
	w.a.serviceError = v.native.SetWebViewVisible(v.id, w.visible && !w.closed)
}
