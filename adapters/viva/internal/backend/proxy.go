package viva

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app/proxy"
	"net/http"
	"net/url"
)

func (a *Adapter) InstallSystemProxy() {
	if native, ok := a.session.Platform().(services.NetworkProxy); ok {
		releaseResolver := proxy.UseResolver(func(target *url.URL) (*url.URL, error) {
			result, err := services.SystemProxyForURL(native, target)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", proxy.ErrUnavailable, err)
			}
			return result, nil
		})
		releaseTransport := proxy.UseTransport(func(base *http.Transport) http.RoundTripper {
			return services.ProxyTransport(base, native)
		})
		a.proxyRelease = func() { releaseTransport(); releaseResolver() }

	}
}
