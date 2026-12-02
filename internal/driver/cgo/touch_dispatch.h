#ifndef ABILITY_GO_TOUCH_DISPATCH_H
#define ABILITY_GO_TOUCH_DISPATCH_H

#include <math.h>
#include <oh_ability_events.h>
#include <stdbool.h>
#include <stdint.h>

// Mirror host.PointerAction numeric values expected by driver.go.
enum {
  OG_POINTER_ACTION_MOVE = 0,
  OG_POINTER_ACTION_DOWN = 1,
  OG_POINTER_ACTION_UP = 2,
  OG_POINTER_ACTION_CANCEL = 3,
};

typedef void (*og_touch_emit_fn)(int action, int32_t id, double x, double y,
                                 double screen_x, double screen_y,
                                 double pressure, void *ctx);

static inline double og_touch_pressure(float force) {
  if (!isfinite(force) || force <= 0.0f)
    return 0.0;
  if (force >= 1.0f)
    return 1.0;
  return (double)force;
}

static inline int og_touch_action(OHAbility_TouchType type) {
  switch (type) {
  case OH_ABILITY_TOUCH_DOWN:
    return OG_POINTER_ACTION_DOWN;
  case OH_ABILITY_TOUCH_UP:
    return OG_POINTER_ACTION_UP;
  case OH_ABILITY_TOUCH_MOVE:
    return OG_POINTER_ACTION_MOVE;
  case OH_ABILITY_TOUCH_CANCEL:
    return OG_POINTER_ACTION_CANCEL;
  default:
    return -1;
  }
}

static inline void og_dispatch_touch_point(const OHAbility_TouchPoint *pt,
                                           int action, double scale,
                                           og_touch_emit_fn emit, void *ctx) {
  emit(action, pt->id, (double)pt->x / scale, (double)pt->y / scale,
       (double)pt->screen_x / scale, (double)pt->screen_y / scale,
       og_touch_pressure(pt->force), ctx);
}

// Expands an ArkUI XComponent touch snapshot into per-contact pointer events:
// - DOWN / UP emit the single transitioning contact identified by changed_id.
// - MOVE / CANCEL emit every unique active contact in points[0..num_points-1]
//   so multi-finger gestures (pinch, rotation, multi-touch canvas) receive all
//   moving contacts per frame and never leave fingers stuck on cancel.
// - UNKNOWN is ignored.
static inline void og_dispatch_touch_event(const OHAbility_TouchEvent *t,
                                           double scale, og_touch_emit_fn emit,
                                           void *ctx) {
  if (!t || !emit)
    return;
  int action = og_touch_action(t->changed_type);
  if (action < 0)
    return;
  if (!isfinite(scale) || scale <= 0.0)
    scale = 1.0;

  uint32_t count = t->num_points;
  if (count > OH_ABILITY_MAX_TOUCH_POINTS)
    count = OH_ABILITY_MAX_TOUCH_POINTS;

  if (t->changed_type == OH_ABILITY_TOUCH_MOVE ||
      t->changed_type == OH_ABILITY_TOUCH_CANCEL) {
    if (count == 0) {
      emit(action, t->changed_id, 0.0, 0.0, 0.0, 0.0, 0.0, ctx);
      return;
    }
    for (uint32_t i = 0; i < count; i++) {
      bool duplicate = false;
      for (uint32_t j = 0; j < i; j++) {
        if (t->points[j].id == t->points[i].id) {
          duplicate = true;
          break;
        }
      }
      if (!duplicate)
        og_dispatch_touch_point(&t->points[i], action, scale, emit, ctx);
    }
    return;
  }

  for (uint32_t i = 0; i < count; i++) {
    if (t->points[i].id == t->changed_id) {
      og_dispatch_touch_point(&t->points[i], action, scale, emit, ctx);
      return;
    }
  }
  emit(action, t->changed_id, 0.0, 0.0, 0.0, 0.0, 0.0, ctx);
}

#endif
