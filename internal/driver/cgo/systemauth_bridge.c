//go:build openharmony && cgo

#ifndef _POSIX_C_SOURCE
#define _POSIX_C_SOURCE 200809L
#endif

#include "systemauth_bridge.h"
#include <fcntl.h>
#include <napi/native_api.h>
#include <oh_ability.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

extern void GoAbilitySystemAuthMethod(uint64_t token, int method);
extern void GoAbilitySystemAuthResult(uint64_t token, int kind, int code);

enum {
  OH_USER_AUTH_TYPE_PIN = 1,
  OH_USER_AUTH_TYPE_FACE = 2,
  OH_USER_AUTH_TYPE_FINGERPRINT = 4,
  OH_AUTH_TRUST_LEVEL_ATL1 = 10000,
};

enum {
  OH_USER_AUTH_ERR_PERMISSION_DENIED = 201,
  OH_USER_AUTH_SUCCESS = 12500000,
  OH_USER_AUTH_FAIL = 12500001,
  OH_USER_AUTH_GENERAL_ERROR = 12500002,
  OH_USER_AUTH_CANCELED = 12500003,
  OH_USER_AUTH_TIMEOUT = 12500004,
  OH_USER_AUTH_TYPE_NOT_SUPPORT = 12500005,
  OH_USER_AUTH_TRUST_LEVEL_NOT_SUPPORT = 12500006,
  OH_USER_AUTH_BUSY = 12500007,
  OH_USER_AUTH_INVALID_PARAMETERS = 12500008,
  OH_USER_AUTH_LOCKED = 12500009,
  OH_USER_AUTH_NOT_ENROLLED = 12500010,
  OH_USER_AUTH_CANCELED_FROM_WIDGET = 12500011,
  OH_USER_AUTH_PIN_EXPIRED = 12500013,
};

typedef struct OGAuthSession {
  uint64_t token;
  napi_ref instance_ref;
  napi_ref callback_ref;
  bool finished;
  struct OGAuthSession *next;
} OGAuthSession;

/* Main-thread only: touched exclusively inside WithMainThread and N-API
 * callbacks. */
static OGAuthSession *active_sessions = NULL;

static void link_session(OGAuthSession *s) {
  s->next = active_sessions;
  active_sessions = s;
}

static void unlink_session(OGAuthSession *s) {
  OGAuthSession **cur = &active_sessions;
  while (*cur) {
    if (*cur == s) {
      *cur = s->next;
      s->next = NULL;
      return;
    }
    cur = &(*cur)->next;
  }
}

static OGAuthSession *find_session(uint64_t token) {
  for (OGAuthSession *cur = active_sessions; cur; cur = cur->next) {
    if (cur->token == token)
      return cur;
  }
  return NULL;
}

static void clear_exception(napi_env env) {
  bool pending = false;
  if (napi_is_exception_pending(env, &pending) == napi_ok && pending) {
    napi_value ignored = NULL;
    (void)napi_get_and_clear_last_exception(env, &ignored);
  }
}

static bool take_exception_info(napi_env env, int *out_code,
                                bool *out_background) {
  bool pending = false;
  if (napi_is_exception_pending(env, &pending) != napi_ok || !pending)
    return false;
  napi_value exc = NULL;
  if (napi_get_and_clear_last_exception(env, &exc) != napi_ok || !exc)
    return true;
  int32_t code = 0;
  napi_value code_val = NULL;
  if (napi_get_named_property(env, exc, "code", &code_val) == napi_ok &&
      code_val) {
    if (napi_get_value_int32(env, code_val, &code) != napi_ok) {
      double d = 0;
      if (napi_get_value_double(env, code_val, &d) == napi_ok)
        code = (int32_t)d;
    }
  }
  clear_exception(env);

  bool bg = false;
  napi_value msg_val = NULL;
  if (napi_get_named_property(env, exc, "message", &msg_val) == napi_ok &&
      msg_val) {
    char msg[256];
    size_t len = 0;
    if (napi_get_value_string_utf8(env, msg_val, msg, sizeof(msg), &len) ==
        napi_ok) {
      if (strstr(msg, "background") || strstr(msg, "Background"))
        bg = true;
    }
  }
  clear_exception(env);
  if (out_code)
    *out_code = (int)code;
  if (out_background)
    *out_background = bg;
  return true;
}

static int map_ohos_code(int code, bool background) {
  switch (code) {
  case OH_USER_AUTH_SUCCESS:
    return OG_AUTH_RESULT_OK;
  case OH_USER_AUTH_CANCELED:
  case OH_USER_AUTH_CANCELED_FROM_WIDGET:
    return OG_AUTH_RESULT_CANCELED;
  case OH_USER_AUTH_ERR_PERMISSION_DENIED:
    return background ? OG_AUTH_RESULT_FOREGROUND_REQUIRED
                      : OG_AUTH_RESULT_UNAVAILABLE;
  case OH_USER_AUTH_TYPE_NOT_SUPPORT:
  case OH_USER_AUTH_TRUST_LEVEL_NOT_SUPPORT:
  case OH_USER_AUTH_NOT_ENROLLED:
  case OH_USER_AUTH_PIN_EXPIRED:
    return OG_AUTH_RESULT_UNAVAILABLE;
  default:
    return OG_AUTH_RESULT_FAILED;
  }
}

static napi_value load_user_auth_module(napi_env env) {
  napi_value mod = NULL;
  if (napi_load_module_with_info(env, "@ohos.userIAM.userAuth", NULL, &mod) !=
          napi_ok ||
      !mod) {
    clear_exception(env);
    mod = NULL;
    if (napi_load_module(env, "@ohos.userIAM.userAuth", &mod) != napi_ok ||
        !mod) {
      clear_exception(env);
      return NULL;
    }
  }
  napi_valuetype type = napi_undefined;
  if (napi_typeof(env, mod, &type) != napi_ok || type != napi_object) {
    clear_exception(env);
    return NULL;
  }
  bool has_fn = false;
  if (napi_has_named_property(env, mod, "getAvailableStatus", &has_fn) ==
          napi_ok &&
      has_fn) {
    return mod;
  }
  clear_exception(env);
  napi_value def = NULL;
  if (napi_get_named_property(env, mod, "default", &def) == napi_ok && def) {
    if (napi_typeof(env, def, &type) == napi_ok && type == napi_object)
      return def;
  }
  clear_exception(env);
  return mod;
}

static bool call_method(napi_env env, napi_value obj, const char *name,
                        size_t argc, const napi_value *argv, napi_value *out) {
  napi_value fn = NULL;
  if (napi_get_named_property(env, obj, name, &fn) != napi_ok || !fn)
    return false;
  napi_valuetype type = napi_undefined;
  if (napi_typeof(env, fn, &type) != napi_ok || type != napi_function)
    return false;
  napi_value ignored = NULL;
  return napi_call_function(env, obj, fn, argc, argv, out ? out : &ignored) ==
         napi_ok;
}

static bool check_auth_available(napi_env env, napi_value mod,
                                 int32_t auth_type, int32_t trust_level) {
  napi_value args[2] = {NULL, NULL};
  if (napi_create_int32(env, auth_type, &args[0]) != napi_ok ||
      napi_create_int32(env, trust_level, &args[1]) != napi_ok) {
    clear_exception(env);
    return false;
  }
  bool ok = call_method(env, mod, "getAvailableStatus", 2, args, NULL);
  bool pending = false;
  if (napi_is_exception_pending(env, &pending) == napi_ok && pending)
    ok = false;
  clear_exception(env);
  return ok;
}

static void fill_challenge(uint8_t *buf, size_t n, uint64_t token) {
  int fd = open("/dev/urandom", O_RDONLY | O_CLOEXEC);
  size_t got = 0;
  if (fd >= 0) {
    while (got < n) {
      ssize_t r = read(fd, buf + got, n - got);
      if (r <= 0)
        break;
      got += (size_t)r;
    }
    close(fd);
  }
  if (got < n) {
    struct timespec ts = {0};
    clock_gettime(CLOCK_MONOTONIC, &ts);
    uint64_t x = token ^ ((uint64_t)ts.tv_sec << 32) ^ (uint64_t)ts.tv_nsec;
    if (x == 0)
      x = 0x9e3779b97f4a7c15ULL;
    for (size_t i = got; i < n; i++) {
      x ^= x << 13;
      x ^= x >> 7;
      x ^= x << 17;
      buf[i] = (uint8_t)(x & 0xFF);
    }
  }
}

static size_t copy_utf8_title(const char *src, char *dst, size_t max_bytes) {
  if (!src || !src[0]) {
    const char *fallback = "Verify identity";
    size_t len = strlen(fallback);
    if (len > max_bytes)
      len = max_bytes;
    memcpy(dst, fallback, len);
    dst[len] = '\0';
    return len;
  }
  size_t src_len = strlen(src);
  if (src_len <= max_bytes) {
    memcpy(dst, src, src_len + 1);
    return src_len;
  }
  size_t end = max_bytes;
  while (end > 0 && ((unsigned char)src[end] & 0xC0) == 0x80)
    end--;
  if (end == 0)
    return copy_utf8_title(NULL, dst, max_bytes);
  memcpy(dst, src, end);
  dst[end] = '\0';
  return end;
}

static void detach_session(napi_env env, OGAuthSession *s, bool unsub) {
  unlink_session(s);
  s->finished = true;
  if (env && unsub && s->instance_ref && s->callback_ref) {
    napi_value inst = NULL;
    napi_value cb = NULL;
    if (napi_get_reference_value(env, s->instance_ref, &inst) == napi_ok &&
        inst &&
        napi_get_reference_value(env, s->callback_ref, &cb) == napi_ok && cb) {
      napi_value event_name = NULL;
      if (napi_create_string_utf8(env, "result", NAPI_AUTO_LENGTH,
                                  &event_name) == napi_ok) {
        napi_value off_args[2] = {event_name, cb};
        (void)call_method(env, inst, "off", 2, off_args, NULL);
      }
      clear_exception(env);
    }
  }
  if (env && s->callback_ref) {
    (void)napi_delete_reference(env, s->callback_ref);
    s->callback_ref = NULL;
  }
  if (env && s->instance_ref) {
    (void)napi_delete_reference(env, s->instance_ref);
    s->instance_ref = NULL;
  }
}

static void auth_session_finalize(napi_env env, void *finalize_data,
                                  void *finalize_hint) {
  (void)env;
  (void)finalize_hint;
  OGAuthSession *s = finalize_data;
  if (!s)
    return;
  if (!s->finished) {
    unlink_session(s);
    s->finished = true;
    s->instance_ref = NULL;
    s->callback_ref = NULL;
    GoAbilitySystemAuthResult(s->token, OG_AUTH_RESULT_CANCELED,
                              OH_USER_AUTH_CANCELED);
  }
  free(s);
}

static napi_value auth_on_result_cb(napi_env env, napi_callback_info info) {
  napi_value undef = NULL;
  (void)napi_get_undefined(env, &undef);

  size_t argc = 1;
  napi_value argv[1] = {NULL};
  void *data = NULL;
  if (napi_get_cb_info(env, info, &argc, argv, NULL, &data) != napi_ok)
    return undef;

  OGAuthSession *s = data;
  if (!s || s->finished)
    return undef;

  int32_t result_code = OH_USER_AUTH_FAIL;
  if (argc >= 1 && argv[0]) {
    napi_value res_val = NULL;
    if (napi_get_named_property(env, argv[0], "result", &res_val) == napi_ok &&
        res_val) {
      if (napi_get_value_int32(env, res_val, &result_code) != napi_ok) {
        double d = 0;
        if (napi_get_value_double(env, res_val, &d) == napi_ok)
          result_code = (int32_t)d;
      }
    }
    clear_exception(env);
  }

  uint64_t token = s->token;
  detach_session(env, s, true);
  GoAbilitySystemAuthResult(token, map_ohos_code((int)result_code, false),
                            (int)result_code);
  return undef;
}

typedef struct {
  uint64_t token;
} OGAuthMethodReq;

static void auth_method_main(napi_env env, int status, void *data) {
  OGAuthMethodReq *req = data;
  uint64_t token = req->token;
  free(req);

  int method = OG_AUTH_METHOD_UNAVAILABLE;
  if (status == OH_ABILITY_ERROR_OK && env) {
    napi_handle_scope scope = NULL;
    if (napi_open_handle_scope(env, &scope) == napi_ok) {
      napi_value mod = load_user_auth_module(env);
      if (mod) {
        if (check_auth_available(env, mod, OH_USER_AUTH_TYPE_FACE,
                                 OH_AUTH_TRUST_LEVEL_ATL1) ||
            check_auth_available(env, mod, OH_USER_AUTH_TYPE_FINGERPRINT,
                                 OH_AUTH_TRUST_LEVEL_ATL1)) {
          method = OG_AUTH_METHOD_BIOMETRIC;
        } else if (check_auth_available(env, mod, OH_USER_AUTH_TYPE_PIN,
                                        OH_AUTH_TRUST_LEVEL_ATL1)) {
          method = OG_AUTH_METHOD_DEVICE_PASSWORD;
        }
      }
      clear_exception(env);
      (void)napi_close_handle_scope(env, scope);
    }
  }
  GoAbilitySystemAuthMethod(token, method);
}

int og_systemauth_method(uint64_t token) {
  OGAuthMethodReq *req = calloc(1, sizeof(*req));
  if (!req)
    return OH_ABILITY_ERROR_BRIDGE;
  req->token = token;
  int rc = OHAbility_WithMainThread(auth_method_main, req);
  if (rc != OH_ABILITY_ERROR_OK)
    free(req);
  return rc;
}

typedef struct {
  uint64_t token;
  char *reason;
} OGAuthVerifyReq;

static void auth_start_main(napi_env env, int status, void *data) {
  OGAuthVerifyReq *req = data;
  uint64_t token = req->token;
  char title[501];
  size_t title_len = copy_utf8_title(req->reason, title, sizeof(title) - 1);
  free(req->reason);
  free(req);

  if (status != OH_ABILITY_ERROR_OK || !env) {
    GoAbilitySystemAuthResult(token, OG_AUTH_RESULT_UNAVAILABLE, status);
    return;
  }

  napi_handle_scope scope = NULL;
  if (napi_open_handle_scope(env, &scope) != napi_ok) {
    GoAbilitySystemAuthResult(token, OG_AUTH_RESULT_FAILED, 0);
    return;
  }

  int fail_kind = OG_AUTH_RESULT_UNAVAILABLE;
  int fail_code = 0;

  napi_value mod = load_user_auth_module(env);
  if (!mod) {
    goto fail;
  }

  int32_t types[3];
  size_t type_count = 0;
  if (check_auth_available(env, mod, OH_USER_AUTH_TYPE_FACE,
                           OH_AUTH_TRUST_LEVEL_ATL1))
    types[type_count++] = OH_USER_AUTH_TYPE_FACE;
  if (check_auth_available(env, mod, OH_USER_AUTH_TYPE_FINGERPRINT,
                           OH_AUTH_TRUST_LEVEL_ATL1))
    types[type_count++] = OH_USER_AUTH_TYPE_FINGERPRINT;
  if (check_auth_available(env, mod, OH_USER_AUTH_TYPE_PIN,
                           OH_AUTH_TRUST_LEVEL_ATL1))
    types[type_count++] = OH_USER_AUTH_TYPE_PIN;

  if (type_count == 0) {
    fail_kind = OG_AUTH_RESULT_UNAVAILABLE;
    fail_code = OH_USER_AUTH_NOT_ENROLLED;
    goto fail;
  }

  void *challenge_buf = NULL;
  napi_value arraybuf = NULL;
  napi_value challenge = NULL;
  if (napi_create_arraybuffer(env, 16, &challenge_buf, &arraybuf) != napi_ok ||
      !challenge_buf) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }
  fill_challenge((uint8_t *)challenge_buf, 16, token);
  if (napi_create_typedarray(env, napi_uint8_array, 16, arraybuf, 0,
                             &challenge) != napi_ok) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }

  napi_value type_array = NULL;
  if (napi_create_array_with_length(env, type_count, &type_array) != napi_ok) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }
  for (size_t i = 0; i < type_count; i++) {
    napi_value v = NULL;
    if (napi_create_int32(env, types[i], &v) != napi_ok ||
        napi_set_element(env, type_array, (uint32_t)i, v) != napi_ok) {
      fail_kind = OG_AUTH_RESULT_FAILED;
      goto fail;
    }
  }

  napi_value atl = NULL;
  napi_value auth_param = NULL;
  if (napi_create_int32(env, OH_AUTH_TRUST_LEVEL_ATL1, &atl) != napi_ok ||
      napi_create_object(env, &auth_param) != napi_ok ||
      napi_set_named_property(env, auth_param, "challenge", challenge) !=
          napi_ok ||
      napi_set_named_property(env, auth_param, "authType", type_array) !=
          napi_ok ||
      napi_set_named_property(env, auth_param, "authTrustLevel", atl) !=
          napi_ok) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }

  napi_value title_val = NULL;
  napi_value widget_param = NULL;
  if (napi_create_string_utf8(env, title, title_len, &title_val) != napi_ok ||
      napi_create_object(env, &widget_param) != napi_ok ||
      napi_set_named_property(env, widget_param, "title", title_val) !=
          napi_ok) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }

  napi_value get_args[2] = {auth_param, widget_param};
  napi_value instance = NULL;
  if (!call_method(env, mod, "getUserAuthInstance", 2, get_args, &instance) ||
      !instance) {
    bool bg = false;
    int exc_code = 0;
    if (take_exception_info(env, &exc_code, &bg)) {
      fail_kind = map_ohos_code(exc_code, bg);
      fail_code = exc_code;
    } else {
      fail_kind = OG_AUTH_RESULT_UNAVAILABLE;
    }
    goto fail;
  }

  OGAuthSession *s = calloc(1, sizeof(*s));
  if (!s) {
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }
  s->token = token;

  napi_value cb_obj = NULL;
  napi_value on_result_fn = NULL;
  if (napi_create_object(env, &cb_obj) != napi_ok ||
      napi_create_function(env, "onResult", NAPI_AUTO_LENGTH, auth_on_result_cb,
                           s, &on_result_fn) != napi_ok ||
      napi_set_named_property(env, cb_obj, "onResult", on_result_fn) !=
          napi_ok ||
      napi_set_named_property(env, on_result_fn, "__cb", cb_obj) != napi_ok ||
      napi_add_finalizer(env, cb_obj, s, auth_session_finalize, NULL, NULL) !=
          napi_ok) {
    free(s);
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }
  /* From here on, cb_obj's finalizer owns freeing s. */

  if (napi_create_reference(env, instance, 1, &s->instance_ref) != napi_ok ||
      napi_create_reference(env, cb_obj, 1, &s->callback_ref) != napi_ok) {
    detach_session(env, s, false);
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }

  napi_value event_name = NULL;
  if (napi_create_string_utf8(env, "result", NAPI_AUTO_LENGTH, &event_name) !=
      napi_ok) {
    detach_session(env, s, false);
    fail_kind = OG_AUTH_RESULT_FAILED;
    goto fail;
  }
  napi_value on_args[2] = {event_name, cb_obj};
  if (!call_method(env, instance, "on", 2, on_args, NULL)) {
    bool bg = false;
    int exc_code = 0;
    if (take_exception_info(env, &exc_code, &bg)) {
      fail_kind = map_ohos_code(exc_code, bg);
      fail_code = exc_code;
    } else {
      fail_kind = OG_AUTH_RESULT_FAILED;
    }
    detach_session(env, s, false);
    goto fail;
  }

  link_session(s);
  if (!call_method(env, instance, "start", 0, NULL, NULL)) {
    bool bg = false;
    int exc_code = 0;
    if (take_exception_info(env, &exc_code, &bg)) {
      fail_kind = map_ohos_code(exc_code, bg);
      fail_code = exc_code;
    } else {
      fail_kind = OG_AUTH_RESULT_FAILED;
    }
    detach_session(env, s, true);
    goto fail;
  }

  clear_exception(env);
  (void)napi_close_handle_scope(env, scope);
  return;

fail:
  clear_exception(env);
  (void)napi_close_handle_scope(env, scope);
  GoAbilitySystemAuthResult(token, fail_kind, fail_code);
}

int og_systemauth_verify(uint64_t token, const char *reason) {
  OGAuthVerifyReq *req = calloc(1, sizeof(*req));
  if (!req)
    return OH_ABILITY_ERROR_BRIDGE;
  req->token = token;
  if (reason) {
    size_t len = strlen(reason);
    req->reason = malloc(len + 1);
    if (!req->reason) {
      free(req);
      return OH_ABILITY_ERROR_BRIDGE;
    }
    memcpy(req->reason, reason, len + 1);
  }
  int rc = OHAbility_WithMainThread(auth_start_main, req);
  if (rc != OH_ABILITY_ERROR_OK) {
    free(req->reason);
    free(req);
  }
  return rc;
}

typedef struct {
  uint64_t token;
} OGAuthCancelReq;

static void auth_cancel_main(napi_env env, int status, void *data) {
  OGAuthCancelReq *req = data;
  uint64_t token = req->token;
  free(req);

  OGAuthSession *s = find_session(token);
  if (!s || s->finished)
    return;

  if (status != OH_ABILITY_ERROR_OK || !env) {
    unlink_session(s);
    s->finished = true;
    s->instance_ref = NULL;
    s->callback_ref = NULL;
    GoAbilitySystemAuthResult(token, OG_AUTH_RESULT_CANCELED,
                              OH_USER_AUTH_CANCELED);
    return;
  }

  napi_handle_scope scope = NULL;
  if (napi_open_handle_scope(env, &scope) == napi_ok) {
    if (s->instance_ref) {
      napi_value inst = NULL;
      if (napi_get_reference_value(env, s->instance_ref, &inst) == napi_ok &&
          inst) {
        (void)call_method(env, inst, "cancel", 0, NULL, NULL);
        clear_exception(env);
      }
    }
    detach_session(env, s, true);
    clear_exception(env);
    (void)napi_close_handle_scope(env, scope);
  } else {
    unlink_session(s);
    s->finished = true;
  }
  GoAbilitySystemAuthResult(token, OG_AUTH_RESULT_CANCELED,
                            OH_USER_AUTH_CANCELED);
}

int og_systemauth_cancel(uint64_t token) {
  OGAuthCancelReq *req = calloc(1, sizeof(*req));
  if (!req)
    return OH_ABILITY_ERROR_BRIDGE;
  req->token = token;
  int rc = OHAbility_WithMainThread(auth_cancel_main, req);
  if (rc != OH_ABILITY_ERROR_OK)
    free(req);
  return rc;
}
