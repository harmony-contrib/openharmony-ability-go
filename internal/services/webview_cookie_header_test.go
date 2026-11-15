package services

import (
	"net/http"
	"testing"
	"time"
)

func TestWebViewCookieHeaderPersistence(t *testing.T) {
	expires := time.Date(2030, 2, 3, 4, 5, 6, 0, time.FixedZone("local", 8*3600))
	for _, age := range []int{0, 3600, -1} {
		header, err := WebViewCookieHeader(WebViewCookie{Name: "persistent", Value: "value", Domain: "example.test", Path: "/path", Secure: true, HTTPOnly: true, SameSite: "Strict", Expires: expires, MaxAge: age})
		if err != nil {
			t.Fatal(err)
		}
		got, err := http.ParseSetCookie(header)
		if err != nil || !got.Expires.Equal(expires) || got.MaxAge != age || got.SameSite != http.SameSiteStrictMode || !got.Secure || !got.HttpOnly || got.Path != "/path" {
			t.Fatalf("cookie lost attributes: %q, %+v, %v", header, got, err)
		}
	}
	header, err := WebViewCookieHeader(WebViewCookie{Name: "session", Value: "value"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := http.ParseSetCookie(header)
	if err != nil || !got.Expires.IsZero() || got.MaxAge != 0 {
		t.Fatalf("session became persistent: %q, %v", header, err)
	}
}
