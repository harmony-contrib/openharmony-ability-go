//go:build openharmony && cgo

#include "plugins.h"
#include "services.h"
#include <stdatomic.h>
#include <stdlib.h>
static atomic_int og_window_move_pending = 0;
static atomic_int og_decoration_flags = 15;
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
static void window_close_requested(const OHAbility_WindowCloseRequested *request,
                                   OHAbility_Window_CloseRequestedReply reply,
                                   void *context, void *userdata) {
  (void)userdata;
  OHAbility_WindowCloseResponse response = {0};
  if (request->window_id == 0 && GoAbilityApplicationReady()) {
    OHAbility_Event event = {.kind = OH_ABILITY_EVENT_BACK_PRESS};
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
  response.start_moving =
      (request && request->window_id == 0 &&
       atomic_exchange(&og_window_move_pending, 0) != 0);
  (void)reply(&response, context);
}
int og_plugins_register(void) {
  int s = 0;
  OHAbility_Window_Handlers window_handlers = {
      .on_close_requested = window_close_requested,
      .on_move_requested = window_move_requested};
  if (!s)
    s = OHAbility_Window_RegisterPlugin(&window_handlers, NULL);
  if (!s)
    s = OHAbility_Files_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_Url_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_Notification_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_SystemState_RegisterPlugin(NULL, NULL);
  if (!s)
    s = OHAbility_AppControl_RegisterPlugin(NULL, NULL);
  if (!s) s = og_services_register();
  return s;
}
int og_plugin_window(uint64_t token, int op, int on, int64_t a, int64_t b,
                     int64_t c, int64_t d, const char *text) {
  void *u = (void *)(uintptr_t)token;
  OHAbility_WindowIdRequest id = {.window_id = 0};
  switch (op) {
  case 0:
    return OHAbility_Window_Show(&id, NULL, window_done, u);
  case 1: {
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
    OHAbility_WindowFullscreenRequest r = {.window_id = 0, .on = on != 0};
    return OHAbility_Window_SetFullscreen(&r, NULL, window_done, u);
  }
  case 7: {
    OHAbility_WindowTopmostRequest r = {.window_id = 0, .topmost = on != 0};
    return OHAbility_Window_SetTopmost(&r, NULL, window_done, u);
  }
  case 8: {
    OHAbility_WindowDraggableRequest r = {.window_id = 0, .enable = on != 0};
    return OHAbility_Window_SetDraggable(&r, NULL, window_done, u);
  }
  case 9: {
    OHAbility_WindowFocusableRequest r = {.window_id = 0, .focusable = on != 0};
    return OHAbility_Window_SetFocusable(&r, NULL, window_done, u);
  }
  case 10: {
    OHAbility_WindowTouchableRequest r = {.window_id = 0, .touchable = on != 0};
    return OHAbility_Window_SetTouchable(&r, NULL, window_done, u);
  }
  case 11: {
    OHAbility_WindowKeepScreenOnRequest r = {.window_id = 0, .on = on != 0};
    return OHAbility_Window_SetKeepScreenOn(&r, NULL, window_done, u);
  }
  case 19:
  case 26:
  case 27: {
    OHAbility_WindowDecorationsRequest r = {.window_id = 0,
                                            .decorations = on != 0};
    return OHAbility_Window_SetDecorations(&r, NULL, window_done, u);
  }
  case 12: {
    OHAbility_WindowMoveRequest r = {.window_id = 0, .x = a, .y = b};
    return OHAbility_Window_MoveTo(&r, NULL, window_done, u);
  }
  case 13: {
    OHAbility_WindowResizeRequest r = {.window_id = 0, .width = a, .height = b};
    return OHAbility_Window_Resize(&r, NULL, window_done, u);
  }
  case 14: {
    OHAbility_WindowLimitsRequest r = {.window_id = 0,
                                       .min_width = a,
                                       .min_height = b,
                                       .max_width = c,
                                       .max_height = d};
    return OHAbility_Window_SetLimits(&r, NULL, window_done, u);
  }
  case 15: {
    OHAbility_WindowTitleRequest r = {.window_id = 0, .title = text};
    return OHAbility_Window_SetTitle(&r, NULL, window_done, u);
  }
  case 16: {
    OHAbility_CursorIconRequest r = {.window_id = 0, .style = (int32_t)a};
    return OHAbility_Window_SetCursorIcon(&r, NULL, window_done, u);
  }
  case 17: {
    OHAbility_CursorVisibleRequest r = {.visible = on != 0};
    return OHAbility_Window_SetCursorVisible(&r, NULL, window_done, u);
  }
  case 21: {
    OHAbility_WindowColorRequest r = {.window_id = 0, .color = (uint32_t)a};
    return OHAbility_Window_SetBackgroundColor(&r, NULL, window_done, u);
  }
  case 20:
    atomic_store(&og_window_move_pending, 1);
    result(token, 0, 1, NULL, NULL);
    return 0;
  case 22:
  case 23:
  case 24:
  case 25: {
    // resizable=8, minimizable=4, maximizable=2, closable=1.
    int bit = 1 << (25 - op);
    int flags = on != 0 ? atomic_fetch_or(&og_decoration_flags, bit) | bit
                        : atomic_fetch_and(&og_decoration_flags, ~bit) & ~bit;
    return OHAbility_Window_SetDecorationFlags(
        &(OHAbility_DecorationFlagsRequest){.window_id = 0, .flags = flags},
        NULL, window_done, u);
  }
  default:
    return OH_ABILITY_ERROR_NOT_FOUND;
  }
}
int og_plugin_window_state(uint64_t token, int maximized) {
  OHAbility_WindowIdRequest r = {.window_id = 0};
  return maximized ? OHAbility_Window_IsMaximized(&r, NULL, window_state,
                                                  (void *)(uintptr_t)token)
                   : OHAbility_Window_IsMinimized(&r, NULL, window_state,
                                                  (void *)(uintptr_t)token);
}
int og_plugin_custom_cursor(uint64_t token, const unsigned char *rgba,
                            size_t len, uint32_t w, uint32_t h, uint32_t x,
                            uint32_t y) {
  OHAbility_CustomCursorRequest r = {.window_id = 0,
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
                           const OHAbility_ShowNotificationRequest *r,
                           const char *tag) {
  if (r)
    return OHAbility_Notification_Show(r, NULL, notification_done,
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

int og_plugin_window_icon(uint64_t token, const unsigned char *rgba, size_t len, uint32_t size) {
  OHAbility_WindowIconRequest r = {.window_id = 0, .rgba = {rgba, len}, .size = size};
  return OHAbility_Window_SetWindowIcon(&r, NULL, window_done, (void *)(uintptr_t)token);
}
