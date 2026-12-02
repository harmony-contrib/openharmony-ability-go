//go:build openharmony && cgo

#include "camera_bridge.h"

extern void GoAbilityCameraWake(uintptr_t id);

int og_camera_open(const OHAbility_CameraOptions *options, uintptr_t id,
                   OHAbility_Camera **out) {
  return OHAbility_CameraOpen(options, GoAbilityCameraWake, id, out);
}
