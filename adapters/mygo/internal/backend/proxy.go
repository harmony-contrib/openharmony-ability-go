//go:build mygo_custom_backend && !js

package mygo

import (
	"net/url"

	"github.com/egoist/mygo/netproxy"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (a *Adapter) InstallSystemProxy() {
	if native, ok := a.session.Platform().(services.NetworkProxy); ok {
		a.proxyRelease = netproxy.UseResolver(func(target *url.URL) (*url.URL, error) {
			return services.SystemProxyForURL(native, target)
		})
	}
}
