/* Execute the production multi-touch dispatch helper against the actual
 * OHAbility_TouchEvent declarations without requiring an OpenHarmony device. */
#include "touch_dispatch.h"
#include <assert.h>
#include <math.h>
#include <stdio.h>
#include <string.h>

typedef struct {
  int action;
  int32_t id;
  double x, y, screen_x, screen_y, pressure;
} Recorded;

typedef struct {
  Recorded items[32];
  size_t count;
} Log;

static void record_touch(int action, int32_t id, double x, double y,
                         double screen_x, double screen_y, double pressure,
                         void *ctx) {
  Log *log = (Log *)ctx;
  assert(log->count < 32);
  log->items[log->count++] =
      (Recorded){action, id, x, y, screen_x, screen_y, pressure};
}

static int near(double a, double b) { return fabs(a - b) < 1e-6; }

static void test_single_finger_and_pressure_clamping(void) {
  Log log = {0};
  OHAbility_TouchEvent ev = {0};
  ev.changed_id = 5;
  ev.changed_type = OH_ABILITY_TOUCH_DOWN;
  ev.num_points = 1;
  ev.points[0] = (OHAbility_TouchPoint){
      .id = 5,
      .x = 300.0f,
      .y = 600.0f,
      .screen_x = 330.0f,
      .screen_y = 660.0f,
      .type = OH_ABILITY_TOUCH_DOWN,
      .force = 0.75f,
  };
  og_dispatch_touch_event(&ev, 3.0, record_touch, &log);
  assert(log.count == 1);
  assert(log.items[0].action == OG_POINTER_ACTION_DOWN);
  assert(log.items[0].id == 5);
  assert(near(log.items[0].x, 100.0));
  assert(near(log.items[0].y, 200.0));
  assert(near(log.items[0].screen_x, 110.0));
  assert(near(log.items[0].screen_y, 220.0));
  assert(near(log.items[0].pressure, 0.75));

  // Clamp out-of-range and NaN pressure values.
  log.count = 0;
  ev.changed_type = OH_ABILITY_TOUCH_MOVE;
  ev.num_points = 3;
  ev.points[0] = (OHAbility_TouchPoint){.id = 1, .force = -0.5f};
  ev.points[1] = (OHAbility_TouchPoint){.id = 2, .force = 2.5f};
  ev.points[2] = (OHAbility_TouchPoint){.id = 3, .force = NAN};
  og_dispatch_touch_event(&ev, 1.0, record_touch, &log);
  assert(log.count == 3);
  assert(near(log.items[0].pressure, 0.0));
  assert(near(log.items[1].pressure, 1.0));
  assert(near(log.items[2].pressure, 0.0));
}

static void test_two_finger_pinch_sequence(void) {
  Log log = {0};
  OHAbility_TouchEvent ev = {0};

  // Finger 2 lands while finger 1 is already down: only finger 2 emits DOWN.
  ev.changed_id = 2;
  ev.changed_type = OH_ABILITY_TOUCH_DOWN;
  ev.num_points = 2;
  ev.points[0] = (OHAbility_TouchPoint){.id = 1,
                                        .x = 200,
                                        .y = 400,
                                        .screen_x = 200,
                                        .screen_y = 400,
                                        .type = OH_ABILITY_TOUCH_DOWN};
  ev.points[1] = (OHAbility_TouchPoint){.id = 2,
                                        .x = 600,
                                        .y = 400,
                                        .screen_x = 600,
                                        .screen_y = 400,
                                        .type = OH_ABILITY_TOUCH_DOWN};
  og_dispatch_touch_event(&ev, 2.0, record_touch, &log);
  assert(log.count == 1);
  assert(log.items[0].action == OG_POINTER_ACTION_DOWN);
  assert(log.items[0].id == 2);
  assert(near(log.items[0].x, 300.0) && near(log.items[0].y, 200.0));

  // Batched MOVE reports both active fingers even though changed_id names one.
  log.count = 0;
  ev.changed_id = 1;
  ev.changed_type = OH_ABILITY_TOUCH_MOVE;
  ev.num_points = 2;
  ev.points[0] = (OHAbility_TouchPoint){.id = 1,
                                        .x = 160,
                                        .y = 400,
                                        .screen_x = 160,
                                        .screen_y = 400,
                                        .type = OH_ABILITY_TOUCH_MOVE};
  ev.points[1] = (OHAbility_TouchPoint){.id = 2,
                                        .x = 640,
                                        .y = 400,
                                        .screen_x = 640,
                                        .screen_y = 400,
                                        .type = OH_ABILITY_TOUCH_MOVE};
  og_dispatch_touch_event(&ev, 2.0, record_touch, &log);
  assert(log.count == 2);
  assert(log.items[0].action == OG_POINTER_ACTION_MOVE && log.items[0].id == 1);
  assert(near(log.items[0].x, 80.0) && near(log.items[0].y, 200.0));
  assert(log.items[1].action == OG_POINTER_ACTION_MOVE && log.items[1].id == 2);
  assert(near(log.items[1].x, 320.0) && near(log.items[1].y, 200.0));

  // Finger 2 lifts while finger 1 remains down: only finger 2 emits UP.
  log.count = 0;
  ev.changed_id = 2;
  ev.changed_type = OH_ABILITY_TOUCH_UP;
  og_dispatch_touch_event(&ev, 2.0, record_touch, &log);
  assert(log.count == 1);
  assert(log.items[0].action == OG_POINTER_ACTION_UP && log.items[0].id == 2);
  assert(near(log.items[0].x, 320.0));
}

static void test_cancel_dedup_unknown_and_bounds(void) {
  Log log = {0};
  OHAbility_TouchEvent ev = {0};

  // Multi-finger CANCEL cancels every unique contact in the snapshot.
  ev.changed_id = 1;
  ev.changed_type = OH_ABILITY_TOUCH_CANCEL;
  ev.num_points = 4;
  ev.points[0] = (OHAbility_TouchPoint){.id = 1, .x = 10, .y = 20};
  ev.points[1] = (OHAbility_TouchPoint){.id = 2, .x = 30, .y = 40};
  ev.points[2] = (OHAbility_TouchPoint){.id = 1, .x = 99, .y = 99}; // duplicate
  ev.points[3] = (OHAbility_TouchPoint){.id = 3, .x = 50, .y = 60};
  og_dispatch_touch_event(&ev, 0.0, record_touch, &log); // invalid scale -> 1.0
  assert(log.count == 3);
  assert(log.items[0].action == OG_POINTER_ACTION_CANCEL &&
         log.items[0].id == 1);
  assert(log.items[1].action == OG_POINTER_ACTION_CANCEL &&
         log.items[1].id == 2);
  assert(log.items[2].action == OG_POINTER_ACTION_CANCEL &&
         log.items[2].id == 3);
  assert(near(log.items[0].x, 10.0) && near(log.items[2].y, 60.0));

  // UNKNOWN is ignored.
  log.count = 0;
  ev.changed_type = OH_ABILITY_TOUCH_UNKNOWN;
  og_dispatch_touch_event(&ev, 2.0, record_touch, &log);
  assert(log.count == 0);

  // num_points == 0 falls back to changed_id.
  ev.changed_id = 42;
  ev.changed_type = OH_ABILITY_TOUCH_MOVE;
  ev.num_points = 0;
  og_dispatch_touch_event(&ev, 2.0, record_touch, &log);
  assert(log.count == 1);
  assert(log.items[0].action == OG_POINTER_ACTION_MOVE &&
         log.items[0].id == 42);

  // num_points > OH_ABILITY_MAX_TOUCH_POINTS clamps cleanly.
  log.count = 0;
  memset(&ev, 0, sizeof(ev));
  ev.changed_type = OH_ABILITY_TOUCH_MOVE;
  ev.num_points = OH_ABILITY_MAX_TOUCH_POINTS + 5;
  for (uint32_t i = 0; i < OH_ABILITY_MAX_TOUCH_POINTS; i++)
    ev.points[i].id = (int32_t)(i + 10);
  og_dispatch_touch_event(&ev, 1.0, record_touch, &log);
  assert(log.count == OH_ABILITY_MAX_TOUCH_POINTS);
  assert(log.items[0].id == 10);
  assert(log.items[OH_ABILITY_MAX_TOUCH_POINTS - 1].id ==
         10 + OH_ABILITY_MAX_TOUCH_POINTS - 1);
}

int main(void) {
  test_single_finger_and_pressure_clamping();
  test_two_finger_pinch_sequence();
  test_cancel_dedup_unknown_and_bounds();
  puts("touch_dispatch: ok");
  return 0;
}
