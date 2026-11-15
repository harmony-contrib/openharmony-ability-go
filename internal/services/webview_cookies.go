package services

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// WebViewCookieHeader preserves persistent-cookie attributes when handing a
// cookie to the native browser's Set-Cookie parser.
func WebViewCookieHeader(cookie WebViewCookie) (string, error) {
	c := http.Cookie{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Secure: cookie.Secure, HttpOnly: cookie.HTTPOnly, MaxAge: cookie.MaxAge, Expires: cookie.Expires}
	switch strings.ToLower(cookie.SameSite) {
	case "", "unspecified":
	case "strict":
		c.SameSite = http.SameSiteStrictMode
	case "lax":
		c.SameSite = http.SameSiteLaxMode
	case "none":
		c.SameSite = http.SameSiteNoneMode
	default:
		return "", fmt.Errorf("ability: invalid SameSite %q", cookie.SameSite)
	}
	if err := c.Valid(); err != nil {
		return "", err
	}
	return c.String(), nil
}

// FilterWebViewCookies follows cookie domain, path and secure URL matching.
// An empty target requests the complete native cookie store.
func FilterWebViewCookies(cookies []WebViewCookie, target string) ([]WebViewCookie, error) {
	if target == "" {
		return cookies, nil
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("ability: invalid cookie URL")
	}
	host := strings.ToLower(u.Hostname())
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	var result []WebViewCookie
	for _, c := range cookies {
		domain := strings.ToLower(c.Domain)
		match := host == domain
		if strings.HasPrefix(domain, ".") {
			match = host == domain[1:] || strings.HasSuffix(host, domain)
		}
		if !match || c.Secure && u.Scheme != "https" {
			continue
		}
		cookiePath := c.Path
		if cookiePath == "" {
			cookiePath = "/"
		}
		if path != cookiePath && !(strings.HasPrefix(path, cookiePath) && (strings.HasSuffix(cookiePath, "/") || len(path) > len(cookiePath) && path[len(cookiePath)] == '/')) {
			continue
		}
		result = append(result, c)
	}
	return result, nil
}
