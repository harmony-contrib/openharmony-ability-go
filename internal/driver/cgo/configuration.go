//go:build openharmony && cgo

package cgo

/*
#include <oh_ability.h>
*/
import "C"
import "github.com/harmony-contrib/openharmony-ability-go/internal/services"

func (p *Platform) Configuration() services.Configuration {
	var config C.OHAbility_Configuration
	if C.OHAbility_GetConfiguration(&config) != 0 {
		return services.Configuration{}
	}
	defer C.OHAbility_FreeConfiguration(&config)
	return services.Configuration{Language: C.GoString(config.language), Dark: int(config.color_mode) == 0, Known: int(config.color_mode) >= 0, TextScale: float64(config.font_size_scale), WeightScale: float64(config.font_weight_scale)}
}
