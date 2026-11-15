package services

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type proxyTestBody struct {
	*bytes.Reader
	closed atomic.Int32
}

func (b *proxyTestBody) Close() error { b.closed.Add(1); return nil }
func proxyEndpoints(t *testing.T, pac string) []*url.URL {
	t.Helper()
	p, err := ParsePACCandidates(pac)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestPACCandidatesPreserveOrder(t *testing.T) {
	p := proxyEndpoints(t, "PROXY first:80; HTTPS second:443; SOCKS5 third:1080; DIRECT;")
	var got []string
	for _, endpoint := range p {
		if endpoint == nil {
			got = append(got, "DIRECT")
		} else {
			got = append(got, endpoint.String())
		}
	}
	if !reflect.DeepEqual(got, []string{"http://first:80", "https://second:443", "socks5://third:1080", "DIRECT"}) {
		t.Fatal(got)
	}
	for _, invalid := range []string{"", ";DIRECT", "PROXY p:80;;DIRECT", "PROXY p:80; UNKNOWN p:90; DIRECT"} {
		if _, err := ParsePACCandidates(invalid); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
func TestProxyFailoverRetainsUnreadPOSTBody(t *testing.T) {
	var dialed []string
	serverDone := make(chan error, 1)
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = func(_ context.Context, network, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if address == "unavailable:80" {
			return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("offline")}
		}
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			req, err := http.ReadRequest(bufio.NewReader(server))
			if err != nil {
				serverDone <- err
				return
			}
			data, err := io.ReadAll(req.Body)
			_ = req.Body.Close()
			if err != nil || string(data) != "one-shot body" || req.URL.String() != "http://origin.test/upload" {
				serverDone <- fmt.Errorf("request %v, body %q: %v", req.URL, data, err)
				return
			}
			_, err = io.WriteString(server, "HTTP/1.1 201 Created\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
			serverDone <- err
		}()
		return client, nil
	}
	endpoints := proxyEndpoints(t, "PROXY unavailable:80; PROXY backup:80; DIRECT")
	tr := newProxyTransport(base, func(*http.Request) ([]*url.URL, error) { return endpoints, nil })
	defer tr.CloseIdleConnections()
	body := &proxyTestBody{Reader: bytes.NewReader([]byte("one-shot body"))}
	req, _ := http.NewRequest("POST", "http://origin.test/upload", body)
	response, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || string(data) != "ok" || response.StatusCode != 201 {
		t.Fatal(response, err)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dialed, []string{"unavailable:80", "backup:80"}) || body.closed.Load() != 1 {
		t.Fatal(dialed, body.closed.Load())
	}
}
func TestProxyDoesNotReplayAfterConnection(t *testing.T) {
	for _, status := range []int{0, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var calls atomic.Int32
			base := http.DefaultTransport.(*http.Transport).Clone()
			base.DialContext = func(context.Context, string, string) (net.Conn, error) {
				calls.Add(1)
				client, server := net.Pipe()
				go func() {
					defer server.Close()
					req, err := http.ReadRequest(bufio.NewReader(server))
					if err != nil {
						return
					}
					_, _ = io.Copy(io.Discard, req.Body)
					_ = req.Body.Close()
					if status != 0 {
						_, _ = io.WriteString(server, "HTTP/1.1 503 Unavailable\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
					}
				}()
				return client, nil
			}
			endpoints := proxyEndpoints(t, "PROXY first:80; DIRECT")
			tr := newProxyTransport(base, func(*http.Request) ([]*url.URL, error) { return endpoints, nil })
			defer tr.CloseIdleConnections()
			req, _ := http.NewRequest("POST", "http://origin.test/upload", strings.NewReader("must not repeat"))
			res, err := tr.RoundTrip(req)
			if res != nil {
				_ = res.Body.Close()
			}
			if status == 0 && err == nil || status != 0 && (err != nil || res.StatusCode != 503) || calls.Load() != 1 {
				t.Fatal(res, err, calls.Load())
			}
		})
	}
}
func TestProxyCancellationStopsFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = func(context.Context, string, string) (net.Conn, error) {
		calls++
		cancel()
		return nil, &net.OpError{Op: "dial", Err: context.Canceled}
	}
	tr := newProxyTransport(base, func(*http.Request) ([]*url.URL, error) { return proxyEndpoints(t, "PROXY first:80; DIRECT"), nil })
	defer tr.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://origin.test/", nil)
	if _, err := tr.RoundTrip(req); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(err, calls)
	}
}
