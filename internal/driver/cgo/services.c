//go:build openharmony && cgo

#include "services.h"
#include <stdlib.h>
#include <string.h>
extern void GoAbilityPluginResult(uint64_t, int, int, char *, char *);
extern void GoAbilityPluginNumber(uint64_t, int, double, char *);
extern int GoAbilityWebViewPointer(char *, double, double, int, uint32_t);
extern int GoAbilityServiceEvent(int, char *, char *, char *, int);
static void og_Accessibility_GetFontScale_done(
    int s, const OHAbility_AccessibilityGetFontScaleResponse *r, const char *e,
    void *u) {
  GoAbilityPluginNumber((uintptr_t)u, s, r ? r->font_scale : 0, (char *)e);
}
int og_Accessibility_GetFontScale(
    uint64_t t, const OHAbility_AccessibilityGetFontScaleRequest *r) {
  return OHAbility_Accessibility_GetFontScale(
      r, NULL, og_Accessibility_GetFontScale_done, (void *)(uintptr_t)t);
}
static void og_Accessibility_IsOpenAccessibility_done(
    int s, const OHAbility_AccessibilityIsOpenResponse *r, const char *e,
    void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->enabled, NULL, (char *)e);
}
int og_Accessibility_IsOpenAccessibility(
    uint64_t t, const OHAbility_AccessibilityIsOpenRequest *r) {
  return OHAbility_Accessibility_IsOpenAccessibility(
      r, NULL, og_Accessibility_IsOpenAccessibility_done, (void *)(uintptr_t)t);
}
static void og_Accessibility_IsTouchExploreEnabled_done(
    int s, const OHAbility_AccessibilityIsTouchExploreResponse *r,
    const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->enabled, NULL, (char *)e);
}
int og_Accessibility_IsTouchExploreEnabled(
    uint64_t t, const OHAbility_AccessibilityIsTouchExploreRequest *r) {
  return OHAbility_Accessibility_IsTouchExploreEnabled(
      r, NULL, og_Accessibility_IsTouchExploreEnabled_done,
      (void *)(uintptr_t)t);
}
static void og_Accessibility_SubscribeStateChange_done(
    int s, const OHAbility_AccessibilitySubscribeResponse *r, const char *e,
    void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Accessibility_SubscribeStateChange(
    uint64_t t, const OHAbility_AccessibilitySubscribeRequest *r) {
  return OHAbility_Accessibility_SubscribeStateChange(
      r, NULL, og_Accessibility_SubscribeStateChange_done,
      (void *)(uintptr_t)t);
}
static void
og_Autostart_Enable_done(int s, const OHAbility_AutostartAcknowledgement *r,
                         const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Autostart_Enable(uint64_t t, const OHAbility_AutostartEnableRequest *r) {
  return OHAbility_Autostart_Enable(r, NULL, og_Autostart_Enable_done,
                                    (void *)(uintptr_t)t);
}
static void
og_Autostart_Disable_done(int s, const OHAbility_AutostartAcknowledgement *r,
                          const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Autostart_Disable(uint64_t t,
                         const OHAbility_AutostartDisableRequest *r) {
  return OHAbility_Autostart_Disable(r, NULL, og_Autostart_Disable_done,
                                     (void *)(uintptr_t)t);
}
static void
og_Autostart_IsEnabled_done(int s,
                            const OHAbility_AutostartIsEnabledResponse *r,
                            const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->enabled, NULL, (char *)e);
}
int og_Autostart_IsEnabled(uint64_t t,
                           const OHAbility_AutostartIsEnabledRequest *r) {
  return OHAbility_Autostart_IsEnabled(r, NULL, og_Autostart_IsEnabled_done,
                                       (void *)(uintptr_t)t);
}
static void
og_DeepLink_GetInitialUri_done(int s, const OHAbility_DeepLinkGetUriResponse *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL, (char *)(r ? r->uri : NULL),
                        (char *)e);
}
int og_DeepLink_GetInitialUri(uint64_t t,
                              const OHAbility_DeepLinkGetUriRequest *r) {
  return OHAbility_DeepLink_GetInitialUri(
      r, NULL, og_DeepLink_GetInitialUri_done, (void *)(uintptr_t)t);
}
static void
og_DeepLink_GetLatestUri_done(int s, const OHAbility_DeepLinkGetUriResponse *r,
                              const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL, (char *)(r ? r->uri : NULL),
                        (char *)e);
}
int og_DeepLink_GetLatestUri(uint64_t t,
                             const OHAbility_DeepLinkGetUriRequest *r) {
  return OHAbility_DeepLink_GetLatestUri(r, NULL, og_DeepLink_GetLatestUri_done,
                                         (void *)(uintptr_t)t);
}
static void og_GlobalShortcut_Register_done(
    int s, const OHAbility_ShortcutAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_GlobalShortcut_Register(uint64_t t,
                               const OHAbility_ShortcutRegisterRequest *r) {
  return OHAbility_GlobalShortcut_Register(
      r, NULL, og_GlobalShortcut_Register_done, (void *)(uintptr_t)t);
}
static void og_GlobalShortcut_Unregister_done(
    int s, const OHAbility_ShortcutAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_GlobalShortcut_Unregister(uint64_t t,
                                 const OHAbility_ShortcutUnregisterRequest *r) {
  return OHAbility_GlobalShortcut_Unregister(
      r, NULL, og_GlobalShortcut_Unregister_done, (void *)(uintptr_t)t);
}
static void og_GlobalShortcut_UnregisterAll_done(
    int s, const OHAbility_ShortcutAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_GlobalShortcut_UnregisterAll(
    uint64_t t, const OHAbility_ShortcutUnregisterAllRequest *r) {
  return OHAbility_GlobalShortcut_UnregisterAll(
      r, NULL, og_GlobalShortcut_UnregisterAll_done, (void *)(uintptr_t)t);
}
static void og_Menu_SetMenubarItems_done(int s,
                                         const OHAbility_MenuAcknowledgement *r,
                                         const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Menu_SetMenubarItems(uint64_t t,
                            const OHAbility_MenuSetMenubarItemsRequest *r) {
  return OHAbility_Menu_SetMenubarItems(r, NULL, og_Menu_SetMenubarItems_done,
                                        (void *)(uintptr_t)t);
}
static void
og_Menu_SetMenubarVisible_done(int s, const OHAbility_MenuAcknowledgement *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Menu_SetMenubarVisible(uint64_t t,
                              const OHAbility_MenuSetVisibleRequest *r) {
  return OHAbility_Menu_SetMenubarVisible(
      r, NULL, og_Menu_SetMenubarVisible_done, (void *)(uintptr_t)t);
}
static void og_Menu_PopupItems_done(int s,
                                    const OHAbility_MenuAcknowledgement *r,
                                    const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Menu_PopupItems(uint64_t t, const OHAbility_MenuPopupItemsRequest *r) {
  return OHAbility_Menu_PopupItems(r, NULL, og_Menu_PopupItems_done,
                                   (void *)(uintptr_t)t);
}
static void
og_Menu_ExecutePredefined_done(int s, const OHAbility_MenuAcknowledgement *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Menu_ExecutePredefined(uint64_t t,
                              const OHAbility_MenuPredefinedRequest *r) {
  return OHAbility_Menu_ExecutePredefined(
      r, NULL, og_Menu_ExecutePredefined_done, (void *)(uintptr_t)t);
}
static void
og_Statusbar_AddItems_done(int s, const OHAbility_StatusBarAcknowledgement *r,
                           const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Statusbar_AddItems(uint64_t t,
                          const OHAbility_StatusBarAddItemsRequest *r) {
  return OHAbility_Statusbar_AddItems(r, NULL, og_Statusbar_AddItems_done,
                                      (void *)(uintptr_t)t);
}
static void
og_Statusbar_UpdateIcon_done(int s, const OHAbility_StatusBarAcknowledgement *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Statusbar_UpdateIcon(uint64_t t,
                            const OHAbility_StatusBarUpdateIconRequest *r) {
  return OHAbility_Statusbar_UpdateIcon(r, NULL, og_Statusbar_UpdateIcon_done,
                                        (void *)(uintptr_t)t);
}
static void
og_Statusbar_UpdateTips_done(int s, const OHAbility_StatusBarAcknowledgement *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Statusbar_UpdateTips(uint64_t t,
                            const OHAbility_StatusBarUpdateTipsRequest *r) {
  return OHAbility_Statusbar_UpdateTips(r, NULL, og_Statusbar_UpdateTips_done,
                                        (void *)(uintptr_t)t);
}
static void
og_Statusbar_UpdateMenuItems_done(int s,
                                  const OHAbility_StatusBarAcknowledgement *r,
                                  const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Statusbar_UpdateMenuItems(
    uint64_t t, const OHAbility_StatusBarUpdateMenuItemsRequest *r) {
  return OHAbility_Statusbar_UpdateMenuItems(
      r, NULL, og_Statusbar_UpdateMenuItems_done, (void *)(uintptr_t)t);
}
static void
og_Statusbar_Remove_done(int s, const OHAbility_StatusBarAcknowledgement *r,
                         const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Statusbar_Remove(uint64_t t, const OHAbility_StatusBarRemoveRequest *r) {
  return OHAbility_Statusbar_Remove(r, NULL, og_Statusbar_Remove_done,
                                    (void *)(uintptr_t)t);
}
static void og_Webview_Remove_done(int s,
                                   const OHAbility_WebviewAcknowledgement *r,
                                   const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_Remove(uint64_t t, const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_Remove(r, NULL, og_Webview_Remove_done,
                                  (void *)(uintptr_t)t);
}
static void og_Webview_SetBounds_done(int s,
                                      const OHAbility_WebviewAcknowledgement *r,
                                      const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetBounds(uint64_t t,
                         const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SetBounds(r, NULL, og_Webview_SetBounds_done,
                                     (void *)(uintptr_t)t);
}
static void
og_Webview_SetVisible_done(int s, const OHAbility_WebviewAcknowledgement *r,
                           const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetVisible(uint64_t t,
                          const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SetVisible(r, NULL, og_Webview_SetVisible_done,
                                      (void *)(uintptr_t)t);
}
static void og_Webview_LoadUrl_done(int s,
                                    const OHAbility_WebviewAcknowledgement *r,
                                    const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_LoadUrl(uint64_t t,
                       const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_LoadUrl(r, NULL, og_Webview_LoadUrl_done,
                                   (void *)(uintptr_t)t);
}
static void og_Webview_LoadHtml_done(int s,
                                     const OHAbility_WebviewAcknowledgement *r,
                                     const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_LoadHtml(uint64_t t,
                        const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_LoadHtml(r, NULL, og_Webview_LoadHtml_done,
                                    (void *)(uintptr_t)t);
}
static void og_Webview_Reload_done(int s,
                                   const OHAbility_WebviewAcknowledgement *r,
                                   const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_Reload(uint64_t t, const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_Reload(r, NULL, og_Webview_Reload_done,
                                  (void *)(uintptr_t)t);
}
static void og_Webview_SetZoom_done(int s,
                                    const OHAbility_WebviewAcknowledgement *r,
                                    const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetZoom(uint64_t t,
                       const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SetZoom(r, NULL, og_Webview_SetZoom_done,
                                   (void *)(uintptr_t)t);
}
static void og_Webview_SetBackgroundColor_done(
    int s, const OHAbility_WebviewAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetBackgroundColor(uint64_t t,
                                  const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SetBackgroundColor(
      r, NULL, og_Webview_SetBackgroundColor_done, (void *)(uintptr_t)t);
}
static void og_Webview_SetWebDebuggingAccess_done(
    int s, const OHAbility_WebviewAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetWebDebuggingAccess(
    uint64_t t, const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SetWebDebuggingAccess(
      r, NULL, og_Webview_SetWebDebuggingAccess_done, (void *)(uintptr_t)t);
}
static void og_Webview_ClearAllBrowsingData_done(
    int s, const OHAbility_WebviewAcknowledgement *r, const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_ClearAllBrowsingData(
    uint64_t t, const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_ClearAllBrowsingData(
      r, NULL, og_Webview_ClearAllBrowsingData_done, (void *)(uintptr_t)t);
}
static void og_Webview_Create_done(int s,
                                   const OHAbility_WebviewCreateResponse *r,
                                   const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL, (char *)(r ? r->id : NULL),
                        (char *)e);
}
int og_Webview_Create(uint64_t t, const OHAbility_WebviewCreateRequest *r) {
  return OHAbility_Webview_Create(r, NULL, og_Webview_Create_done,
                                  (void *)(uintptr_t)t);
}
static void
og_Webview_EvaluateScript_done(int s, const OHAbility_WebviewScriptResponse *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL,
                        (char *)(r ? r->result : NULL), (char *)e);
}
int og_Webview_EvaluateScript(uint64_t t,
                              const OHAbility_WebviewScriptRequest *r) {
  return OHAbility_Webview_EvaluateScript(
      r, NULL, og_Webview_EvaluateScript_done, (void *)(uintptr_t)t);
}
static void
og_Webview_SetUserAgent_done(int s, const OHAbility_WebviewAcknowledgement *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetUserAgent(uint64_t t,
                            const OHAbility_WebviewUserAgentRequest *r) {
  return OHAbility_Webview_SetUserAgent(r, NULL, og_Webview_SetUserAgent_done,
                                        (void *)(uintptr_t)t);
}
static void og_Webview_Print_done(int s,
                                  const OHAbility_WebviewAcknowledgement *r,
                                  const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_Print(uint64_t t, const OHAbility_WebviewPrintRequest *r) {
  return OHAbility_Webview_Print(r, NULL, og_Webview_Print_done,
                                 (void *)(uintptr_t)t);
}
static void og_Webview_CreatePdf_done(int s,
                                      const OHAbility_WebviewPrintResponse *r,
                                      const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->success, NULL, (char *)e);
}
int og_Webview_CreatePdf(uint64_t t, const OHAbility_WebviewPrintRequest *r) {
  return OHAbility_Webview_CreatePdf(r, NULL, og_Webview_CreatePdf_done,
                                     (void *)(uintptr_t)t);
}
static void
og_Webview_CaptureWebview_done(int s, const OHAbility_WebviewCaptureResponse *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL,
                        (char *)(r ? r->png_base64 : NULL), (char *)e);
}
int og_Webview_CaptureWebview(uint64_t t,
                              const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_CaptureWebview(
      r, NULL, og_Webview_CaptureWebview_done, (void *)(uintptr_t)t);
}
static void
og_Webview_CookiesWithUrl_done(int s, const OHAbility_WebviewStringResponse *r,
                               const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r != NULL,
                        (char *)(r ? r->value : NULL), (char *)e);
}
int og_Webview_CookiesWithUrl(uint64_t t,
                              const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_CookiesWithUrl(
      r, NULL, og_Webview_CookiesWithUrl_done, (void *)(uintptr_t)t);
}
static void og_Webview_SetCookie_done(int s,
                                      const OHAbility_WebviewAcknowledgement *r,
                                      const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_SetCookie(uint64_t t,
                         const OHAbility_WebviewSetCookieRequest *r) {
  return OHAbility_Webview_SetCookie(r, NULL, og_Webview_SetCookie_done,
                                     (void *)(uintptr_t)t);
}

static void accessibility_changed(
    const OHAbility_AccessibilityStateChangedEvent *r,
    OHAbility_Accessibility_AccessibilityStateChangedReply reply, void *ctx,
    void *u) {
  (void)u;
  OHAbility_AccessibilityEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(1, NULL, NULL, NULL, r->enabled) != 0};
  (void)reply(&out, ctx);
}
static void menu_click(const OHAbility_MenuClickEvent *r,
                       OHAbility_Menu_MenuClickReply reply, void *ctx,
                       void *u) {
  (void)u;
  bool ok = GoAbilityServiceEvent(2, (char *)r->menu_id, NULL, NULL, 0) != 0;
  (void)reply(&ok, ctx);
}
static void menu_open(const OHAbility_MenuOpenEvent *r,
                      OHAbility_Menu_MenuOpenReply reply, void *ctx, void *u) {
  (void)u;
  bool ok = GoAbilityServiceEvent(3, (char *)r->window_id, NULL, NULL, 0) != 0;
  (void)reply(&ok, ctx);
}
static void status_icon(const OHAbility_StatusBarIconClickEvent *r,
                        OHAbility_Statusbar_IconClickReply reply, void *ctx,
                        void *u) {
  (void)u;
  (void)r;
  bool ok = GoAbilityServiceEvent(4, NULL, NULL, NULL, 0) != 0;
  (void)reply(&ok, ctx);
}
static void status_menu(const OHAbility_StatusBarMenuClickEvent *r,
                        OHAbility_Statusbar_MenuClickReply reply, void *ctx,
                        void *u) {
  (void)u;
  bool ok = GoAbilityServiceEvent(5, (char *)r->menu_code, NULL, NULL, 0) != 0;
  (void)reply(&ok, ctx);
}
static void
shortcut_trigger(const OHAbility_ShortcutTriggeredEvent *r,
                 OHAbility_GlobalShortcut_OnShortcutTriggeredReply reply,
                 void *ctx, void *u) {
  (void)u;
  bool ok =
      GoAbilityServiceEvent(6, (char *)r->state, NULL, NULL, (int)r->id) != 0;
  (void)reply(&ok, ctx);
}
static void web_pointer(const OHAbility_WebviewPointerEvent *r,
                        OHAbility_Webview_PointerDownReply reply, void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityWebViewPointer((char *)r->id, r->x, r->y, r->button, r->modifiers) != 0};
  (void)reply(&out, ctx);
}
#define WEB_NOTIFY(name, type, reply_type, kind, field)                        \
  static void name(const type *r, reply_type reply, void *ctx, void *u) {      \
    (void)u;                                                                   \
    OHAbility_WebviewEventAcknowledgement out = {                              \
        .accepted = GoAbilityServiceEvent(kind, (char *)r->id,                 \
                                          (char *)r->field, NULL, 0) != 0};    \
    (void)reply(&out, ctx);                                                    \
  }
WEB_NOTIFY(web_begin, OHAbility_WebviewPageEvent,
           OHAbility_Webview_PageBeginReply, 10, url)
WEB_NOTIFY(web_end, OHAbility_WebviewPageEvent, OHAbility_Webview_PageEndReply,
           11, url)
WEB_NOTIFY(web_title, OHAbility_WebviewTitleChangeEvent,
           OHAbility_Webview_TitleChangeReply, 12, title)
static void web_navigation(const OHAbility_WebviewNavigationRequest *r,
                           OHAbility_Webview_NavigationRequestReply reply,
                           void *ctx, void *u) {
  (void)u;
  (void)GoAbilityServiceEvent(13, (char *)r->id, (char *)r->url, NULL, 0);
  OHAbility_WebviewNavigationResponse out = {0};
  (void)reply(&out, ctx);
}
static void web_new_window(const OHAbility_WebviewNewWindowRequest *r,
                           OHAbility_Webview_NewWindowRequestReply reply,
                           void *ctx, void *u) {
  (void)u;
  (void)GoAbilityServiceEvent(14, (char *)r->id, (char *)r->target_url, NULL,
                              0);
  OHAbility_WebviewNewWindowResponse out = {0};
  (void)reply(&out, ctx);
}
static void web_download_start(const OHAbility_WebviewDownloadStartRequest *r,
                               OHAbility_Webview_DownloadStartReply reply,
                               void *ctx, void *u) {
  (void)u;
  (void)GoAbilityServiceEvent(15, (char *)r->id, (char *)r->url, NULL, 0);
  OHAbility_WebviewDownloadStartResponse out = {0};
  (void)reply(&out, ctx);
}
static void web_download_end(const OHAbility_WebviewDownloadEndEvent *r,
                             OHAbility_Webview_DownloadEndReply reply,
                             void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(16, (char *)r->id, (char *)r->url,
                                        (char *)r->temp_path, r->success) != 0};
  (void)reply(&out, ctx);
}
static void web_print(const OHAbility_WebviewPrintStateEvent *r,
                      OHAbility_Webview_PrintStateReply reply, void *ctx,
                      void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(17, (char *)r->id, (char *)r->state,
                                        (char *)r->error, 0) != 0};
  (void)reply(&out, ctx);
}
static void accessibility_subscriptions(
    const OHAbility_AccessibilitySubscriptionsRequest *r,
    OHAbility_Accessibility_SubscriptionsReadyReply reply, void *ctx, void *u) {
  (void)r;
  (void)u;
  const char *ids[] = {"default"};
  OHAbility_AccessibilitySubscriptions out = {
      .screen_reader = true, .motion_ids = {.data = ids, .length = 1}};
  (void)reply(&out, ctx);
}
static void
accessibility_motion(const OHAbility_AccessibilityMotionState *r,
                     OHAbility_Accessibility_ReduceMotionChangedReply reply,
                     void *ctx, void *u) {
  (void)u;
  OHAbility_AccessibilityEventAcknowledgement out = {
      .accepted =
          GoAbilityServiceEvent(7, (char *)r->id, NULL, NULL, r->enabled) != 0};
  (void)reply(&out, ctx);
}
int og_services_register(void) {
  OHAbility_Accessibility_Handlers a = {
      .on_accessibility_state_changed = accessibility_changed,
      .on_subscriptions_ready = accessibility_subscriptions,
      .on_reduce_motion_changed = accessibility_motion};
  OHAbility_GlobalShortcut_Handlers g = {.on_on_shortcut_triggered =
                                             shortcut_trigger};
  OHAbility_Menu_Handlers m = {.on_menu_click = menu_click,
                               .on_menu_open = menu_open};
  OHAbility_Statusbar_Handlers s = {.on_icon_click = status_icon,
                                    .on_menu_click = status_menu};
  OHAbility_Webview_Handlers w = {.on_pointer_down = web_pointer,
                                  .on_page_begin = web_begin,
                                  .on_page_end = web_end,
                                  .on_title_change = web_title,
                                  .on_navigation_request = web_navigation,
                                  .on_new_window_request = web_new_window,
                                  .on_download_start = web_download_start,
                                  .on_download_end = web_download_end,
                                  .on_print_state = web_print};
  int rc = OHAbility_Accessibility_RegisterPlugin(&a, NULL);
  if (!rc)
    rc = OHAbility_Autostart_RegisterPlugin(NULL, NULL);
  if (!rc)
    rc = OHAbility_DeepLink_RegisterPlugin(NULL, NULL);
  if (!rc)
    rc = OHAbility_GlobalShortcut_RegisterPlugin(&g, NULL);
  if (!rc)
    rc = OHAbility_Menu_RegisterPlugin(&m, NULL);
  if (!rc)
    rc = OHAbility_Statusbar_RegisterPlugin(&s, NULL);
  if (!rc)
    rc = OHAbility_Webview_RegisterPlugin(&w, NULL);
  if (!rc)
    rc = OHAbility_Permission_RegisterPlugin(NULL, NULL);
  if (!rc)
    rc = OHAbility_Process_RegisterPlugin(NULL, NULL);
  return rc;
}

static void og_Webview_GoBack_done(int s,
                                   const OHAbility_WebviewAcknowledgement *r,
                                   const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_GoBack(uint64_t t, const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_GoBack(r, NULL, og_Webview_GoBack_done,
                                  (void *)(uintptr_t)t);
}

static void og_Webview_GoForward_done(int s,
                                      const OHAbility_WebviewAcknowledgement *r,
                                      const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_GoForward(uint64_t t,
                         const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_GoForward(r, NULL, og_Webview_GoForward_done,
                                     (void *)(uintptr_t)t);
}

static void
og_Webview_StopLoading_done(int s, const OHAbility_WebviewAcknowledgement *r,
                            const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Webview_StopLoading(uint64_t t,
                           const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_StopLoading(r, NULL, og_Webview_StopLoading_done,
                                       (void *)(uintptr_t)t);
}

static void og_Webview_CanGoBack_done(int s,
                                      const OHAbility_WebviewBooleanResponse *r,
                                      const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->value, NULL, (char *)e);
}
int og_Webview_CanGoBack(uint64_t t,
                         const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_CanGoBack(r, NULL, og_Webview_CanGoBack_done,
                                     (void *)(uintptr_t)t);
}

static void
og_Webview_CanGoForward_done(int s, const OHAbility_WebviewBooleanResponse *r,
                             const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->value, NULL, (char *)e);
}
int og_Webview_CanGoForward(uint64_t t,
                            const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_CanGoForward(r, NULL, og_Webview_CanGoForward_done,
                                        (void *)(uintptr_t)t);
}

static void og_Accessibility_AnnounceLive_done(
    int s, const OHAbility_AccessibilityEventAcknowledgement *r, const char *e,
    void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Accessibility_AnnounceLive(
    uint64_t t, const OHAbility_AccessibilityLiveAnnouncement *r) {
  return OHAbility_Accessibility_AnnounceLive(
      r, NULL, og_Accessibility_AnnounceLive_done, (void *)(uintptr_t)t);
}

static void og_Accessibility_ObserveReduceMotion_done(
    int s, const OHAbility_AccessibilityEventAcknowledgement *r, const char *e,
    void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Accessibility_ObserveReduceMotion(
    uint64_t t, const OHAbility_AccessibilityMotionRequest *r) {
  return OHAbility_Accessibility_ObserveReduceMotion(
      r, NULL, og_Accessibility_ObserveReduceMotion_done, (void *)(uintptr_t)t);
}

extern void GoAbilityPermissionResult(uint64_t, int, int32_t *, size_t, char *);
static void permission_done(int s, const OHAbility_PermissionResponsePayload *r,
                            const char *e, void *u) {
  GoAbilityPermissionResult((uintptr_t)u, s,
                            r ? (int32_t *)r->codes.data : NULL,
                            r ? r->codes.length : 0, (char *)e);
}
int og_Permission_Request(uint64_t t,
                          const OHAbility_PermissionRequestPayload *r) {
  return OHAbility_Permission_Request(r, NULL, permission_done,
                                      (void *)(uintptr_t)t);
}
static void process_done(int s, const OHAbility_RestartResponse *r,
                         const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r ? r->code : -1, NULL, (char *)e);
}
int og_Process_Restart(uint64_t t, const OHAbility_RestartRequest *r) {
  return OHAbility_Process_Restart(r, NULL, process_done, (void *)(uintptr_t)t);
}
// Only C-owned memory crosses the main-thread queue. The Go caller keeps its
// C arena alive until completion; N-API values never leave this callback.
typedef struct {
  uint64_t token;
  int op, value;
  OHAbility_DragData data;
  uint32_t window_id;
  const OHAbility_DragEntry *entries;
  size_t count;
} OGDragCall;
static void drag_main(napi_env env, int status, void *data) {
  OGDragCall *c = data;
  if (!status && env) {
    switch (c->op) {
    case 0:
      status = OHAbility_SetDropEnabled(c->value != 0);
      break;
    case 1:
      status = OHAbility_SetDropOperation(c->value);
      break;
    case 2:
      status = OHAbility_StartDragWithEntries(c->window_id, &c->data,
                                              c->entries, c->count);
      break;
    }
  }
  uint64_t token = c->token;
  free(c);
  GoAbilityPluginResult(token, status, 1, NULL, NULL);
}
int og_drag(uint64_t token, int op, int value, const OHAbility_DragData *data) {
  OGDragCall *call = calloc(1, sizeof(*call));
  if (!call)
    return OH_ABILITY_ERROR_BRIDGE;
  call->token = token;
  call->op = op;
  call->value = value;
  if (data)
    call->data = *data;
  int rc = OHAbility_WithMainThread(drag_main, call);
  if (rc)
    free(call);
  return rc;
}

extern void GoAbilityPluginCookies(uint64_t, int, OHAbility_WebviewCookie *,
                                   size_t, char *);
static void cookies_details_done(int status,
                                 const OHAbility_WebviewCookiesResponse *r,
                                 const char *error, void *u) {
  GoAbilityPluginCookies((uintptr_t)u, status,
                         r ? (OHAbility_WebviewCookie *)r->cookies.data : NULL,
                         r ? r->cookies.length : 0, (char *)error);
}
int og_Webview_CookiesDetails(uint64_t token,
                              const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_CookiesDetails(r, NULL, cookies_details_done,
                                          (void *)(uintptr_t)token);
}
int og_Webview_ClearCookies(uint64_t token,
                            const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_ClearCookies(r, NULL, og_Webview_SetUserAgent_done,
                                        (void *)(uintptr_t)token);
}

int og_Webview_SetViewport(uint64_t token,
                           const OHAbility_WebviewViewportRequest *r) {
  return OHAbility_Webview_SetViewport(r, NULL, og_Webview_SetUserAgent_done,
                                       (void *)(uintptr_t)token);
}

int og_drag_entries(uint64_t token, uint32_t window_id,
                    const OHAbility_DragData *data,
                    const OHAbility_DragEntry *entries, size_t count) {
  OGDragCall *call = calloc(1, sizeof(*call));
  if (!call)
    return OH_ABILITY_ERROR_BRIDGE;
  call->token = token;
  call->op = 2;
  call->window_id = window_id;
  call->data = *data;
  call->entries = entries;
  call->count = count;
  int rc = OHAbility_WithMainThread(drag_main, call);
  if (rc)
    free(call);
  return rc;
}

int og_Webview_SetPointerEvents(uint64_t token,
                               const OHAbility_WebviewPointerEventsRequest *r) {
  return OHAbility_Webview_SetPointerEvents(r, NULL, og_Webview_StopLoading_done,
                                           (void *)(uintptr_t)token);
}
int og_Webview_Focus(uint64_t token,
                     const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_Focus(r, NULL, og_Webview_StopLoading_done,
                                 (void *)(uintptr_t)token);
}

int og_Webview_DefaultCookies(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {0};
  return OHAbility_Webview_DefaultCookies(&r, NULL, cookies_details_done,
                                          (void *)(uintptr_t)token);
}
int og_Webview_DefaultClearCookies(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {0};
  return OHAbility_Webview_DefaultClearCookies(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
int og_Webview_DefaultSetCookie(
    uint64_t token, const OHAbility_WebviewDefaultSetCookieRequest *r) {
  return OHAbility_Webview_DefaultSetCookie(
      r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}

int og_Webview_DefaultClearResourceCache(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {0};
  return OHAbility_Webview_DefaultClearResourceCache(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}

int og_Webview_DefaultClearWebStorage(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {0};
  return OHAbility_Webview_DefaultClearWebStorage(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}

int og_Webview_DefaultClearHttpAuth(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {0};
  return OHAbility_Webview_DefaultClearHttpAuth(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
