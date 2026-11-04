#include "bridge.h"
#include "plugins.h"
#include <napi/native_api.h>
static napi_value init(napi_env env, napi_value exports) {
  if (og_plugins_register() || og_register(env, exports)) {
    napi_throw_error(env, NULL, "Ability Go registration failed");
    return NULL;
  }
  return exports;
}
static napi_module module = {
    .nm_version = 1, .nm_register_func = init, .nm_modname = "entry"};
__attribute__((constructor)) static void register_module(void) {
  napi_module_register(&module);
}
