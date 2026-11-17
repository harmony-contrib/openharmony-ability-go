//go:build openharmony && cgo

package cgo

/*
#include "webview_protocol.h"
*/
import "C"
import (
	"context"
	"fmt"
	"io"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

// Tokens, never Go pointers, are retained by the module-lifetime C bindings.
var protocolBindings = struct {
	sync.Mutex
	next   atomic.Uint64
	owners map[uint64]*Platform
	keys   map[uint64]string
}{owners: make(map[uint64]*Platform), keys: make(map[uint64]string)}

func (p *Platform) BindWebViewProtocol(id, scheme string, handler services.WebViewProtocolHandler) error {
	if id == "" || scheme == "" || handler == nil {
		return fmt.Errorf("ability: invalid webview protocol")
	}
	a := new(cArena)
	defer a.free()
	ci, cs := a.str(id), a.str(scheme)
	if a.err != nil {
		return a.err
	}
	key := id + "\x00" + scheme
	// Bindings have module lifetime; duplicate native declarations are rejected.
	token := protocolBindings.next.Add(1)
	err := pluginError(int(C.og_web_bind_protocol(ci, cs, C.uint64_t(token))), "bind webview protocol")
	if err != nil {
		return err
	}
	p.protocols[key] = handler
	protocolBindings.Lock()
	protocolBindings.owners[token], protocolBindings.keys[token] = p, key
	protocolBindings.Unlock()
	return nil
}

var protocolRequests sync.Map // native token -> context.CancelFunc

//export GoAbilityWebProtocolStop
func GoAbilityWebProtocolStop(token C.uint64_t) {
	if cancel, ok := protocolRequests.LoadAndDelete(uint64(token)); ok {
		cancel.(context.CancelFunc)()
	}
}

type nativeProtocolStream struct {
	token C.uint64_t
	ctx   context.Context
}

func (s nativeProtocolStream) Respond(status int, headers map[string][]string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	count := 0
	for _, values := range headers {
		count += len(values)
	}
	if count > 1024 {
		return fmt.Errorf("ability: too many protocol headers")
	}
	a := &cArena{}
	defer a.free()
	memory := a.alloc(count, unsafe.Sizeof(C.OHAbility_WebHeader{}))
	if a.err != nil {
		return a.err
	}
	items := unsafe.Slice((*C.OHAbility_WebHeader)(memory), count)
	i := 0
	for name, values := range headers {
		for _, value := range values {
			items[i] = C.OHAbility_WebHeader{name: a.str(name), value: a.str(value)}
			i++
		}
	}
	if a.err != nil {
		return a.err
	}
	return pluginError(int(C.OHAbility_WebStream_Respond(s.token, C.int(status), (*C.OHAbility_WebHeader)(memory), C.size_t(count))), "protocol response")
}
func (s nativeProtocolStream) Write(data []byte) error {
	for len(data) > 0 {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		size := min(len(data), 65536)
		// ArkWeb consumes the borrowed byte range during this call.
		if err := pluginError(int(C.OHAbility_WebStream_Write(s.token, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(size))), "protocol data"); err != nil {
			return err
		}
		data = data[size:]
	}
	return nil
}
func (s nativeProtocolStream) Finish() error {
	return pluginError(int(C.OHAbility_WebStream_Finish(s.token)), "protocol finish")
}
func (s nativeProtocolStream) Fail() error {
	return pluginError(int(C.OHAbility_WebStream_Fail(s.token)), "protocol fail")
}

// nativeUpload pulls data without a complete-body allocation. Close wakes a
// native read, including the one blocked while a handler's deadline expires.
type nativeUpload struct {
	token  C.uint64_t
	ctx    context.Context
	closed atomic.Bool
}

func (r *nativeUpload) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if r.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	var n C.size_t
	rc := C.OHAbility_WebStream_ReadUpload(r.token, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), &n)
	if err := r.ctx.Err(); err != nil {
		return int(n), err
	}
	if r.closed.Load() {
		return int(n), io.ErrClosedPipe
	}
	if err := pluginError(int(rc), "protocol upload"); err != nil {
		return int(n), err
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}
func (r *nativeUpload) Close() error {
	if r.closed.CompareAndSwap(false, true) {
		C.OHAbility_WebStream_CloseUpload(r.token)
	}
	return nil
}

//export GoAbilityWebDuplex
func GoAbilityWebDuplex(binding, token C.uint64_t, url, method *C.char, headers *C.OHAbility_WebHeader, count C.size_t) C.int {
	if count > 1024 {
		return 0
	}
	request := services.WebViewProtocolRequest{URL: C.GoString(url), Method: C.GoString(method), Header: map[string][]string{}}
	for _, h := range unsafe.Slice(headers, int(count)) {
		name := textproto.CanonicalMIMEHeaderKey(C.GoString(h.name))
		request.Header[name] = append(request.Header[name], C.GoString(h.value))
	}
	s := activeSession()
	if s == nil {
		return 0
	}
	protocolBindings.Lock()
	p, key := protocolBindings.owners[uint64(binding)], protocolBindings.keys[uint64(binding)]
	protocolBindings.Unlock()
	if p == nil || s.Platform() != p {
		return 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	protocolRequests.Store(uint64(token), cancel)
	stream := nativeProtocolStream{token: token, ctx: ctx}
	request.Context, request.Stream = ctx, stream
	upload := &nativeUpload{token: token, ctx: ctx}
	request.Upload = upload
	stopUpload := context.AfterFunc(ctx, func() { _ = upload.Close() })
	if err := s.Post(func() {
		defer stopUpload()
		defer upload.Close()
		if ctx.Err() != nil {
			return
		}
		response := services.WebViewProtocolResponse{Status: 500, MIMEType: "text/plain"}
		var err error
		if fn := p.protocols[key]; fn != nil {
			response, err = fn(request)
		} else {
			err = host.ErrClosed
		}
		if response.Handled {
			if err != nil {
				report(err)
			}
			return
		}
		if err != nil {
			report(err)
			_ = stream.Fail()
			return
		}
		if response.Status < 200 || response.Status > 599 {
			response.Status = 500
		}
		if response.Header == nil {
			response.Header = map[string][]string{}
		}
		contentType := false
		for name := range response.Header {
			if strings.EqualFold(name, "Content-Type") {
				contentType = true
			}
		}
		if !contentType {
			if response.MIMEType == "" {
				response.MIMEType = "application/octet-stream"
			}
			response.Header["Content-Type"] = []string{response.MIMEType}
		}
		if err = stream.Respond(response.Status, response.Header); err == nil {
			err = stream.Write(response.Body)
		}
		if err == nil {
			err = stream.Finish()
		} else {
			_ = stream.Fail()
		}
		if err != nil {
			report(err)
		}
	}); err != nil {
		protocolRequests.Delete(uint64(token))
		stopUpload()
		_ = upload.Close()
		cancel()
		report(err)
		return 0
	}
	return 1
}
func (p *Platform) closeProtocols() {
	C.OHAbility_WebStream_CancelAll()
	protocolBindings.Lock()
	for token, owner := range protocolBindings.owners {
		if owner == p {
			delete(protocolBindings.owners, token)
			delete(protocolBindings.keys, token)
		}
	}
	protocolBindings.Unlock()
	clear(p.protocols)
}
