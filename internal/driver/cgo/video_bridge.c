//go:build openharmony && cgo

#include "video_bridge.h"
extern void GoAbilityVideoWake(uintptr_t id);
int og_video_open(const OHAbility_VideoSource *source, uintptr_t id,
                  OHAbility_Video **out) {
  return OHAbility_VideoOpen(source, GoAbilityVideoWake, id, out);
}
