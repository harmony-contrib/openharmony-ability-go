//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "plugins.h"
#include <oh_ability_system_proxy.h>
*/
import "C"

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"unsafe"
)

func (*Platform) SystemProxy() (services.ProxyConfig, error) {
	v := (*C.OHAbility_SystemProxy)(C.calloc(1, C.sizeof_OHAbility_SystemProxy))
	if v == nil {
		return services.ProxyConfig{}, fmt.Errorf("ability: proxy allocation failed")
	}
	defer C.free(unsafe.Pointer(v))
	if rc := C.OHAbility_SystemProxy_Get(v); rc != 0 {
		return services.ProxyConfig{}, fmt.Errorf("ability: proxy query failed (%d)", int(rc))
	}
	result := services.ProxyConfig{Host: C.GoString(&v.host[0]), Port: int(v.port), PAC: C.GoString(&v.pac_url[0])}
	for i := 0; i < int(v.exclusion_count); i++ {
		result.Exclusions = append(result.Exclusions, C.GoString(&v.exclusions[i][0]))
	}
	return result, nil
}

func (*Platform) ResolveSystemProxy(target string) (string, error) {
	a := &cArena{}
	defer a.free()
	value := a.str(target)
	if a.err != nil {
		return "", a.err
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_resolve_proxy(t, value) })
	return r.text, err
}
func (*Platform) SetBadge(count uint32) error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_badge(t, C.uint32_t(count)) })
}
func (*Platform) PointerLocation() (services.PointerLocation, error) {
	var out C.OHAbility_PointerLocation
	rc := C.OHAbility_SystemPointer_Get(&out)
	return services.PointerLocation{DisplayID: int64(out.display_id), X: float64(out.x), Y: float64(out.y)}, pluginError(int(rc), "pointer location")
}
