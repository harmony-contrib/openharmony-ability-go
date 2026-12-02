//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "bridge.h"
#include "plugins.h"
*/
import "C"

import (
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (*Platform) PlayHaptic(kind string) error {
	c := C.CString(kind)
	defer C.free(unsafe.Pointer(c))
	return pluginError(int(C.OHAbility_PlayHaptic(c)), "play haptic")
}

func (*Platform) BatteryStatus() (services.BatteryStatus, error) {
	var st C.OHAbility_BatteryStatus
	if rc := int(C.OHAbility_GetBatteryStatus(&st)); rc != 0 {
		return services.BatteryStatus{Level: -1}, pluginError(rc, "battery status")
	}
	return services.BatteryStatus{
		Level:    float64(st.level),
		Charging: bool(st.charging),
		LowPower: bool(st.low_power),
	}, nil
}

func (p *Platform) SetSystemBars(windowID int, style string, hidden bool) error {
	if windowID < 0 {
		windowID = 0
	}
	var lightContent bool
	switch style {
	case "light":
		lightContent = true
	case "dark":
		lightContent = false
	default:
		lightContent = p.Configuration().Dark
	}
	req := C.OHAbility_WindowStatusBarRequest{
		window_id:     C.int64_t(windowID),
		enabled:       C.bool(!hidden),
		light_content: C.bool(lightContent),
		animated:      true,
	}
	err := acceptedPlugin(func(token C.uint64_t) C.int {
		return C.og_plugin_window_status_bar(token, &req)
	})
	navRC := int(C.OHAbility_SetNavigationBarEnabled(C.uint32_t(windowID), C.bool(!hidden), true))
	if err != nil {
		return err
	}
	if navRC != 0 && navRC != C.OH_ABILITY_ERROR_NOT_READY {
		return pluginError(navRC, "set navigation bar")
	}
	return nil
}

func (*Platform) SetOrientations(uint32) error {
	return host.ErrUnsupported
}

func (*Platform) Share(services.ShareRequest) error {
	return host.ErrUnsupported
}

var _ services.Device = (*Platform)(nil)
