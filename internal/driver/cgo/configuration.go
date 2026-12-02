//go:build openharmony && cgo

package cgo

/*
#include <oh_ability.h>
*/
import "C"
import (
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (p *Platform) Configuration() services.Configuration {

	out := services.Configuration{FontScale: 1, TextScale: 1, WeightScale: 1, ReduceMotion: observedReduceMotion.Load()}
	var config C.OHAbility_Configuration
	if C.OHAbility_GetConfiguration(&config) == 0 {
		defer C.OHAbility_FreeConfiguration(&config)
		out.Language, out.Dark, out.Known = C.GoString(config.language), int(config.color_mode) == 0, int(config.color_mode) >= 0
		out.TextScale, out.WeightScale = float64(config.font_size_scale), float64(config.font_weight_scale)
		if out.TextScale > 0 {
			out.FontScale = out.TextScale
		}
	}
	if a, ok := p.cachedAccessibilityState(); ok {
		out.FontScale, out.AccessibilityEnabled, out.TouchExploreEnabled = a.FontScale, a.Enabled, a.TouchExploreEnabled
	} else if a, err := p.refreshAccessibilityState(); err == nil {
		out.FontScale, out.AccessibilityEnabled, out.TouchExploreEnabled = a.FontScale, a.Enabled, a.TouchExploreEnabled
	}
	// HighContrast remains false: the native plugin has no query.
	return out
}
func (p *Platform) DeviceType() string { return C.GoString(C.OHAbility_GetDeviceType()) }
func (p *Platform) IsDesktop() bool    { return bool(C.OHAbility_IsDesktopDevice()) }

func (p *Platform) WindowBounds() (host.Bounds, error) {
	var rect C.OHAbility_Rect
	if code := C.OHAbility_GetWindowRect(&rect); code != 0 {
		return host.Bounds{}, pluginError(int(code), "window bounds")
	}
	scale := float64(C.OHAbility_GetScale())
	if scale <= 0 {
		scale = 1
	}
	return host.Bounds{X: int(float64(rect.left) / scale), Y: int(float64(rect.top) / scale), Width: int(float64(rect.width) / scale), Height: int(float64(rect.height) / scale)}, nil
}
