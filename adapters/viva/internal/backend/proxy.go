package viva

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app/proxy"
	"net/url"
)

func (a *Adapter) InstallSystemProxy() {
	if native, ok := a.session.Platform().(services.NetworkProxy); ok {
		a.proxyRelease = proxy.UseResolver(func(target *url.URL) (*url.URL, error) {
			result, err := services.SystemProxyForURL(native, target)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", proxy.ErrUnavailable, err)
			}
			return result, nil
		})
	}
}
