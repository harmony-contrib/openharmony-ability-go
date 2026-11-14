//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "plugins.h"
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

func (*Platform) PreventSleep(reason string) (func() error, error) {
	value, err := cstring(reason)
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(value))
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_prevent_sleep(t, value) })
	if err != nil {
		return nil, err
	}
	if r.value == 0 || r.text == "" {
		return nil, fmt.Errorf("ability: system sleep lease missing")
	}
	var once sync.Once
	var releaseError error
	return func() error {
		once.Do(func() {
			id := C.CString(r.text)
			defer C.free(unsafe.Pointer(id))
			releaseError = acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_release_sleep(t, id) })
		})
		return releaseError
	}, nil
}
