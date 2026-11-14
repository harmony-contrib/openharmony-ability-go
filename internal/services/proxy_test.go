package services

import (
	"errors"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"net/url"
	"testing"
)

func TestSystemProxyPolicy(t *testing.T) {
	p := ProxyConfig{Host: "::1", Port: 8080, Exclusions: []string{"*.internal", ".example.test", "10.0.0.0/8", "<local>"}}
	for _, tc := range []struct{ target, want string }{
		{"https://public.test", "http://[::1]:8080"},
		{"http://a.internal", ""}, {"https://example.test", ""},
		{"https://a.example.test", ""}, {"http://10.1.2.3", ""}, {"http://intranet", ""},
		{"https://notexample.test", "http://[::1]:8080"},
	} {
		u, _ := url.Parse(tc.target)
		got, err := p.ForURL(u)
		value := ""
		if got != nil {
			value = got.String()
		}
		if err != nil || value != tc.want {
			t.Fatalf("%s: %q, %v", tc.target, value, err)
		}
	}
	u, _ := url.Parse("https://public.test")
	p.PAC = "https://policy.test/proxy.pac"
	if _, err := p.ForURL(u); !errors.Is(err, host.ErrUnsupported) {
		t.Fatalf("PAC: %v", err)
	}
	if _, err := (ProxyConfig{Host: "proxy", Port: 0}).ForURL(u); err == nil {
		t.Fatal("invalid port accepted")
	}
	if _, err := (ProxyConfig{}).ForURL(nil); err == nil {
		t.Fatal("invalid target accepted")
	}
}
