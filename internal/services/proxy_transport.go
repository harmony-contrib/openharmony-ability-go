package services

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

type proxyRouteKey struct{}
type proxyRoute struct{ endpoint *url.URL }
type proxyTransport struct {
	transport *http.Transport
	resolve   func(*http.Request) ([]*url.URL, error)
}

// ProxyTransport clones base and follows the host's ordered PAC policy. It tries
// the next endpoint only before a connection to the origin is handed to HTTP.
// HTTP errors, certificate errors, and failures after GotConn are never replayed.
// Environment settings and loopback retain precedence; DIRECT must be explicit.
func ProxyTransport(base *http.Transport, native NetworkProxy) http.RoundTripper {
	return newProxyTransport(base, func(r *http.Request) ([]*url.URL, error) {
		host := strings.ToLower(r.URL.Hostname())
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host).IsLoopback() {
			return []*url.URL{nil}, nil
		}
		for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
			if os.Getenv(name) != "" {
				p, err := http.ProxyFromEnvironment(r)
				return []*url.URL{p}, err
			}
		}
		return SystemProxyCandidates(native, r.URL)
	})
}
func newProxyTransport(base *http.Transport, resolve func(*http.Request) ([]*url.URL, error)) *proxyTransport {
	t := base.Clone()
	t.Proxy = func(r *http.Request) (*url.URL, error) {
		route, ok := r.Context().Value(proxyRouteKey{}).(proxyRoute)
		if !ok {
			return nil, errors.New("ability: missing proxy route")
		}
		return route.endpoint, nil
	}
	return &proxyTransport{transport: t, resolve: resolve}
}
func (t *proxyTransport) CloseIdleConnections() { t.transport.CloseIdleConnections() }

// Keep an unread body alive across failed dials. Transport cannot start HTTP
// writes before GotConn. Once it gets a connection, normal Close ownership is
// restored and this wrapper will never retry that request.
type proxyRequestBody struct {
	io.ReadCloser
	once sync.Once
}

func (b *proxyRequestBody) Close() (err error) {
	b.once.Do(func() { err = b.ReadCloser.Close() })
	return
}

type proxyAttemptBody struct {
	body      *proxyRequestBody
	connected *atomic.Bool
}

func (b proxyAttemptBody) Read(p []byte) (int, error) { return b.body.Read(p) }
func (b proxyAttemptBody) Close() error {
	if b.connected.Load() {
		return b.body.Close()
	}
	return nil
}
func (t *proxyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body *proxyRequestBody
	if r.Body != nil && r.Body != http.NoBody {
		body = &proxyRequestBody{ReadCloser: r.Body}
	}
	candidates, err := t.resolve(r)
	if err == nil && len(candidates) == 0 {
		err = errors.New("ability: empty proxy policy")
	}
	if err != nil {
		if body != nil {
			_ = body.Close()
		}
		return nil, err
	}
	for _, endpoint := range candidates {
		connected := new(atomic.Bool)
		ctx := context.WithValue(r.Context(), proxyRouteKey{}, proxyRoute{endpoint})
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }})
		attempt := r.Clone(ctx)
		if body != nil {
			attempt.Body = proxyAttemptBody{body, connected}
		}
		var response *http.Response
		response, err = t.transport.RoundTrip(attempt)
		if err == nil {
			return response, nil
		}
		if connected.Load() || r.Context().Err() != nil || !proxyDialFailure(err) {
			break
		}
	}
	if body != nil {
		_ = body.Close()
	}
	return nil, err
}

func proxyDialFailure(err error) bool {
	for err != nil {
		if op, ok := err.(*net.OpError); ok && op.Op == "dial" {
			return true
		}
		err = errors.Unwrap(err)
	}
	return false
}
