//go:build openharmony && cgo

#include "plugins.h"
#include "bridge.h"
#include "services.h"
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static atomic_uint_fast64_t og_window_move_pending = 0;
// Window operations run on the serial application executor.
static struct {
  uint32_t id;
  int flags;
  bool used;
} decorations[33];
static int decoration_slot(uint32_t id) {
  int free_slot = -1;
  for (int i = 0; i < 33; i++) {
    if (decorations[i].used && decorations[i].id == id)
      return i;
    if (!decorations[i].used)
      free_slot = i;
  }
  if (free_slot >= 0) {
    decorations[free_slot].used = true;
    decorations[free_slot].id = id;
    decorations[free_slot].flags = 15;
  }
  return free_slot;
}
void og_plugin_window_closed(uint32_t window_id) {
  for (int i = 0; i < 33; i++)
    if (decorations[i].used && decorations[i].id == window_id)
      decorations[i].used = false;
  uint_fast64_t pending = (uint_fast64_t)window_id + 1;
  atomic_compare_exchange_strong(&og_window_move_pending, &pending, 0);
}
int og_create_sub_window(OGSubWindow options, bool has_display,
                         uint64_t display_id, uint32_t *out_window_id,
                         char *err, size_t err_cap) {
  int rc = has_display ? OHAbility_CreateSubWindowOnDisplay(
                             &options, display_id, out_window_id)
                       : OHAbility_CreateSubWindow(&options, out_window_id);
  if (err && err_cap) {
    err[0] = '\0';
    if (rc)
      snprintf(err, err_cap, "create native XComponent window: %d", rc);
  }
  return rc;
}
extern void GoAbilityPluginResult(uint64_t, int, int, char *, char *);
extern void GoAbilityPluginFiles(uint64_t, int, char **, size_t, char *);
extern void GoAbilityPluginDisplays(uint64_t, int, OHAbility_DisplaySnapshot *,
                                    size_t, char *);
static void result(uint64_t token, int status, int value, const char *text,
                   const char *error) {
  GoAbilityPluginResult(token, status, value, (char *)text, (char *)error);
}
static void window_done(int s, const OHAbility_WindowAcknowledgement *r,
                        const char *e, void *u) {
  result((uintptr_t)u, s, r && r->accepted, NULL, e);
}
extern void GoAbilityPluginWindowGeometry(uint64_t, int,
                                          OHAbility_WindowDisplayGeometry *,
                                          char *);
static void window_geometry_done(int s,
                                 const OHAbility_WindowDisplayGeometry *r,
                                 const char *e, void *u) {
  GoAbilityPluginWindowGeometry(
      (uintptr_t)u, s, (OHAbility_WindowDisplayGeometry *)r, (char *)e);
}
int og_plugin_window_geometry(uint64_t token, uint32_t window_id) {
  OHAbility_WindowIdRequest r = {.window_id = window_id};
  return OHAbility_Window_GetGeometryOnDisplay(&r, NULL, window_geometry_done,
                                               (void *)(uintptr_t)token);
}
int og_plugin_window_display_bounds(
    uint64_t token, const OHAbility_WindowDisplayBoundsRequest *r) {
  return OHAbility_Window_SetBoundsOnDisplay(r, NULL, window_done,
                                             (void *)(uintptr_t)token);
}
static void sleep_acquired(int s, const OHAbility_PreventSleepResponse *r,
                           const char *e, void *u) {
  result((uintptr_t)u, s, r && r->id && r->id[0], r ? r->id : NULL, e);
}
static void sleep_released(int s, const OHAbility_ReleaseSleepResponse *r,
                           const char *e, void *u) {
  result((uintptr_t)u, s, r && r->accepted, NULL, e);
}
int og_plugin_prevent_sleep(uint64_t token, const char *reason) {
  OHAbility_PreventSleepRequest request = {.reason = reason};
  return OHAbility_SystemState_PreventSleep(&request, NULL, sleep_acquired,
                                            (void *)(uintptr_t)token);
}
int og_plugin_release_sleep(uint64_t token, const char *id) {
  OHAbility_ReleaseSleepRequest request = {.id = id};
  return OHAbility_SystemState_ReleaseSleep(&request, NULL, sleep_released,
                                            (void *)(uintptr_t)token);
}
static void window_state(int s, const OHAbility_WindowStateResponse *r,
                         const char *e, void *u) {
  result((uintptr_t)u, s, r && r->value, NULL, e);
}
static void url_done(int s, const OHAbility_UrlOpenResponse *r, const char *e,
                     void *u) {
  result((uintptr_t)u, s, r && r->accepted, NULL, e);
}
static void scheme_done(int s, const OHAbility_UrlSchemeResponse *r,
                        const char *e, void *u) {
  result((uintptr_t)u, s, r && r->declared, NULL, e);
}
static void notification_done(int s,
                              const OHAbility_NotificationAcknowledgement *r,
                              const char *e, void *u) {
  result((uintptr_t)u, s, r && r->accepted, NULL, e);
}
static void files_done(int s, const OHAbility_FileDialogResponse *r,
                       const char *e, void *u) {
  GoAbilityPluginFiles((uintptr_t)u, s, r ? (char **)r->files.data : NULL,
                       r ? r->files.length : 0, (char *)e);
}
static void prompt_done(int s, const OHAbility_WindowPromptResponse *r,
                        const char *e, void *u) {
  result((uintptr_t)u, s, r ? (int)r->index : -1, NULL, e);
}
static void displays_done(int s, const OHAbility_GetDisplaysResponse *r,
                          const char *e, void *u) {
  GoAbilityPluginDisplays(
      (uintptr_t)u, s, r ? (OHAbility_DisplaySnapshot *)r->displays.data : NULL,
      r ? r->displays.length : 0, (char *)e);
}
static void code_done(int s, const OHAbility_GetBundleCodeDirResponse *r,
                      const char *e, void *u) {
  result((uintptr_t)u, s, 1, r ? r->path : NULL, e);
}
extern int GoAbilityApplicationReady(void);
static void
window_close_requested(const OHAbility_WindowCloseRequested *request,
                       OHAbility_Window_CloseRequestedReply reply,
                       void *context, void *userdata) {
  (void)userdata;
  OHAbility_WindowCloseResponse response = {0};
  if (request && GoAbilityApplicationReady()) {
    OHAbility_Event event = {.kind = OH_ABILITY_EVENT_BACK_PRESS,
                             .window_id = request->window_id};
    // The framework serial executor decides whether to quit. Do not invoke
    // Go UI code while inside the synchronous N-API window callback.
    response.prevent_close = OHAbility_PostEvent(&event) == OH_ABILITY_ERROR_OK;
  }
  (void)reply(&response, context);
}
static void window_move_requested(const OHAbility_WindowMoveRequested *request,
                                  OHAbility_Window_MoveRequestedReply reply,
                                  void *context, void *userdata) {
  (void)userdata;
  OHAbility_WindowMoveResponse response = {0};
  uint_fast64_t expected = request ? (uint_fast64_t)request->window_id + 1 : 0;
  response.start_moving = request && atomic_compare_exchange_strong(
                                         &og_window_move_pending, &expected, 0);
  (void)reply(&response, context);
}
extern void GoAbilityDisplaysChanged(void);
extern void GoAbilitySystemStateChanged(char *);
extern void GoAbilityMediaCommand(char *, int64_t);
static void
system_state_changed(const OHAbility_SystemStateChangedEvent *request,
                     OHAbility_SystemState_StateChangedReply reply,
                     void *context, void *userdata) {
  (void)userdata;
  if (request && request->kind) {
    if (!strcmp(request->kind, "displays") ||
        !strcmp(request->kind, "available-area")) {
      GoAbilityDisplaysChanged();
    } else {
      GoAbilitySystemStateChanged((char *)request->kind);
    }
  }
  const bool accepted = true;
  (void)reply(&accepted, context);
}
static void
media_command(const OHAbility_MediaCommandEvent *request,
              OHAbility_SystemState_MediaCommandReply reply,
              void *context, void *userdata) {
  (void)userdata;
  if (request && request->command) {
    GoAbilityMediaCommand((char *)request->command, request->position_ms);
  }
  const bool accepted = true;
  (void)reply(&accepted, context);
}
int og_plugins_register(void) {
  int s = 0;
  OHAbility_Window_Handlers window_handlers = {
      .on_close_requested = window_close_requested,
      .on_move_requested = window_move_requested};
  OHAbility_SystemState_Handlers system_handlers = {
      .on_state_changed = system_state_changed,
      .on_media_command = media_command};
  if (!s)
    s = OHAbility_Window_RegisterPlugin(&window_handlers, NULL);
  if (!s)
    s = OHAbility_Files_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_Url_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_Notification_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_SystemState_RegisterPlugin(&system_handlers, NULL);
  if (!s)
    s = OHAbility_AppControl_RegisterPlugin(NULL, NULL);
  if (!s)
    s = og_services_register();
  return s;
}
int og_plugin_window(uint64_t token, uint32_t window_id, int op, int on,
                     int64_t a, int64_t b, int64_t c, int64_t d,
                     const char *text) {
  void *u = (void *)(uintptr_t)token;
  OHAbility_WindowIdRequest id = {.window_id = window_id};
  switch (op) {
  case 0:
    return OHAbility_Window_Show(&id, NULL, window_done, u);
  case 1: {
    if (window_id != 0)
      return OHAbility_Window_Minimize(&id, NULL, window_done, u);
    OHAbility_HideAbilityRequest r = {0};
    OHAbility_HideAbilityResponse out = {0};
    int s = OHAbility_AppControl_HideAbilityFromWorker(&r, &out, NULL);
    result(token, s, out.accepted, NULL, NULL);
    return 0;
  }
  case 2:
    return OHAbility_Window_Focus(&id, NULL, window_done, u);
  case 3:
    return OHAbility_Window_Minimize(&id, NULL, window_done, u);
  case 4:
    return OHAbility_Window_Maximize(&id, NULL, window_done, u);
  case 5:
    return OHAbility_Window_Restore(&id, NULL, window_done, u);
  case 18:
    return OHAbility_Window_RequestUserAttention(&id, NULL, window_done, u);
  case 6: {
    OHAbility_WindowFullscreenRequest r = {.window_id = window_id,
                                           .on = on != 0};
    return OHAbility_Window_SetFullscreen(&r, NULL, window_done, u);
  }
  case 7: {
    OHAbility_WindowTopmostRequest r = {.window_id = window_id,
                                        .topmost = on != 0};
    return OHAbility_Window_SetTopmost(&r, NULL, window_done, u);
  }
  case 8: {
    OHAbility_WindowDraggableRequest r = {.window_id = window_id,
                                          .enable = on != 0};
    return OHAbility_Window_SetDraggable(&r, NULL, window_done, u);
  }
  case 9: {
    OHAbility_WindowFocusableRequest r = {.window_id = window_id,
                                          .focusable = on != 0};
    return OHAbility_Window_SetFocusable(&r, NULL, window_done, u);
  }
  case 10: {
    OHAbility_WindowTouchableRequest r = {.window_id = window_id,
                                          .touchable = on != 0};
    return OHAbility_Window_SetTouchable(&r, NULL, window_done, u);
  }
  case 11: {
    OHAbility_WindowKeepScreenOnRequest r = {.window_id = window_id,
                                             .on = on != 0};
    return OHAbility_Window_SetKeepScreenOn(&r, NULL, window_done, u);
  }
  case 19:
  case 26:
  case 27: {
    OHAbility_WindowDecorationsRequest r = {.window_id = window_id,
                                            .decorations = on != 0};
    return OHAbility_Window_SetDecorations(&r, NULL, window_done, u);
  }
  case 12: {
    OHAbility_WindowMoveRequest r = {.window_id = window_id, .x = a, .y = b};
    return OHAbility_Window_MoveTo(&r, NULL, window_done, u);
  }
  case 13: {
    OHAbility_WindowResizeRequest r = {
        .window_id = window_id, .width = a, .height = b};
    return OHAbility_Window_Resize(&r, NULL, window_done, u);
  }
  case 14: {
    OHAbility_WindowLimitsRequest r = {.window_id = window_id,
                                       .min_width = a,
                                       .min_height = b,
                                       .max_width = c,
                                       .max_height = d};
    return OHAbility_Window_SetLimits(&r, NULL, window_done, u);
  }
  case 15: {
    OHAbility_WindowTitleRequest r = {.window_id = window_id, .title = text};
    return OHAbility_Window_SetTitle(&r, NULL, window_done, u);
  }
  case 16: {
    OHAbility_CursorIconRequest r = {.window_id = window_id,
                                     .style = (int32_t)a};
    return OHAbility_Window_SetCursorIcon(&r, NULL, window_done, u);
  }
  case 17: {
    OHAbility_CursorVisibleRequest r = {.visible = on != 0};
    return OHAbility_Window_SetCursorVisible(&r, NULL, window_done, u);
  }
  case 21: {
    OHAbility_WindowColorRequest r = {.window_id = window_id,
                                      .color = (uint32_t)a};
    return OHAbility_Window_SetBackgroundColor(&r, NULL, window_done, u);
  }
  case 20:
    atomic_store(&og_window_move_pending, (uint_fast64_t)window_id + 1);
    result(token, 0, 1, NULL, NULL);
    return 0;
  case 22:
  case 23:
  case 24:
  case 25: {
    // resizable=8, minimizable=4, maximizable=2, closable=1.
    int bit = 1 << (25 - op);
    int slot = decoration_slot(window_id);
    if (slot < 0)
      return OH_ABILITY_ERROR_NOT_READY;
    int flags = decorations[slot].flags;
    flags = on ? flags | bit : flags & ~bit;
    decorations[slot].flags = flags;
    return OHAbility_Window_SetDecorationFlags(
        &(OHAbility_DecorationFlagsRequest){.window_id = window_id,
                                            .flags = flags},
        NULL, window_done, u);
  }
  case 28:
    if (window_id == 0)
      return OH_ABILITY_ERROR_INVALID_ARG;
    og_plugin_window_closed(window_id);
    return OHAbility_Window_DestroyWindow(&id, NULL, window_done, u);
  default:
    return OH_ABILITY_ERROR_NOT_FOUND;
  }
}
int og_plugin_window_state(uint64_t token, uint32_t window_id, int maximized) {
  OHAbility_WindowIdRequest r = {.window_id = window_id};
  return maximized ? OHAbility_Window_IsMaximized(&r, NULL, window_state,
                                                  (void *)(uintptr_t)token)
                   : OHAbility_Window_IsMinimized(&r, NULL, window_state,
                                                  (void *)(uintptr_t)token);
}
int og_plugin_custom_cursor(uint64_t token, uint32_t window_id,
                            const unsigned char *rgba, size_t len, uint32_t w,
                            uint32_t h, uint32_t x, uint32_t y) {
  OHAbility_CustomCursorRequest r = {.window_id = window_id,
                                     .rgba = {rgba, len},
                                     .width = w,
                                     .height = h,
                                     .hotspot_x = x,
                                     .hotspot_y = y};
  return OHAbility_Window_SetCustomCursor(&r, NULL, window_done,
                                          (void *)(uintptr_t)token);
}
int og_plugin_url(uint64_t token, int op, const char *value) {
  void *u = (void *)(uintptr_t)token;
  switch (op) {
  case 0: {
    OHAbility_UrlOpenRequest r = {.url = value};
    return OHAbility_Url_OpenUrl(&r, NULL, url_done, u);
  }
  case 1: {
    OHAbility_UrlOpenFileRequest r = {.uri = value};
    return OHAbility_Url_OpenFile(&r, NULL, url_done, u);
  }
  case 2: {
    OHAbility_UrlRevealRequest r = {.path = value};
    return OHAbility_Url_RevealInDir(&r, NULL, url_done, u);
  }
  case 3: {
    OHAbility_UrlSchemeRequest r = {.scheme = value};
    return OHAbility_Url_CheckScheme(&r, NULL, scheme_done, u);
  }
  default:
    return OH_ABILITY_ERROR_NOT_FOUND;
  }
}
int og_plugin_files(uint64_t token, const OHAbility_FileDialogOptions *r) {
  return OHAbility_Files_FileDialog(r, NULL, files_done,
                                    (void *)(uintptr_t)token);
}
int og_plugin_prompt(uint64_t token, const OHAbility_WindowPromptRequest *r) {
  return OHAbility_Window_ShowPrompt(r, NULL, prompt_done,
                                     (void *)(uintptr_t)token);
}
int og_plugin_notification(uint64_t token,
                           const OHAbility_ShowNotificationOptionsRequest *r,
                           const char *tag) {
  if (r)
    return OHAbility_Notification_ShowWithOptions(r, NULL, notification_done,
                                                  (void *)(uintptr_t)token);
  OHAbility_DismissNotificationRequest d = {.tag = tag};
  return OHAbility_Notification_Dismiss(&d, NULL, notification_done,
                                        (void *)(uintptr_t)token);
}
int og_plugin_displays(uint64_t token) {
  OHAbility_GetDisplaysRequest r = {0};
  return OHAbility_SystemState_GetDisplays(&r, NULL, displays_done,
                                           (void *)(uintptr_t)token);
}
int og_plugin_code_dir(uint64_t token) {
  OHAbility_GetBundleCodeDirRequest r = {0};
  return OHAbility_SystemState_GetBundleCodeDir(&r, NULL, code_done,
                                                (void *)(uintptr_t)token);
}
int og_plugin_color_mode(int mode) {
  OHAbility_SetColorModeRequest r = {.color_mode = mode};
  OHAbility_SetColorModeResponse out = {0};
  int s = OHAbility_AppControl_SetColorModeFromWorker(&r, &out, NULL);
  return s ? s : (out.accepted ? 0 : OH_ABILITY_ERROR_BRIDGE);
}

int og_plugin_window_icon(uint64_t token, const unsigned char *rgba, size_t len,
                          uint32_t size) {
  OHAbility_WindowIconRequest r = {
      .window_id = 0, .rgba = {rgba, len}, .size = size};
  return OHAbility_Window_SetWindowIcon(&r, NULL, window_done,
                                        (void *)(uintptr_t)token);
}

extern void GoAbilityPluginPromptChoice(uint64_t, int, int, bool, char *);
static void prompt_choice_done(int status,
                               const OHAbility_WindowPromptChoiceResponse *r,
                               const char *error, void *u) {
  GoAbilityPluginPromptChoice((uintptr_t)u, status, r ? (int)r->index : -1,
                              r && r->checked, (char *)error);
}
int og_plugin_prompt_choice(uint64_t token,
                            const OHAbility_WindowPromptChoiceRequest *r) {
  return OHAbility_Window_ShowPromptChoice(r, NULL, prompt_choice_done,
                                           (void *)(uintptr_t)token);
}

static void notification_response_done(int status,
                                       const OHAbility_NotificationResponse *r,
                                       const char *error, void *context) {
  result((uintptr_t)context, status, r && r->matched, r ? r->tag : NULL, error);
}
int og_plugin_notification_response(
    uint64_t token, const OHAbility_NotificationResponseRequest *request) {
  return OHAbility_Notification_ParseResponse(
      request, NULL, notification_response_done, (void *)(uintptr_t)token);
}
int og_plugin_notification_clear(uint64_t token) {
  OHAbility_NotificationEmptyRequest request = {0};
  return OHAbility_Notification_DismissAll(&request, NULL, notification_done,
                                           (void *)(uintptr_t)token);
}

static void proxy_done(int s, const OHAbility_ResolveProxyResponse *r,
                       const char *e, void *u) {
  result((uintptr_t)u, s, 1, r ? r->directives : NULL, e);
}
int og_plugin_resolve_proxy(uint64_t token, const char *url) {
  OHAbility_ResolveProxyRequest r = {.url = url};
  return OHAbility_SystemState_ResolveProxy(&r, NULL, proxy_done,
                                            (void *)(uintptr_t)token);
}
int og_plugin_badge(uint64_t token, uint32_t count) {
  OHAbility_SetBadgeRequest r = {.count = count};
  return OHAbility_Notification_SetBadge(&r, NULL, notification_done,
                                         (void *)(uintptr_t)token);
}

static void languages_done(int s, const OHAbility_PreferredLanguagesResponse *r,
                           const char *e, void *u) {
  GoAbilityPluginFiles((uintptr_t)u, s, r ? (char **)r->languages.data : NULL,
                       r ? r->languages.length : 0, (char *)e);
}
int og_plugin_languages(uint64_t token) {
  OHAbility_PreferredLanguagesRequest r = {0};
  return OHAbility_SystemState_PreferredLanguages(&r, NULL, languages_done,
                                                  (void *)(uintptr_t)token);
}

int og_plugin_notification_avatar(
    uint64_t token, const OHAbility_ShowNotificationAvatarRequest *r) {
  return OHAbility_Notification_ShowWithAvatar(r, NULL, notification_done,
                                               (void *)(uintptr_t)token);
}
int og_plugin_notification_social(
    uint64_t token, const OHAbility_ShowNotificationAvatarRequest *r) {
  return OHAbility_Notification_ShowSocial(r, NULL, notification_done,
                                         (void *)(uintptr_t)token);
}
