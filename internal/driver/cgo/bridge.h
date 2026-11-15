#ifndef ABILITY_GO_BRIDGE_H
#define ABILITY_GO_BRIDGE_H
#include "shaping.h"
#include <oh_ability.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
  int window_id;
  int kind, width, height, action, id, button, code, down, count, focused,
      touch, dark, start, end, command, precise;
  double scale, x, y, origin_x, origin_y, pointer_x, pointer_y, screen_x,
      screen_y;
  int operation, result;
  int drag_has_global;
  double drag_global_x, drag_global_y;
  int64_t node_id;
  const char *text, *uris, *argument;
  const OHAbility_DragEntry *drag_entries;
  size_t drag_entry_count;
} OGEvent;
typedef struct {
  double width, ascent, descent;
} OGTextMetrics;
int og_wake(void);
int og_metrics(int *width, int *height, double *scale);
int og_metrics_for(uint32_t window_id, int *width, int *height, int *x, int *y,
                   double *scale);
int og_window_surface_ready(uint32_t window_id);
OHNativeWindow *og_lock_window_for(uint32_t window_id);
typedef OHAbility_SubWindowOptions OGSubWindow;
int og_create_sub_window(OGSubWindow options, bool has_display,
                         uint64_t display_id, uint32_t *out_window_id,
                         char *err, size_t err_cap);
int og_measure(const char *text, OGStyle style, OGTextMetrics *out);
int og_raster(const char *text, OGStyle style, double scale,
              unsigned char *pixels, int width, int height);
void og_log(const char *text);
int og_register(napi_env env, napi_value exports);
int og_gl_begin_window(uint32_t window_id, uint64_t generation, int w, int h,
                       double pixel_scale);
int og_gl_end(int present);
int og_gl_begin_resources(void);
void og_gl_detach_locked(void);
void og_gl_detach_window_locked(uint32_t window_id);
void og_gl_shutdown(void);
const char *og_gl_info(void);
const char *og_gl_error(void);
uint64_t og_gl_presents(void);
uint64_t og_gl_draws(void);
int og_is_application_thread(void);
uintptr_t og_gl_proc(const char *name);
uintptr_t og_gl_context(void);

napi_value og_set_exit_handler(napi_env, napi_callback_info);
int og_terminate(void);
napi_value og_set_surface_origin(napi_env, napi_callback_info);
void og_surface_origin(double *x, double *y);
#endif
