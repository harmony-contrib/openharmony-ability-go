//go:build mygo_custom_backend && !js

package mygo

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
)

type recordingWebStream struct {
	status       int
	header       map[string][]string
	size         int
	done, failed bool
}

func (s *recordingWebStream) Respond(n int, h map[string][]string) error {
	s.status, s.header = n, h
	return nil
}
func (s *recordingWebStream) Write(b []byte) error { s.size += len(b); return nil }
func (s *recordingWebStream) Finish() error        { s.done = true; return nil }
func (s *recordingWebStream) Fail() error          { s.failed = true; return nil }
func TestProtocolUploadHeadersAndStreaming(t *testing.T) {
	a, p, _ := adapterServices()
	h := &windowEvents{}
	h.scheme = func(r *backend.SchemeRequest) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !reflect.DeepEqual(body, []byte{0, 255, 1}) || r.Method != "POST" || r.Header["X-Token"][0] != "token" {
			t.Fatal(r, body, err)
		}
		r.Responder.Respond(201, map[string][]string{"Set-Cookie": {"a=1", "b=2"}, "Access-Control-Allow-Origin": {"*"}})
		chunk := make([]byte, 65536)
		for i := 0; i < 1100; i++ {
			r.Responder.Write(chunk)
		}
		r.Responder.Finish()
	}
	value, err := a.NewWindow(&backend.WindowOptions{Schemes: []string{"app"}, Width: 100, Height: 50}, h)
	if err != nil {
		t.Fatal(err)
	}
	stream := &recordingWebStream{}
	result, err := p.Protocols[value.(*window).page.id+":app"](services.WebViewProtocolRequest{URL: "app://host/upload", Method: "POST", Header: map[string][]string{"X-Token": {"token"}}, Body: []byte{0, 255, 1}, Stream: stream})
	if err != nil || !result.Handled || len(result.Body) != 0 || stream.size != 1100*65536 || stream.status != 201 || !stream.done || len(stream.header["Set-Cookie"]) != 2 {
		t.Fatal(result, stream, err)
	}
}
func TestProtocolCancellationReachesResponder(t *testing.T) {
	a, p, _ := adapterServices()
	parent, cancel := context.WithCancel(context.Background())
	h := &windowEvents{scheme: func(r *backend.SchemeRequest) { cancel() }}
	value, err := a.NewWindow(&backend.WindowOptions{Schemes: []string{"app"}, Width: 100, Height: 50}, h)
	if err != nil {
		t.Fatal(err)
	}
	stream := &recordingWebStream{}
	result, err := p.Protocols[value.(*window).page.id+":app"](services.WebViewProtocolRequest{URL: "app://host", Method: "GET", Context: parent, Stream: stream})
	if !errors.Is(err, context.Canceled) || !result.Handled || !stream.failed {
		t.Fatal(result, stream, err)
	}
}
func TestExternalBinaryDragRetainsItems(t *testing.T) {
	a, w, _, h := capabilityWindow(t)
	format := transfer.Format("application/x-binary")
	w.SetDropFormats([]transfer.Format{format})
	var dropped transfer.Data
	h.onSurface = func(e backend.SurfaceEvent) bool {
		if e.Drag != nil {
			e.Drag.Operation = transfer.Copy
			e.Drag.Formats = []transfer.Format{format}
			if e.Kind == backend.DataDrop {
				dropped = e.Drag.Data
			}
		}
		return true
	}
	for _, kind := range []host.EventKind{host.DragEnter, host.DragDrop} {
		err := a.Event(a.session, host.Event{Kind: kind, WindowID: w.id, Drag: host.Drag{Entries: []host.DragEntry{{Type: string(format), Data: []byte{0, 255}, Item: 4}, {Type: string(format), Data: []byte{1, 0}, Item: 8}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	items := dropped.Items()
	if len(items) != 2 {
		t.Fatal(len(items))
	}
	first, _ := items[0].Read(format)
	second, _ := items[1].Read(format)
	if !reflect.DeepEqual(first, []byte{0, 255}) || !reflect.DeepEqual(second, []byte{1, 0}) {
		t.Fatal(first, second)
	}
}
func TestMenuIconAndSubtitle(t *testing.T) {
	png := pngIcon(t)
	native := menuItems(&backend.Menu{Items: []*backend.MenuItem{{ID: 1, Visible: true, Enabled: true, Label: "Title", Subtitle: "Detail", Icon: &backend.MenuIcon{PNG: png}}}})
	if len(native) != 1 || native[0].Title != "Title — Detail" || native[0].Icon == "" {
		t.Fatal(native)
	}
}

type defaultStorePlatform struct{ *testsupport.Platform }

func (p defaultStorePlatform) DefaultCookieStore() services.CookieStore {
	return controllerCookies{p.Platform, ""}
}
func TestDefaultCookiesWithoutAnyWebView(t *testing.T) {
	a, p, _ := adapterServices()
	a.session = host.New(defaultStorePlatform{p})
	p.Cookies = []services.WebViewCookie{{Name: "a", Value: "one", Domain: "example.test", Path: "/"}}
	calls := 0
	a.App().ListCookies(nil, "https://example.test/", func(cookies []backend.Cookie, err error) {
		calls++
		if err != nil || len(cookies) != 1 || cookies[0].Name != "a" {
			t.Fatal(cookies, err)
		}
	})
	a.App().SetCookie(nil, backend.Cookie{Name: "a", Value: "two", Domain: "example.test", Path: "/"}, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	a.App().DeleteCookie(nil, backend.CookieKey{Name: "a", Domain: "example.test", Path: "/"}, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	a.App().ClearBrowsingData(nil, backend.SiteDataCookies, func(err error) {
		calls++
		if err != nil {
			t.Fatal(err)
		}
	})
	if calls != 4 || len(a.windows) != 0 {
		t.Fatal(calls, len(a.windows))
	}
}

func TestCustomCursorRoutingCacheAndRestore(t *testing.T) {
	a, w, p, _ := capabilityWindow(t)
	w.id = 37
	w.SetCursor(backend.CursorAlias)
	drain(t, a)
	if len(p.CursorImages) != 1 || p.CursorImages[0].WindowID != 37 {
		t.Fatal(p.CursorImages)
	}
	alias := p.CursorImages[0]
	if len(alias.RGBA) != alias.Width*alias.Height*4 || alias.HotX <= 0 || alias.HotY <= 0 {
		t.Fatal(alias)
	}
	w.SetCursor(backend.CursorAlias)
	drain(t, a)
	if len(p.CursorImages) != 1 {
		t.Fatal("duplicate custom cursor")
	}
	w.SetCursor(backend.CursorContextMenu)
	drain(t, a)
	if len(p.CursorImages) != 2 || reflect.DeepEqual(alias.RGBA, p.CursorImages[1].RGBA) {
		t.Fatal("cursor styles indistinguishable")
	}
	before := len(p.Requests)
	w.SetCursor(backend.CursorDefault)
	drain(t, a)
	if len(p.Requests) != before+1 || p.Requests[before].Action != services.WindowCursor || p.Requests[before].A != 0 {
		t.Fatal(p.Requests)
	}
	w.SetCursor(backend.CursorNone)
	w.SetCursor(backend.CursorAlias)
	drain(t, a)
	if len(p.CursorImages) != 3 {
		t.Fatal("hidden cursor was not restored")
	}
	p.Err = errors.New("cursor failure")
	w.SetCursor(backend.CursorContextMenu)
	drain(t, a)
	p.Err = nil
	w.SetCursor(backend.CursorAlias)
	drain(t, a)
	if len(p.CursorImages) != 4 {
		t.Fatal("failed replacement retained stale custom cache", len(p.CursorImages))
	}
}

// Generates the body in bounded chunks; the protocol must not retain it whole.
type generatedUpload struct {
	left   int64
	closed bool
}

func (b *generatedUpload) Read(p []byte) (int, error) {
	if b.left == 0 {
		return 0, io.EOF
	}
	n := min(int64(len(p)), b.left)
	clear(p[:n])
	b.left -= n
	return int(n), nil
}
func (b *generatedUpload) Close() error { b.closed = true; return nil }
func TestProtocolPullUploadOverFormerLimit(t *testing.T) {
	a, p, _ := adapterServices()
	const size = 80<<20 + 7
	body := &generatedUpload{left: size}
	h := &windowEvents{scheme: func(r *backend.SchemeRequest) {
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil || n != size {
			t.Fatalf("read %d: %v", n, err)
		}
		r.Responder.Respond(204, nil)
		r.Responder.Finish()
	}}
	value, err := a.NewWindow(&backend.WindowOptions{Schemes: []string{"app"}, Width: 100, Height: 50}, h)
	if err != nil {
		t.Fatal(err)
	}
	stream := &recordingWebStream{}
	result, err := p.Protocols[value.(*window).page.id+":app"](services.WebViewProtocolRequest{URL: "app://host/upload", Method: "POST", Upload: body, Stream: stream})
	if err != nil || !result.Handled || !body.closed || !stream.done || stream.status != 204 {
		t.Fatal(result, stream, body.closed, err)
	}
}
