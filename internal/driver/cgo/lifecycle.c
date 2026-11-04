//go:build openharmony && cgo

#include "bridge.h"
#include <math.h>
#include <stdatomic.h>

static napi_env exit_env;
static napi_ref exit_handler;
static atomic_int exit_ready;

static void cleanup_exit(void *data) {
  (void)data;
  atomic_store(&exit_ready, 0);
  if (exit_handler && exit_env)
    napi_delete_reference(exit_env, exit_handler);
  exit_handler = NULL;
  exit_env = NULL;
}
napi_value og_set_exit_handler(napi_env env, napi_callback_info info) {
  size_t argc = 1;
  napi_value callback = NULL;
  napi_get_cb_info(env, info, &argc, &callback, NULL, NULL);
  napi_valuetype type = napi_undefined;
  if (callback)
    napi_typeof(env, callback, &type);
  if (argc != 1 || type != napi_function) {
    napi_throw_type_error(env, NULL, "exit handler must be a function");
    return NULL;
  }
  if (exit_env && exit_env != env) {
    napi_throw_error(env, NULL, "host belongs to another environment");
    return NULL;
  }
  if (!exit_env)
    napi_add_env_cleanup_hook(env, cleanup_exit, NULL);
  atomic_store(&exit_ready, 0);
  if (exit_handler)
    napi_delete_reference(env, exit_handler);
  exit_env = env;
  napi_create_reference(env, callback, 1, &exit_handler);
  atomic_store(&exit_ready, 1);
  napi_value out;
  napi_get_undefined(env, &out);
  return out;
}
static void quit_on_main(napi_env env, int status, void *data) {
  (void)data;
  if (!env || status != OH_ABILITY_ERROR_OK || exit_env != env || !exit_handler)
    return;
  napi_value callback, global, result;
  if (napi_get_reference_value(env, exit_handler, &callback) != napi_ok ||
      napi_get_global(env, &global) != napi_ok)
    return;
  napi_call_function(env, global, callback, 0, NULL, &result);
}
int og_terminate(void) {
  if (!atomic_load(&exit_ready))
    return OH_ABILITY_ERROR_NOT_READY;
  return OHAbility_WithMainThread(quit_on_main, NULL);
}

static _Atomic double surface_window_x, surface_window_y;
static atomic_int origin_configured;
void og_surface_origin(double *x, double *y) {
  OHAbility_Rect window = {0};
  OHAbility_GetWindowRect(&window);
  *x = window.left + atomic_load(&surface_window_x);
  *y = window.top + atomic_load(&surface_window_y);
}
napi_value og_set_surface_origin(napi_env env, napi_callback_info info) {
  size_t argc = 2;
  napi_value args[2] = {0};
  double x = 0, y = 0;
  napi_get_cb_info(env, info, &argc, args, NULL, NULL);
  if (argc != 2 || napi_get_value_double(env, args[0], &x) != napi_ok ||
      napi_get_value_double(env, args[1], &y) != napi_ok || !isfinite(x) ||
      !isfinite(y)) {
    napi_throw_type_error(
        env, NULL,
        "surface screen origin requires two finite pixel coordinates");
    return NULL;
  }
  OHAbility_Rect window = {0};
  OHAbility_GetWindowRect(&window);
  double relative_x = x - window.left, relative_y = y - window.top;
  if (!atomic_load(&origin_configured) ||
      relative_x != atomic_load(&surface_window_x) ||
      relative_y != atomic_load(&surface_window_y)) {
    atomic_store(&surface_window_x, relative_x);
    atomic_store(&surface_window_y, relative_y);
    atomic_store(&origin_configured, 1);
    OHAbility_Event event = {.kind = OH_ABILITY_EVENT_SURFACE_POSITION_CHANGED};
    OHAbility_PostEvent(&event);
  }
  napi_value out;
  napi_get_undefined(env, &out);
  return out;
}
