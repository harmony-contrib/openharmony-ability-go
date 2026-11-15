//go:build openharmony && cgo

package cgo

/*
#include <oh_ability_display_layout.h>
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (p *Platform) DisplayColor(displayID int64) (services.DisplayColorInfo, error) {
	if displayID < 0 || displayID > 1<<32-1 {
		return services.DisplayColorInfo{}, fmt.Errorf("ability: display color ID outside uint32 range")
	}
	var value C.OHAbility_DisplayColorCapabilities
	if code := C.OHAbility_DisplayColorCapabilities_Get(C.uint64_t(displayID), &value); code != 0 {
		return services.DisplayColorInfo{}, pluginError(int(code), "display color capabilities")
	}
	defer C.OHAbility_DisplayColorCapabilities_Free(&value)
	result := services.DisplayColorInfo{ColorSpacesKnown: bool(value.color_spaces_known), HDRFormatsKnown: bool(value.hdr_formats_known)}
	// The C facade bounds and validates both arrays before handing them out.
	result.ColorSpaces = append([]uint32(nil), unsafe.Slice((*uint32)(unsafe.Pointer(value.color_spaces)), int(value.color_spaces_length))...)
	result.HDRFormats = append([]uint32(nil), unsafe.Slice((*uint32)(unsafe.Pointer(value.hdr_formats)), int(value.hdr_formats_length))...)
	return result, nil
}

var _ services.DisplayColor = (*Platform)(nil)
