//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "bridge.h"
#include "systemauth_bridge.h"
*/
import "C"

import (
	"context"
	"fmt"
	"sync"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type systemAuthResult struct {
	kind int
	code int
}

var systemAuthCalls = struct {
	sync.Mutex
	methods map[uint64]chan services.AuthMethod
	results map[uint64]chan systemAuthResult
}{
	methods: map[uint64]chan services.AuthMethod{},
	results: map[uint64]chan systemAuthResult{},
}

//export GoAbilitySystemAuthMethod
func GoAbilitySystemAuthMethod(token C.uint64_t, method C.int) {
	systemAuthCalls.Lock()
	ch := systemAuthCalls.methods[uint64(token)]
	delete(systemAuthCalls.methods, uint64(token))
	systemAuthCalls.Unlock()
	if ch == nil {
		return
	}
	var out services.AuthMethod
	switch method {
	case C.OG_AUTH_METHOD_BIOMETRIC:
		out = services.AuthBiometric
	case C.OG_AUTH_METHOD_DEVICE_PASSWORD:
		out = services.AuthDevicePassword
	default:
		out = services.AuthUnavailable
	}
	ch <- out
}

//export GoAbilitySystemAuthResult
func GoAbilitySystemAuthResult(token C.uint64_t, kind, code C.int) {
	systemAuthCalls.Lock()
	ch := systemAuthCalls.results[uint64(token)]
	delete(systemAuthCalls.results, uint64(token))
	systemAuthCalls.Unlock()
	if ch != nil {
		ch <- systemAuthResult{kind: int(kind), code: int(code)}
	}
}

func (*Platform) AuthMethod() services.AuthMethod {
	inPluginCall.Add(1)
	C.og_plugin_call_enter()
	defer func() {
		C.og_plugin_call_leave()
		inPluginCall.Add(-1)
	}()

	token := pluginCalls.next.Add(1)
	ch := make(chan services.AuthMethod, 1)
	systemAuthCalls.Lock()
	systemAuthCalls.methods[token] = ch
	systemAuthCalls.Unlock()

	if C.og_systemauth_method(C.uint64_t(token)) != 0 {
		systemAuthCalls.Lock()
		delete(systemAuthCalls.methods, token)
		systemAuthCalls.Unlock()
		return services.AuthUnavailable
	}
	return <-ch
}

func (*Platform) VerifyUser(ctx context.Context, reason string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cReason, err := cstring(reason)
	if err != nil {
		return fmt.Errorf("%w: %v", services.ErrAuthFailed, err)
	}
	defer C.free(unsafe.Pointer(cReason))

	token := pluginCalls.next.Add(1)
	ch := make(chan systemAuthResult, 1)
	systemAuthCalls.Lock()
	systemAuthCalls.results[token] = ch
	systemAuthCalls.Unlock()

	if code := C.og_systemauth_verify(C.uint64_t(token), cReason); code != 0 {
		systemAuthCalls.Lock()
		delete(systemAuthCalls.results, token)
		systemAuthCalls.Unlock()
		return fmt.Errorf("%w: ability status=%d", services.ErrAuthUnavailable, int(code))
	}

	select {
	case res := <-ch:
		if err := ctx.Err(); err != nil {
			return err
		}
		return mapSystemAuthResult(res)
	case <-ctx.Done():
		_ = C.og_systemauth_cancel(C.uint64_t(token))
		systemAuthCalls.Lock()
		delete(systemAuthCalls.results, token)
		systemAuthCalls.Unlock()
		return ctx.Err()
	}
}

func mapSystemAuthResult(res systemAuthResult) error {
	switch res.kind {
	case C.OG_AUTH_RESULT_OK:
		return nil
	case C.OG_AUTH_RESULT_CANCELED:
		return services.ErrAuthCanceled
	case C.OG_AUTH_RESULT_FOREGROUND_REQUIRED:
		return services.ErrAuthForegroundRequired
	case C.OG_AUTH_RESULT_UNAVAILABLE:
		if res.code != 0 {
			return fmt.Errorf("%w (UserAuth %d)", services.ErrAuthUnavailable, res.code)
		}
		return services.ErrAuthUnavailable
	default:
		if res.code != 0 {
			return fmt.Errorf("%w (UserAuth %d)", services.ErrAuthFailed, res.code)
		}
		return services.ErrAuthFailed
	}
}

var _ services.SystemAuth = (*Platform)(nil)
