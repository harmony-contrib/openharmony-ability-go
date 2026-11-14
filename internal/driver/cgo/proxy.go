//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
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
