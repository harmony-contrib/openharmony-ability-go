//go:build openharmony && cgo

#include "extras.h"
#include <stdlib.h>

extern void GoAbilityPluginResult(uint64_t, int, int, char *, char *);
extern void GoAbilityPluginTitleButtonRect(uint64_t, int, int32_t, int32_t,
                                           int32_t, int32_t, char *);
extern void GoAbilityPluginLocaleRegion(uint64_t, int, char *, char *, int32_t,
                                        int32_t, char *);
extern void GoAbilityPluginPackageInfo(uint64_t, int, char *, char *, char *,
                                       char *);
extern void GoAbilityPluginNetworkStatus(uint64_t, int, bool, bool, char *);
extern void GoAbilityPluginPowerStatus(uint64_t, int, bool, bool, char *);

static void trash_item_done(int s, const OHAbility_TrashItemResponse *r,
                            const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL,
                        (char *)(r ? r->trashed_uri : NULL), (char *)e);
}
int og_files_trash_item(uint64_t token, const char *path) {
  OHAbility_TrashItemRequest r = {.path = path};
  return OHAbility_Files_TrashItem(&r, NULL, trash_item_done,
                                   (void *)(uintptr_t)token);
}

static void file_icon_done(int s, const OHAbility_FileIconResponse *r,
                           const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL,
                        (char *)(r ? r->png_base64 : NULL), (char *)e);
}
int og_files_file_icon(uint64_t token,
                       const OHAbility_FileIconRequest *request) {
  return OHAbility_Files_GetFileIcon(request, NULL, file_icon_done,
                                     (void *)(uintptr_t)token);
}

static void window_extra_done(int s, const OHAbility_WindowAcknowledgement *r,
                              const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_window_set_privacy_mode(uint64_t token, int64_t window_id,
                               bool enabled) {
  OHAbility_WindowPrivacyRequest r = {.window_id = window_id,
                                      .enabled = enabled};
  return OHAbility_Window_SetPrivacyMode(&r, NULL, window_extra_done,
                                         (void *)(uintptr_t)token);
}
int og_window_set_shadow_radius(uint64_t token, int64_t window_id, bool enabled,
                                double radius) {
  OHAbility_WindowShadowRequest r = {
      .window_id = window_id, .enabled = enabled, .radius = radius};
  return OHAbility_Window_SetShadow(&r, NULL, window_extra_done,
                                    (void *)(uintptr_t)token);
}
static void
title_button_rect_done(int s, const OHAbility_WindowTitleButtonRectResponse *r,
                       const char *e, void *u) {
  GoAbilityPluginTitleButtonRect((uintptr_t)u, s, r ? r->right : 0,
                                 r ? r->top : 0, r ? r->width : 0,
                                 r ? r->height : 0, (char *)e);
}
int og_window_get_title_button_rect(uint64_t token, int64_t window_id) {
  OHAbility_WindowIdRequest r = {.window_id = window_id};
  return OHAbility_Window_GetTitleButtonRect(&r, NULL, title_button_rect_done,
                                             (void *)(uintptr_t)token);
}
int og_window_set_input_region(
    uint64_t token, const OHAbility_WindowInputRegionRequest *request) {
  return OHAbility_Window_SetInputRegion(request, NULL, window_extra_done,
                                         (void *)(uintptr_t)token);
}
int og_window_set_blur(uint64_t token, int64_t window_id, double radius) {
  OHAbility_WindowBlurRequest r = {.window_id = window_id, .radius = radius};
  return OHAbility_Window_SetBlur(&r, NULL, window_extra_done,
                                  (void *)(uintptr_t)token);
}

static void locale_region_done(int s,
                               const OHAbility_GetLocaleRegionResponse *r,
                               const char *e, void *u) {
  GoAbilityPluginLocaleRegion((uintptr_t)u, s, (char *)(r ? r->locale : NULL),
                              (char *)(r ? r->app_preferred_language : NULL),
                              r ? r->first_weekday : 0, r ? r->hour_cycle : 0,
                              (char *)e);
}
int og_system_get_locale_region(uint64_t token) {
  OHAbility_GetLocaleRegionRequest r = {0};
  return OHAbility_SystemState_GetLocaleRegion(&r, NULL, locale_region_done,
                                               (void *)(uintptr_t)token);
}

static void app_lang_done(int s,
                          const OHAbility_SetAppPreferredLanguageResponse *r,
                          const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->kept, NULL, (char *)e);
}
int og_system_set_app_preferred_language(uint64_t token, const char *tag) {
  OHAbility_SetAppPreferredLanguageRequest r = {.tag = tag};
  return OHAbility_SystemState_SetAppPreferredLanguage(
      &r, NULL, app_lang_done, (void *)(uintptr_t)token);
}

static void package_info_done(int s, const OHAbility_GetPackageInfoResponse *r,
                              const char *e, void *u) {
  GoAbilityPluginPackageInfo(
      (uintptr_t)u, s, (char *)(r ? r->identifier : NULL),
      (char *)(r ? r->name : NULL), (char *)(r ? r->version : NULL), (char *)e);
}
int og_system_get_package_info(uint64_t token) {
  OHAbility_GetPackageInfoRequest r = {0};
  return OHAbility_SystemState_GetPackageInfo(&r, NULL, package_info_done,
                                              (void *)(uintptr_t)token);
}

static void network_status_done(int s,
                                const OHAbility_GetNetworkStatusResponse *r,
                                const char *e, void *u) {
  GoAbilityPluginNetworkStatus((uintptr_t)u, s, r && r->online, r && r->metered,
                               (char *)e);
}
int og_system_get_network_status(uint64_t token) {
  OHAbility_GetNetworkStatusRequest r = {0};
  return OHAbility_SystemState_GetNetworkStatus(&r, NULL, network_status_done,
                                                (void *)(uintptr_t)token);
}

static void power_status_done(int s, const OHAbility_GetPowerStatusResponse *r,
                              const char *e, void *u) {
  GoAbilityPluginPowerStatus((uintptr_t)u, s, r && r->on_battery,
                             r && r->has_battery, (char *)e);
}
int og_system_get_power_status(uint64_t token) {
  OHAbility_GetPowerStatusRequest r = {0};
  return OHAbility_SystemState_GetPowerStatus(&r, NULL, power_status_done,
                                              (void *)(uintptr_t)token);
}

static void suspend_req_done(int s, const OHAbility_SuspendDelayResponse *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->id && r->id[0],
                        (char *)(r ? r->id : NULL), (char *)e);
}
int og_system_request_suspend_delay(uint64_t token, const char *reason) {
  OHAbility_SuspendDelayRequest r = {.reason = reason};
  return OHAbility_SystemState_RequestSuspendDelay(&r, NULL, suspend_req_done,
                                                   (void *)(uintptr_t)token);
}

static void suspend_cancel_done(int s,
                                const OHAbility_CancelSuspendDelayResponse *r,
                                const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_system_cancel_suspend_delay(uint64_t token, const char *id) {
  OHAbility_CancelSuspendDelayRequest r = {.id = id};
  return OHAbility_SystemState_CancelSuspendDelay(&r, NULL, suspend_cancel_done,
                                                  (void *)(uintptr_t)token);
}

static void now_playing_done(int s, const OHAbility_SetNowPlayingResponse *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_system_set_now_playing(uint64_t token,
                              const OHAbility_SetNowPlayingRequest *request) {
  return OHAbility_SystemState_SetNowPlaying(request, NULL, now_playing_done,
                                             (void *)(uintptr_t)token);
}
