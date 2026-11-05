//go:build openharmony && cgo

package cgo

/*
#include "webview_protocol.h"
*/
import "C"
import (
	"fmt"
	"sync"
	"sync/atomic"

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

//export GoAbilityWebProtocol
func GoAbilityWebProtocol(binding, token C.uint64_t, url, method *C.char) C.int {
	request := services.WebViewProtocolRequest{URL: C.GoString(url), Method: C.GoString(method)}
	s := current.Load()
	if s == nil {
		return 0
	}
	protocolBindings.Lock()
	p, key := protocolBindings.owners[uint64(binding)], protocolBindings.keys[uint64(binding)]
	protocolBindings.Unlock()
	if p == nil || s.Platform() != p {
		return 0
	}
	if err := s.Post(func() {
		response := services.WebViewProtocolResponse{Status: 500, MIMEType: "text/plain"}
		var err error
		if request.Method != "GET" && request.Method != "HEAD" {
			response.Status = 501
			err = fmt.Errorf("%w: protocol request method %s", host.ErrUnsupported, request.Method)
		} else if fn := p.protocols[key]; fn != nil {
			response, err = fn(request)
		}
		if err != nil {
			report(err)
			if response.Status < 400 {
				response.Status = 500
			}
			response.Body = nil
		}
		if response.Status < 100 || response.Status > 599 {
			response.Status = 500
		}
		if len(response.Body) > 64<<20 {
			response.Status, response.Body = 500, nil
		}
		if request.Method == "HEAD" {
			response.Body = nil
		}
		a := new(cArena)
		defer a.free()
		if response.MIMEType == "" {
			response.MIMEType = "application/octet-stream"
		}
		mime := a.str(response.MIMEType)
		body := a.bytes(response.Body)
		if a.err != nil {
			report(a.err)
			C.og_web_protocol_reply(token, 500, nil, nil, 0)
			return
		}
		C.og_web_protocol_reply(token, C.int(response.Status), mime, body.data, body.length)
	}); err != nil {
		report(err)
		return 0
	}
	return 1
}
func (p *Platform) closeProtocols() {
	C.og_web_protocol_cancel_all()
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
