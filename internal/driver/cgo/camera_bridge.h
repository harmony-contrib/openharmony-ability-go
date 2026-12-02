#ifndef ABILITY_GO_CAMERA_BRIDGE_H
#define ABILITY_GO_CAMERA_BRIDGE_H
#include <oh_ability_camera.h>
int og_camera_open(const OHAbility_CameraOptions *options, uintptr_t id,
                   OHAbility_Camera **out);
#endif
