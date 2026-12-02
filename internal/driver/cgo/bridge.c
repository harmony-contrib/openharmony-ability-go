//go:build openharmony && cgo

#define _POSIX_C_SOURCE 200809L

#include "bridge.h"
#include "plugins.h"
#include <arkui/ui_input_event.h>
#include <hilog/log.h>
#include <native_drawing/drawing_bitmap.h>
#include <native_drawing/drawing_canvas.h>
#include <native_drawing/drawing_font_collection.h>
#include <native_drawing/drawing_text_typography.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

extern int GoAbilityInit(void);
extern void GoAbilityEvent(OGEvent *event);
extern void GoAbilityQuit(void);
extern void GoAbilityOpenURL(char *);
extern int GoAbilitySelect(char *name);
extern long long GoAbilityMetric(int index);
extern char *GoAbilityName(void);
extern char *GoAbilityError(void);
extern char *GoAbilityDetail(void);
static pthread_mutex_t present_lock = PTHREAD_MUTEX_INITIALIZER;
static atomic_int surface_live;
// Protected by present_lock. The native registry supplies mounts that are ready
// before the application consumes SurfaceCreated; this table also blocks new
// leases during the synchronous before-detach/dispose interval.
static struct {
  uint32_t id;
  bool used, live;
} sub_surfaces[32];
static int sub_surface_slot(uint32_t id) {
  for (int i = 0; i < 32; i++)
    if (sub_surfaces[i].used && sub_surfaces[i].id == id)
      return i;
  return -1;
}
static int track_sub_surface(uint32_t id, bool live) {
  int slot = sub_surface_slot(id);
  if (slot < 0) {
    for (int i = 0; i < 32; i++)
      if (!sub_surfaces[i].used) {
        slot = i;
        sub_surfaces[i].id = id;
        sub_surfaces[i].used = true;
        sub_surfaces[i].live = live;
        break;
      }
  } else if (!live)
    sub_surfaces[slot].live = false;
  return slot;
}
static void forget_sub_surface(uint32_t id) {
  int slot = sub_surface_slot(id);
  if (slot >= 0)
    sub_surfaces[slot].used = false;
}
static int window_focused;
static atomic_int cached_keyboard_height;
static atomic_int back_intercept_enabled = 1;
static _Atomic pthread_t application_thread;
static atomic_int application_thread_live;
static atomic_int plugin_calls_in_flight;
static pthread_mutex_t first_frame_lock = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t first_frame_cond = PTHREAD_COND_INITIALIZER;
static bool first_frame_waiting;
static uint32_t first_frame_window;
static bool first_frame_done;

void og_surface_first_frame_abort(void) {
  pthread_mutex_lock(&first_frame_lock);
  if (first_frame_waiting) {
    first_frame_done = true;
    pthread_cond_broadcast(&first_frame_cond);
  }
  pthread_mutex_unlock(&first_frame_lock);
}
void og_surface_first_frame_notify(uint32_t window_id) {
  pthread_mutex_lock(&first_frame_lock);
  if (first_frame_waiting && first_frame_window == window_id) {
    first_frame_done = true;
    pthread_cond_broadcast(&first_frame_cond);
  }
  pthread_mutex_unlock(&first_frame_lock);
}
void og_plugin_call_enter(void) {
  atomic_fetch_add(&plugin_calls_in_flight, 1);
  og_surface_first_frame_abort();
}
void og_plugin_call_leave(void) {
  atomic_fetch_sub(&plugin_calls_in_flight, 1);
}
int og_is_application_thread(void) {
  return atomic_load(&application_thread_live) &&
         pthread_equal(atomic_load(&application_thread), pthread_self());
}

OHNativeWindow *og_lock_window_for(uint32_t window_id) {
  pthread_mutex_lock(&present_lock);
  int slot = window_id > 0 ? sub_surface_slot(window_id) : -1;
  if (slot >= 0 && !sub_surfaces[slot].live) {
    pthread_mutex_unlock(&present_lock);
    return NULL;
  }
  OHNativeWindow *window = (window_id > 0 || atomic_load(&surface_live))
                               ? OHAbility_AcquireNativeWindowFor(window_id)
                               : NULL;
  if (window && window_id > 0 && track_sub_surface(window_id, true) < 0) {
    OHAbility_ReleaseNativeWindow(window);
    window = NULL;
  }
  if (!window)
    pthread_mutex_unlock(&present_lock);
  return window;
}
void og_lock_presentation(void) { pthread_mutex_lock(&present_lock); }
void og_unlock_window(void) { pthread_mutex_unlock(&present_lock); }

void og_log(const char *text) {
  OH_LOG_Print(LOG_APP, LOG_ERROR, 0, "AbilityGo", "%{public}s", text);
}
int og_wake(void) { return OHAbility_Wake(); }
int og_step_event(void) { return OHAbility_StepAppEvent(); }

int og_metrics(int *width, int *height, double *scale) {
  OHAbility_Rect r = {0};
  int rc = OHAbility_GetContentRect(&r);
  *width = r.width;
  *height = r.height;
  *scale = OHAbility_GetScale();
  if (*scale <= 0)
    *scale = 1;
  return rc;
}
static double max_double(double a, double b) { return a > b ? a : b; }
static void merge_avoid_area(OHAbility_AvoidAreaType type,
                             const OHAbility_AvoidArea *area, int win_w,
                             int win_h, double *top, double *left,
                             double *bottom, double *right) {
  if (!area)
    return;
  // OpenHarmony sets visible=false for TYPE_CUTOUT on many devices even when
  // cutout rectangles are non-empty; for bars and keyboard, honor visible.
  if (type != OH_ABILITY_AVOID_AREA_CUTOUT && !area->visible)
    return;
  if (area->top_rect.height > 0) {
    double v = (double)area->top_rect.top + (double)area->top_rect.height;
    if (v > 0)
      *top = max_double(*top, v);
  }
  if (area->left_rect.width > 0) {
    double v = (double)area->left_rect.left + (double)area->left_rect.width;
    if (v > 0)
      *left = max_double(*left, v);
  }
  if (area->bottom_rect.height > 0) {
    double v = (double)area->bottom_rect.height;
    if (win_h > 0 && area->bottom_rect.top > 0 && area->bottom_rect.top < win_h)
      v = max_double(v, (double)(win_h - area->bottom_rect.top));
    if (v > 0)
      *bottom = max_double(*bottom, v);
  }
  if (area->right_rect.width > 0) {
    double v = (double)area->right_rect.width;
    if (win_w > 0 && area->right_rect.left > 0 && area->right_rect.left < win_w)
      v = max_double(v, (double)(win_w - area->right_rect.left));
    if (v > 0)
      *right = max_double(*right, v);
  }
}
void og_insets(uint32_t window_id, double *top, double *left, double *bottom,
               double *right) {
  double t = 0, l = 0, b = 0, r = 0;
  if (window_id == 0) {
    int w = 0, h = 0;
    double scale = 1;
    og_metrics(&w, &h, &scale);
    static const OHAbility_AvoidAreaType types[4] = {
        OH_ABILITY_AVOID_AREA_SYSTEM, OH_ABILITY_AVOID_AREA_CUTOUT,
        OH_ABILITY_AVOID_AREA_KEYBOARD,
        OH_ABILITY_AVOID_AREA_NAVIGATION_INDICATOR};
    for (size_t i = 0; i < 4; i++) {
      OHAbility_AvoidArea area = {0};
      if (OHAbility_GetAvoidArea(types[i], &area))
        merge_avoid_area(types[i], &area, w, h, &t, &l, &b, &r);
    }
    int kb = atomic_load(&cached_keyboard_height);
    if (kb > 0)
      b = max_double(b, (double)kb);
    if (h > 0) {
      if (t > (double)h)
        t = (double)h;
      if (b > (double)h)
        b = (double)h;
    }
    if (w > 0) {
      if (l > (double)w)
        l = (double)w;
      if (r > (double)w)
        r = (double)w;
    }
    t /= scale;
    l /= scale;
    b /= scale;
    r /= scale;
  }
  if (top)
    *top = t;
  if (left)
    *left = l;
  if (bottom)
    *bottom = b;
  if (right)
    *right = r;
}
void og_set_back_available(int on) {
  atomic_store(&back_intercept_enabled, on ? 1 : 0);
}
// The Ability registry tracks live sub-window mounts even before their queued
// surface events reach the application executor (e.g. during capability
// probes).
int og_window_surface_ready(uint32_t window_id) {
  OHNativeWindow *window = og_lock_window_for(window_id);
  if (!window)
    return 0;
  OHAbility_ReleaseNativeWindow(window);
  og_unlock_window();
  return 1;
}
int og_metrics_for(uint32_t window_id, int *width, int *height, int *x, int *y,
                   double *scale) {
  OHAbility_Rect r = {0};
  int rc = OHAbility_GetContentRectFor(window_id, &r);
  *width = r.width;
  *height = r.height;
  *x = r.left;
  *y = r.top;
  *scale = OHAbility_GetScale();
  if (*scale <= 0)
    *scale = 1;
  return rc;
}
static OH_Drawing_Typography *text_line(const char *text, OGStyle style) {
  OGBuilder *builder = og_shape_begin(0, 0);
  if (!builder)
    return NULL;
  if (og_shape_add(builder, text, style)) {
    og_shape_abort(builder);
    return NULL;
  }
  OH_Drawing_Typography *line = og_shape_build(builder);
  if (line)
    OH_Drawing_TypographyLayout(line, 1000000);
  return line;
}
int og_measure(const char *text, OGStyle style, OGTextMetrics *out) {
  if (!text || !out)
    return -1;
  OH_Drawing_Typography *line = text_line(text, style);
  if (!line)
    return -1;
  out->width = OH_Drawing_TypographyGetLongestLine(line);
  out->ascent = OH_Drawing_TypographyGetAlphabeticBaseline(line);
  out->descent = OH_Drawing_TypographyGetHeight(line) - out->ascent;
  OH_Drawing_DestroyTypography(line);
  return 0;
}
int og_raster(const char *text, OGStyle style, double scale,
              unsigned char *pixels, int width, int height) {
  style.size *= scale;
  style.spacing *= scale;
  OH_Drawing_Typography *line = text_line(text, style);
  if (!line)
    return -1;
  OH_Drawing_Bitmap *bitmap = OH_Drawing_BitmapCreate();
  OH_Drawing_BitmapFormat format = {COLOR_FORMAT_RGBA_8888,
                                    ALPHA_FORMAT_PREMUL};
  OH_Drawing_BitmapBuild(bitmap, width, height, &format);
  OH_Drawing_Canvas *canvas = OH_Drawing_CanvasCreate();
  OH_Drawing_CanvasBind(canvas, bitmap);
  OH_Drawing_CanvasClear(canvas, 0);
  OH_Drawing_TypographyPaint(line, canvas, 0, 0);
  const void *data = OH_Drawing_BitmapGetPixels(bitmap);
  if (data)
    memcpy(pixels, data, (size_t)width * height * 4);
  OH_Drawing_CanvasDestroy(canvas);
  OH_Drawing_BitmapDestroy(bitmap);
  OH_Drawing_DestroyTypography(line);
  return data ? 0 : -1;
}

static int app_init(void **state, int argc, char **argv) {
  (void)state;
  (void)argc;
  (void)argv;
  atomic_store(&surface_live, 1);
  atomic_store(&application_thread, pthread_self());
  atomic_store(&application_thread_live, 1);
  return GoAbilityInit();
}
static void app_quit(void *state, int result) {
  (void)state;
  (void)result;
  GoAbilityQuit();
  atomic_store(&application_thread_live, 0);
  og_surface_first_frame_abort();
  pthread_mutex_lock(&present_lock);
  og_gl_shutdown();
  pthread_mutex_unlock(&present_lock);
}
static void app_event(void *state, const OHAbility_Event *e) {
  (void)state;
  OGEvent out = {0};
  out.window_id = (int)e->window_id;
  int w = 0, h = 0;
  double scale = 1;
  og_metrics(&w, &h, &scale);
  out.width = w;
  out.height = h;
  out.scale = scale;
  og_surface_origin(&out.origin_x, &out.origin_y);
  out.focused = e->window_id == 0 ? window_focused : 0;
  if (e->window_id > 0) {
    int x = 0, y = 0;
    og_metrics_for(e->window_id, &out.width, &out.height, &x, &y, &out.scale);
    out.origin_x = x;
    out.origin_y = y;
    if ((e->kind == OH_ABILITY_EVENT_SURFACE_CREATED ||
         e->kind == OH_ABILITY_EVENT_SURFACE_CHANGED) &&
        e->data.surface.width > 0) {
      out.width = e->data.surface.width;
      out.height = e->data.surface.height;
      out.origin_x = e->data.surface.offset_x;
      out.origin_y = e->data.surface.offset_y;
    }
  }
  switch (e->kind) {
  case OH_ABILITY_EVENT_USER:
    out.kind = 0;
    break;
  case OH_ABILITY_EVENT_SURFACE_POSITION_CHANGED:
  case OH_ABILITY_EVENT_CONTENT_RECT_CHANGE:
    out.kind = 21;
    break;
  case OH_ABILITY_EVENT_WINDOW_CLOSE_REQUESTED:
    out.kind = 22;
    break;
  case OH_ABILITY_EVENT_BACK_PRESS:
    out.kind = 33;
    break;
  case OH_ABILITY_EVENT_AVOID_AREA_CHANGE:
    out.kind = 32;
    og_insets(e->window_id, &out.inset_top, &out.inset_left, &out.inset_bottom,
              &out.inset_right);
    break;
  case OH_ABILITY_EVENT_KEYBOARD_HEIGHT_CHANGE:
    atomic_store(&cached_keyboard_height, e->data.keyboard_height.height);
    out.kind = 32;
    og_insets(e->window_id, &out.inset_top, &out.inset_left, &out.inset_bottom,
              &out.inset_right);
    break;
  case OH_ABILITY_EVENT_SURFACE_CREATED:
    out.kind = 1;
    og_insets(e->window_id, &out.inset_top, &out.inset_left, &out.inset_bottom,
              &out.inset_right);
    if (e->window_id == 0)
      atomic_store(&surface_live, 1);
    else {
      pthread_mutex_lock(&present_lock);
      track_sub_surface(e->window_id, true);
      pthread_mutex_unlock(&present_lock);
    }
    break;
  case OH_ABILITY_EVENT_SURFACE_CHANGED:
    out.kind = 2;
    og_insets(e->window_id, &out.inset_top, &out.inset_left, &out.inset_bottom,
              &out.inset_right);
    break;
  case OH_ABILITY_EVENT_SURFACE_DESTROYED:
    out.kind = 3;
    if (e->window_id == 0)
      atomic_store(&surface_live, 0);
    pthread_mutex_lock(&present_lock);
    og_gl_detach_window_locked(e->window_id);
    if (e->window_id > 0)
      forget_sub_surface(e->window_id);
    pthread_mutex_unlock(&present_lock);
    break;
  case OH_ABILITY_EVENT_WINDOW_CLOSED:
    out.kind = 30;
    og_plugin_window_closed(e->window_id);
    pthread_mutex_lock(&present_lock);
    og_gl_detach_window_locked(e->window_id);
    if (e->window_id > 0)
      forget_sub_surface(e->window_id);
    pthread_mutex_unlock(&present_lock);
    break;
  case OH_ABILITY_EVENT_START:
  case OH_ABILITY_EVENT_RESUME:
    out.kind = 4;
    break;
  case OH_ABILITY_EVENT_PAUSE:
  case OH_ABILITY_EVENT_STOP:
    out.kind = 5;
    break;
  case OH_ABILITY_EVENT_WINDOW_FOCUS_CHANGE:
    out.kind = 6;
    out.focused = e->data.window_focus.focused;
    if (e->window_id == 0)
      window_focused = out.focused;
    break;
  case OH_ABILITY_EVENT_WINDOW_STATUS_CHANGE:
    out.kind = 23;
    out.count = e->data.window_status.status;
    out.command = (int)e->data.window_status.window_id;
    break;
  case OH_ABILITY_EVENT_GAINED_FOCUS:
    out.kind = 6;
    out.focused = 1;
    if (e->window_id == 0)
      window_focused = 1;
    break;
  case OH_ABILITY_EVENT_LOST_FOCUS:
    out.kind = 6;
    out.focused = 0;
    if (e->window_id == 0)
      window_focused = 0;
    break;
  case OH_ABILITY_EVENT_INPUT_TOUCH: {
    out.kind = 7;
    out.touch = 1;
    out.button = 1;
    const OHAbility_TouchEvent *t = &e->data.input_touch.touch;
    out.id = t->changed_id;
    out.action = t->changed_type == OH_ABILITY_TOUCH_DOWN     ? 1
                 : t->changed_type == OH_ABILITY_TOUCH_UP     ? 2
                 : t->changed_type == OH_ABILITY_TOUCH_CANCEL ? 3
                                                              : 0;
    for (uint32_t i = 0; i < t->num_points; i++)
      if (t->points[i].id == t->changed_id) {
        out.x = t->points[i].x / scale;
        out.y = t->points[i].y / scale;
        out.screen_x = t->points[i].screen_x / scale;
        out.screen_y = t->points[i].screen_y / scale;
        break;
      }
    break;
  }
  case OH_ABILITY_EVENT_INPUT_MOUSE: {
    out.kind = 7;
    const OHAbility_MouseEvent *m = &e->data.input_mouse.mouse;
    out.action = m->action == OH_ABILITY_MOUSE_PRESS     ? 1
                 : m->action == OH_ABILITY_MOUSE_RELEASE ? 2
                 : m->action == OH_ABILITY_MOUSE_CANCEL  ? 3
                                                         : 0;
    out.button = m->button == OH_ABILITY_MOUSE_LEFT_BUTTON      ? 1
                 : m->button == OH_ABILITY_MOUSE_RIGHT_BUTTON   ? 2
                 : m->button == OH_ABILITY_MOUSE_MIDDLE_BUTTON  ? 3
                 : m->button == OH_ABILITY_MOUSE_BACK_BUTTON    ? 4
                 : m->button == OH_ABILITY_MOUSE_FORWARD_BUTTON ? 5
                                                                : 0;
    out.x = m->x / scale;
    out.y = m->y / scale;
    out.screen_x = m->screen_x / scale;
    out.screen_y = m->screen_y / scale;
    break;
  }
  case OH_ABILITY_EVENT_INPUT_AXIS:
    out.kind = 8;
    out.pointer_x = e->data.input_axis.x / scale;
    out.pointer_y = e->data.input_axis.y / scale;
    out.precise =
        !(e->data.input_axis.source == UI_INPUT_EVENT_SOURCE_TYPE_MOUSE &&
          e->data.input_axis.tool != UI_INPUT_EVENT_TOOL_TYPE_TOUCHPAD);
    // Like GPUI OHOS, wheel values are degrees / 15; touchpad values are px.
    // Host scroll uses logical pixels, with a 40-DIP wheel detent.
    double factor = out.precise ? 1.0 / scale : 40.0 / 15.0;
    out.x = e->data.input_axis.horizontal * factor;
    out.y = e->data.input_axis.vertical * factor;
    break;
  case OH_ABILITY_EVENT_INPUT_KEY:
    out.kind = 9;
    out.code = e->data.input_key.key.code;
    out.count = e->data.input_key.key.unicode_char;
    out.down = e->data.input_key.key.action == OH_ABILITY_KEY_ACTION_DOWN;
    break;
  case OH_ABILITY_EVENT_IME_TEXT_INPUT:
    out.kind = 10;
    out.text = e->data.ime_text_input.text_input.text;
    break;
  case OH_ABILITY_EVENT_IME_BACKSPACE:
    out.kind = 11;
    out.count = e->data.ime_backspace.backspace.length;
    break;
  case OH_ABILITY_EVENT_IME_ENTER:
    out.kind = 12;
    break;
  case OH_ABILITY_EVENT_NEW_WANT:
    GoAbilityOpenURL((char *)e->data.want.uri);
    return;
  case OH_ABILITY_EVENT_CONFIG_CHANGED:
    out.kind = 13;
    out.dark = e->data.config_changed.configuration.color_mode ==
               OH_ABILITY_COLOR_MODE_DARK;
    break;
  case OH_ABILITY_EVENT_IME_PREEDIT:
    out.kind = 15;
    out.text = e->data.ime_edit.text;
    out.start = e->data.ime_edit.start;
    out.end = e->data.ime_edit.end;
    break;
  case OH_ABILITY_EVENT_IME_FINISH_PREEDIT:
    out.kind = 16;
    break;
  case OH_ABILITY_EVENT_IME_SELECTION:
    out.kind = 17;
    out.start = e->data.ime_edit.start;
    out.end = e->data.ime_edit.end;
    break;
  case OH_ABILITY_EVENT_IME_DELETE_FORWARD:
    out.kind = 18;
    out.count = e->data.ime_edit.end;
    break;
  case OH_ABILITY_EVENT_IME_MOVE_CURSOR:
    out.kind = 19;
    out.command = e->data.ime_edit.command;
    break;
  case OH_ABILITY_EVENT_IME_EDIT_COMMAND:
    out.kind = 20;
    out.command = e->data.ime_edit.command;
    break;
  case OH_ABILITY_EVENT_DRAG_ENTER:
  case OH_ABILITY_EVENT_DRAG_MOVE:
  case OH_ABILITY_EVENT_DRAG_LEAVE:
  case OH_ABILITY_EVENT_DRAG_DROP:
  case OH_ABILITY_EVENT_DRAG_END:
    out.kind = 24 + (e->kind - OH_ABILITY_EVENT_DRAG_ENTER);
    out.x = (e->data.drag.position_flags & 1 ? e->data.drag.local_x
                                             : e->data.drag.x) /
            out.scale;
    out.y = (e->data.drag.position_flags & 1 ? e->data.drag.local_y
                                             : e->data.drag.y) /
            out.scale;
    out.drag_has_global = (e->data.drag.position_flags & 2) != 0;
    out.drag_global_x = e->data.drag.global_x;
    out.drag_global_y = e->data.drag.global_y;
    out.text = e->data.drag.text;
    out.uris = e->data.drag.uris_newline;
    out.drag_entries = e->data.drag.entries;
    out.drag_entry_count = e->data.drag.entry_count;
    out.operation = e->data.drag.operation;
    out.result = e->data.drag.result;
    break;
  case OH_ABILITY_EVENT_ACCESSIBILITY_ACTION:
    out.kind = 29;
    out.node_id = e->data.accessibility_action.node_id;
    out.action = e->data.accessibility_action.action;
    out.argument = e->data.accessibility_action.argument;
    break;
  case OH_ABILITY_EVENT_LOW_MEMORY:
    out.kind = 14;
    out.count = e->data.memory_level.level;
    break;
  default:
    return;
  }
  GoAbilityEvent(&out);
  if (e->kind == OH_ABILITY_EVENT_SURFACE_CREATED)
    og_surface_first_frame_notify(e->window_id);
}
static void on_surface_created(uint32_t window_id, const OHAbility_Event *event,
                               void *userdata) {
  (void)userdata;
  bool wait = window_id > 0 && atomic_load(&application_thread_live) &&
              atomic_load(&plugin_calls_in_flight) == 0;
  if (!wait) {
    (void)OHAbility_PostEvent(event);
    return;
  }
  pthread_mutex_lock(&first_frame_lock);
  first_frame_waiting = true;
  first_frame_window = window_id;
  first_frame_done = false;
  pthread_mutex_unlock(&first_frame_lock);

  if (OHAbility_PostEvent(event) != OH_ABILITY_ERROR_OK) {
    pthread_mutex_lock(&first_frame_lock);
    first_frame_waiting = false;
    pthread_mutex_unlock(&first_frame_lock);
    return;
  }

  struct timespec deadline;
  clock_gettime(CLOCK_REALTIME, &deadline);
  deadline.tv_nsec += 200 * 1000 * 1000;
  if (deadline.tv_nsec >= 1000 * 1000 * 1000) {
    deadline.tv_sec += 1;
    deadline.tv_nsec -= 1000 * 1000 * 1000;
  }
  pthread_mutex_lock(&first_frame_lock);
  while (!first_frame_done && atomic_load(&plugin_calls_in_flight) == 0 &&
         atomic_load(&application_thread_live)) {
    if (pthread_cond_timedwait(&first_frame_cond, &first_frame_lock,
                               &deadline) != 0)
      break;
  }
  first_frame_waiting = false;
  pthread_mutex_unlock(&first_frame_lock);
}
static void before_detach(napi_env env, void *userdata) {
  (void)env;
  (void)userdata;
  pthread_mutex_lock(&present_lock);
  atomic_store(&surface_live, 0);
  og_gl_detach_window_locked(0);
  pthread_mutex_unlock(&present_lock);
}
static void before_detach_window(napi_env env, uint32_t window_id,
                                 void *userdata) {
  (void)env;
  (void)userdata;
  pthread_mutex_lock(&present_lock);
  if (window_id == 0)
    atomic_store(&surface_live, 0);
  else
    track_sub_surface(window_id, false);
  og_gl_detach_window_locked(window_id);
  pthread_mutex_unlock(&present_lock);
}
static napi_value stats(napi_env env, napi_callback_info info) {
  (void)info;
  napi_value obj, v;
  napi_create_object(env, &obj);
  const char *keys[] = {"events", "frames", "wakes", "surfaceGeneration"};
  for (int i = 0; i < 4; i++) {
    napi_create_int64(env, GoAbilityMetric(i), &v);
    napi_set_named_property(env, obj, keys[i], v);
  }
  char *detail = GoAbilityDetail();
  napi_create_string_utf8(env, detail, NAPI_AUTO_LENGTH, &v);
  napi_set_named_property(env, obj, "detail", v);
  free(detail);
  char *name = GoAbilityName();
  napi_create_string_utf8(env, name, NAPI_AUTO_LENGTH, &v);
  napi_set_named_property(env, obj, "example", v);
  free(name);
  char *error = GoAbilityError();
  napi_create_string_utf8(env, error, NAPI_AUTO_LENGTH, &v);
  napi_set_named_property(env, obj, "error", v);
  free(error);
  double sx = 0, sy = 0;
  og_surface_origin(&sx, &sy);
  napi_value coordinate;
  napi_create_double(env, sx, &coordinate);
  napi_set_named_property(env, obj, "surfaceX", coordinate);
  napi_create_double(env, sy, &coordinate);
  napi_set_named_property(env, obj, "surfaceY", coordinate);
  return obj;
}
static napi_value select_example(napi_env env, napi_callback_info info) {
  napi_value value;
  size_t argc = 1;
  napi_get_cb_info(env, info, &argc, &value, NULL, NULL);
  char name[64];
  size_t length = 0;
  if (argc != 1 ||
      napi_get_value_string_utf8(env, value, name, sizeof(name), &length) !=
          napi_ok ||
      length >= sizeof(name) - 1) {
    napi_throw_type_error(env, NULL, "expected example name");
    return NULL;
  }
  if (GoAbilitySelect(name)) {
    napi_throw_error(env, NULL, "example unavailable");
    return NULL;
  }
  napi_value result;
  napi_get_undefined(env, &result);
  return result;
}
static bool intercept_back(void *data) {
  (void)data;
  if (!atomic_load(&back_intercept_enabled))
    return false;
  OHAbility_Event event = {.kind = OH_ABILITY_EVENT_BACK_PRESS};
  return OHAbility_PostEvent(&event) == OH_ABILITY_ERROR_OK;
}
int og_register(napi_env env, napi_value exports) {
  int rc = OHAbility_RegisterModule(env, exports);
  if (rc)
    return rc;
  if ((rc = OHAbility_SetEventDriven(true)))
    return rc;
  if ((rc = OHAbility_SetSurfaceTexture(true)))
    return rc;
  OHAbility_SetBackPressInterceptor(intercept_back, NULL);
  OHAbility_HostCallbacks hooks = {.before_render_detach = before_detach,
                                   .before_render_detach_window =
                                       before_detach_window,
                                   .surface_created = on_surface_created};
  if ((rc = OHAbility_SetHostCallbacks(&hooks, NULL)))
    return rc;
  napi_property_descriptor properties[] = {
      {"setExitHandler", NULL, og_set_exit_handler, NULL, NULL, NULL,
       napi_default, NULL},
      {"setSurfaceOrigin", NULL, og_set_surface_origin, NULL, NULL, NULL,
       napi_default, NULL},
      {"readStats", NULL, stats, NULL, NULL, NULL, napi_default, NULL},
      {"selectExample", NULL, select_example, NULL, NULL, NULL, napi_default,
       NULL}};
  if (napi_define_properties(env, exports, 4, properties) != napi_ok)
    return -1;
  OHAbility_AppCallbacks callbacks = {
      .init = app_init, .event = app_event, .quit = app_quit};
  return OHAbility_StartApp(&callbacks);
}
