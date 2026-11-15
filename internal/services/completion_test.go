package services

import (
	"errors"
	"net/url"
	"reflect"
	"testing"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type proxyPolicy struct {
	result string
	err    error
	target string
}

func (*proxyPolicy) SystemProxy() (ProxyConfig, error) {
	return ProxyConfig{PAC: "https://policy.test/pac"}, nil
}
func (p *proxyPolicy) ResolveSystemProxy(target string) (string, error) {
	p.target = target
	return p.result, p.err
}
func TestPACResolutionDoesNotBypassPolicy(t *testing.T) {
	target, _ := url.Parse("https://example.test/path?q=1")
	for _, tc := range []struct {
		pac, want string
		invalid   bool
	}{
		{"PROXY proxy.test:8080; DIRECT", "http://proxy.test:8080", false},
		{"HTTPS [::1]:443", "https://[::1]:443", false},
		{"SOCKS5 proxy.test:1080", "socks5://proxy.test:1080", false},
		{"DIRECT; PROXY backup:80", "", false},
		{"", "", true}, {"UNKNOWN proxy:80; DIRECT", "", true},
		{"PROXY user@proxy:80; DIRECT", "", true}, {"PROXY proxy:0", "", true},
	} {
		p := &proxyPolicy{result: tc.pac}
		got, err := SystemProxyForURL(p, target)
		if (err != nil) != tc.invalid {
			t.Fatalf("%q: %v", tc.pac, err)
		}
		value := ""
		if got != nil {
			value = got.String()
		}
		if value != tc.want || p.target != target.String() {
			t.Fatal(value, p.target)
		}
	}
	denied := errors.New("PAC unavailable")
	if _, err := SystemProxyForURL(&proxyPolicy{err: denied}, target); !errors.Is(err, denied) {
		t.Fatal(err)
	}
}

type badgeRecorder struct{ count uint32 }

func (b *badgeRecorder) SetBadge(n uint32) error { b.count = n; return nil }
func TestNumericBadgeAndClear(t *testing.T) {
	b := &badgeRecorder{}
	if err := SetBadgeLabel(b, "23"); err != nil || b.count != 23 {
		t.Fatal(err, b.count)
	}
	if err := SetBadgeLabel(b, "DEV"); !errors.Is(err, host.ErrUnsupported) || b.count != 23 {
		t.Fatal(err, b.count)
	}
	if err := SetBadgeLabel(b, ""); err != nil || b.count != 0 {
		t.Fatal(err, b.count)
	}
	if err := SetBadgeLabel(b, "2147483648"); err == nil {
		t.Fatal("overflow accepted")
	}
}
func TestStatusMenuGroupBoundaries(t *testing.T) {
	sep := MenuItem{Separator: true}
	groups := StatusMenuGroups([]MenuItem{sep, {Title: "a"}, sep, sep, {Title: "b"}, sep})
	if len(groups) != 2 || !reflect.DeepEqual(groups[0], []MenuItem{{Title: "a"}}) || groups[1][0].Title != "b" {
		t.Fatal(groups)
	}
}
