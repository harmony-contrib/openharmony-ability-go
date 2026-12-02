package viva

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) declareScheme(n services.WebView, name string) error {
	a = a.root()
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
func (v *webView) bridgeScript() (string, error) {
	guard := ""
	if v.config.BridgeMainFrameOnly {
		guard = "if(window!==top)return;"
	}
	post := "window.viva.postMessage=()=>{};"
	if v.config.OnMessage != nil {
		const scheme = "viva-message"
		if err := v.a.declareScheme(v.native, scheme); err != nil {
			return "", err
		}
		if err := v.native.BindWebViewProtocol(v.id, scheme, func(req services.WebViewProtocolRequest) (services.WebViewProtocolResponse, error) {
			u, err := url.Parse(req.URL)
			if err != nil {
				return services.WebViewProtocolResponse{}, err
			}
			if u.Host != v.id || len(req.URL) > 1<<20 {
				return services.WebViewProtocolResponse{}, fmt.Errorf("viva: invalid page message")
			}
			if !v.closed && !v.a.closed && v.config.OnMessage != nil {
				v.config.OnMessage(u.Query().Get("message"))
			}
			return services.WebViewProtocolResponse{Status: 204}, nil
		}); err != nil {
			return "", err
		}
		endpoint := strconv.Quote(scheme + "://" + v.id + "/?message=")
		// A promise chain preserves message order without a polling timer. Custom
		// protocol requests use the same serial executor as every other UI event.
		post = "let queue=Promise.resolve();window.viva.postMessage=(text)=>{queue=queue.then(()=>fetch(" + endpoint + "+encodeURIComponent(String(text)),{mode:'no-cors'})).catch(()=>{});};"
	}
	return "(()=>{" + guard + "window.viva=window.viva||{};if(!('onmessage' in window.viva))window.viva.onmessage=null;window.viva.deliver=(text)=>{if(typeof window.viva.onmessage==='function')window.viva.onmessage({data:text});};" + post + "})();", nil
}
