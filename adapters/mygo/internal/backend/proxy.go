//go:build mygo_custom_backend && !js

package mygo

import (
	"net/http"
	"net/url"

	"github.com/egoist/mygo/netproxy"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) InstallSystemProxy() {
	if native, ok := a.session.Platform().(services.NetworkProxy); ok {
		releaseResolver := netproxy.UseResolver(func(target *url.URL) (*url.URL, error) {
			return services.SystemProxyForURL(native, target)
		})
		releaseTransport := netproxy.UseTransport(func(base *http.Transport) http.RoundTripper {
			return services.ProxyTransport(base, native)
		})
		a.proxyRelease = func() { releaseTransport(); releaseResolver() }

	}
}
