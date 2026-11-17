//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include <oh_ability.h>

extern void GoAbilityPluginResult(uint64_t, int, int, char *, char *);

typedef struct {
    uint64_t token;
    uint32_t window_id;
} OGSurfaceFocusCall;

static void og_surface_focus_main(napi_env env, int status, void *data) {
    OGSurfaceFocusCall *call = data;
    if (!status)
        status = env ? OHAbility_FocusSurface(call->window_id) : OH_ABILITY_ERROR_CANCELLED;
    uint64_t token = call->token;
    free(call);
    GoAbilityPluginResult(token, status, status == 0, NULL, NULL);
}

static int og_surface_focus(uint64_t token, uint32_t window_id) {
    OGSurfaceFocusCall *call = malloc(sizeof(*call));
    if (!call)
        return OH_ABILITY_ERROR_NO_MEMORY;
    *call = (OGSurfaceFocusCall){.token = token, .window_id = window_id};
    int status = OHAbility_WithMainThread(og_surface_focus_main, call);
    if (status)
        free(call);
    return status;
}
*/
import "C"

import (
	"fmt"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (p *Platform) FocusSurface(windowID int) error {
	if windowID < 0 || uint64(windowID) > 1<<32-1 {
		return fmt.Errorf("ability: invalid surface window ID")
	}
	return acceptedPlugin(func(token C.uint64_t) C.int {
		return C.og_surface_focus(token, C.uint32_t(windowID))
	})
}

var _ services.SurfaceFocus = (*Platform)(nil)
