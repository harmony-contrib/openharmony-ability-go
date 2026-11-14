package services

import "testing"

func TestCookieURLBoundaries(t *testing.T) {
	cookies := []WebViewCookie{{Name: "domain", Domain: ".example.test", Path: "/foo", Secure: true}, {Name: "host", Domain: "example.test", Path: "/"}, {Name: "other", Domain: "evil.test", Path: "/"}}
	for _, tt := range []struct {
		url   string
		names string
	}{{"https://example.test/foo", "domain host"}, {"https://sub.example.test/foo/bar", "domain"}, {"https://example.test/foobar", "host"}, {"http://example.test/foo", "host"}, {"https://badexample.test/foo", ""}} {
		got, err := FilterWebViewCookies(cookies, tt.url)
		var names string
		for _, c := range got {
			if names != "" {
				names += " "
			}
			names += c.Name
		}
		if err != nil || names != tt.names {
			t.Fatal(tt, got, err)
		}
	}
}
