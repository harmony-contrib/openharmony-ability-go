//go:build openharmony && cgo

#include "services.h"
#include <stdlib.h>
#include <string.h>
extern void GoAbilityPluginResult(uint64_t, int, int, char *, char *);
extern void GoAbilityPluginNumber(uint64_t, int, double, char *);
extern int GoAbilityWebViewPointer(char *, double, double, int, uint32_t);
extern int GoAbilityServiceEvent(int, char *, char *, char *, int);
extern int GoAbilityNavigationEvent(int, int64_t, int32_t);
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
static void menu_close(const OHAbility_MenuCloseEvent *r,
                       OHAbility_Menu_MenuCloseReply reply, void *ctx,
                       void *u) {
  (void)u;
  bool ok = GoAbilityServiceEvent(8, (char *)r->window_id, NULL, NULL, 0) != 0;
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
                        OHAbility_Webview_PointerDownReply reply, void *ctx,
                        void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityWebViewPointer((char *)r->id, r->x, r->y, r->button,
                                          r->modifiers) != 0};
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
extern int GoAbilityWebViewWillNavigate(char *, char *);
extern int GoAbilityWebViewNewWindow(char *, char *, bool, bool);
extern int GoAbilityWebViewDownloadStart(char *, char *, char *, char *,
                                         char *);
extern int GoAbilityWebViewLoadError(char *, char *, int32_t, char *);
extern int GoAbilityWebViewKeyEvent(char *, char *, char *, char *, int32_t,
                                    bool, bool, bool, bool, bool);
extern int GoAbilityWebViewDrop(char *, double, double, char **, size_t);
extern int GoAbilityWebViewPermissionRequest(char *, char *, char *, char **,
                                             size_t);
extern int GoAbilityWebViewHTTPAuthRequest(char *, char *, char *, char *);
extern int GoAbilityWebViewSSLError(char *, char *, char *, int32_t, char *,
                                    bool, char *);
extern void GoAbilityWebViewAsyncScript(uint64_t, int, bool, bool, char *,
                                        char *, char *);

static void web_navigation(const OHAbility_WebviewNavigationRequest *r,
                           OHAbility_Webview_NavigationRequestReply reply,
                           void *ctx, void *u) {
  (void)u;
  int intercept = GoAbilityWebViewWillNavigate((char *)r->id, (char *)r->url);
  OHAbility_WebviewNavigationResponse out = {.intercept = intercept != 0};
  (void)reply(&out, ctx);
}
static void web_new_window(const OHAbility_WebviewNewWindowRequest *r,
                           OHAbility_Webview_NewWindowRequestReply reply,
                           void *ctx, void *u) {
  (void)u;
  (void)GoAbilityWebViewNewWindow((char *)r->id, (char *)r->target_url,
                                  r->is_alert, r->is_user_trigger);
  OHAbility_WebviewNewWindowResponse out = {0};
  (void)reply(&out, ctx);
}
static void web_download_start(const OHAbility_WebviewDownloadStartRequest *r,
                               OHAbility_Webview_DownloadStartReply reply,
                               void *ctx, void *u) {
  (void)u;
  int defer = GoAbilityWebViewDownloadStart(
      (char *)r->id, (char *)r->url,
      r->has_temp_path ? (char *)r->temp_path : NULL,
      r->has_suggested_name ? (char *)r->suggested_name : NULL,
      r->has_download_id ? (char *)r->download_id : NULL);
  OHAbility_WebviewDownloadStartResponse out = {.allow = defer != 0,
                                                .has_defer_start = defer != 0,
                                                .defer_start = defer != 0};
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
static void web_load_error(const OHAbility_WebviewLoadErrorEvent *r,
                           OHAbility_Webview_LoadErrorReply reply, void *ctx,
                           void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted =
          GoAbilityWebViewLoadError((char *)r->id, (char *)r->url, r->code,
                                    (char *)r->description) != 0};
  (void)reply(&out, ctx);
}
static void web_key_event(const OHAbility_NativeWebviewKeyEvent *r,
                          OHAbility_Webview_NativeKeyEventReply reply,
                          void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityWebViewKeyEvent((char *)r->id, (char *)r->kind,
                                           (char *)r->key, (char *)r->code,
                                           r->key_code, r->shift, r->ctrl,
                                           r->alt, r->meta, r->repeat) != 0};
  (void)reply(&out, ctx);
}
static void web_drag_drop(const OHAbility_WebviewDropEvent *r,
                          OHAbility_Webview_DragDropReply reply, void *ctx,
                          void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted =
          GoAbilityWebViewDrop((char *)r->id, r->x, r->y,
                               (char **)r->paths.data, r->paths.length) != 0};
  (void)reply(&out, ctx);
}
static void web_audio_state(const OHAbility_WebviewAudioStateEvent *r,
                            OHAbility_Webview_AudioStateChangedReply reply,
                            void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(18, (char *)r->id, NULL, NULL,
                                        r->playing) != 0};
  (void)reply(&out, ctx);
}
static void web_window_exit(const OHAbility_WebviewControllerEvent *r,
                            OHAbility_Webview_WindowExitReply reply, void *ctx,
                            void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(19, (char *)r->id, NULL, NULL, 0) != 0};
  (void)reply(&out, ctx);
}
static void web_render_exited(const OHAbility_WebviewRenderExitedEvent *r,
                              OHAbility_Webview_RenderExitedReply reply,
                              void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityServiceEvent(20, (char *)r->id, (char *)r->reason,
                                        NULL, r->reason_code) != 0};
  (void)reply(&out, ctx);
}
static void web_permission(const OHAbility_WebviewPermissionRequestEvent *r,
                           OHAbility_Webview_PermissionRequestReply reply,
                           void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityWebViewPermissionRequest(
                      (char *)r->id, (char *)r->request_id, (char *)r->origin,
                      (char **)r->resources.data, r->resources.length) != 0};
  (void)reply(&out, ctx);
}
static void web_http_auth(const OHAbility_WebviewHttpAuthRequestEvent *r,
                          OHAbility_Webview_HttpAuthRequestReply reply,
                          void *ctx, void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted = GoAbilityWebViewHTTPAuthRequest(
                      (char *)r->id, (char *)r->request_id, (char *)r->host,
                      (char *)r->realm) != 0};
  (void)reply(&out, ctx);
}
static void web_ssl_error(const OHAbility_WebviewSslErrorEvent *r,
                          OHAbility_Webview_SslErrorReply reply, void *ctx,
                          void *u) {
  (void)u;
  OHAbility_WebviewEventAcknowledgement out = {
      .accepted =
          GoAbilityWebViewSSLError(
              (char *)r->id, (char *)r->request_id, (char *)r->url,
              r->error_code, (char *)r->error_name, r->is_main_frame,
              r->has_cert_der_base64 ? (char *)r->cert_der_base64 : NULL) != 0};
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
static void nav_tab_selected(const OHAbility_NavigationTabSelectedEvent *r,
                             OHAbility_Navigation_TabSelectedReply reply,
                             void *ctx, void *u) {
  (void)u;
  OHAbility_NavigationEventAcknowledgement out = {
      .accepted = GoAbilityNavigationEvent(1, r->window_id, r->index) != 0};
  (void)reply(&out, ctx);
}
static void nav_window_popped(const OHAbility_NavigationWindowPoppedEvent *r,
                              OHAbility_Navigation_WindowPoppedReply reply,
                              void *ctx, void *u) {
  (void)u;
  OHAbility_NavigationEventAcknowledgement out = {
      .accepted = GoAbilityNavigationEvent(2, r->window_id, 0) != 0};
  (void)reply(&out, ctx);
}
static void nav_stack_popped(const OHAbility_NavigationStackPoppedEvent *r,
                             OHAbility_Navigation_StackPoppedReply reply,
                             void *ctx, void *u) {
  (void)u;
  OHAbility_NavigationEventAcknowledgement out = {
      .accepted = GoAbilityNavigationEvent(3, r->window_id, r->to_depth) != 0};
  (void)reply(&out, ctx);
}
static void
nav_bar_item_clicked(const OHAbility_NavigationBarItemClickedEvent *r,
                     OHAbility_Navigation_BarItemClickedReply reply, void *ctx,
                     void *u) {
  (void)u;
  OHAbility_NavigationEventAcknowledgement out = {
      .accepted = GoAbilityNavigationEvent(4, r->window_id, r->item_id) != 0};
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
                               .on_menu_open = menu_open,
                               .on_menu_close = menu_close};
  OHAbility_Navigation_Handlers nav = {.on_tab_selected = nav_tab_selected,
                                       .on_window_popped = nav_window_popped,
                                       .on_stack_popped = nav_stack_popped,
                                       .on_bar_item_clicked =
                                           nav_bar_item_clicked};
  OHAbility_Statusbar_Handlers s = {.on_icon_click = status_icon,
                                    .on_menu_click = status_menu};
  OHAbility_Webview_Handlers w = {.on_native_key_event = web_key_event,
                                  .on_drag_drop = web_drag_drop,
                                  .on_pointer_down = web_pointer,
                                  .on_page_begin = web_begin,
                                  .on_page_end = web_end,
                                  .on_load_error = web_load_error,
                                  .on_title_change = web_title,
                                  .on_navigation_request = web_navigation,
                                  .on_new_window_request = web_new_window,
                                  .on_download_start = web_download_start,
                                  .on_download_end = web_download_end,
                                  .on_print_state = web_print,
                                  .on_audio_state_changed = web_audio_state,
                                  .on_window_exit = web_window_exit,
                                  .on_render_exited = web_render_exited,
                                  .on_permission_request = web_permission,
                                  .on_http_auth_request = web_http_auth,
                                  .on_ssl_error = web_ssl_error};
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
    rc = OHAbility_Navigation_RegisterPlugin(&nav, NULL);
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

int og_Webview_SetPointerEvents(
    uint64_t token, const OHAbility_WebviewPointerEventsRequest *r) {
  return OHAbility_Webview_SetPointerEvents(
      r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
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

static void evaluate_async_done(int status,
                                const OHAbility_WebviewAsyncScriptResponse *r,
                                const char *error, void *u) {
  GoAbilityWebViewAsyncScript(
      (uintptr_t)u, status, r && r->ok, r && r->is_syntax_error,
      r && r->has_value ? (char *)r->value : NULL,
      r && r->has_error ? (char *)r->error : NULL, (char *)error);
}
int og_Webview_EvaluateAsyncScript(uint64_t token,
                                   const OHAbility_WebviewScriptRequest *r) {
  return OHAbility_Webview_EvaluateAsyncScript(r, NULL, evaluate_async_done,
                                               (void *)(uintptr_t)token);
}
int og_Webview_ReloadIgnoreCache(uint64_t token,
                                 const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_ReloadIgnoreCache(
      r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
static void serialize_state_done(int status,
                                 const OHAbility_WebviewStateResponse *r,
                                 const char *error, void *u) {
  GoAbilityPluginResult(
      (uintptr_t)u, status, r && r->has_state_base64,
      r && r->has_state_base64 ? (char *)r->state_base64 : NULL, (char *)error);
}
int og_Webview_SerializeState(uint64_t token,
                              const OHAbility_WebviewControllerRequest *r) {
  return OHAbility_Webview_SerializeState(r, NULL, serialize_state_done,
                                          (void *)(uintptr_t)token);
}
static void restore_state_done(int status,
                               const OHAbility_WebviewBooleanResponse *r,
                               const char *error, void *u) {
  GoAbilityPluginResult((uintptr_t)u, status, r && r->value, NULL,
                        (char *)error);
}
int og_Webview_RestoreState(uint64_t token,
                            const OHAbility_WebviewRestoreStateRequest *r) {
  return OHAbility_Webview_RestoreState(r, NULL, restore_state_done,
                                        (void *)(uintptr_t)token);
}
int og_Webview_SetAudioMuted(uint64_t token,
                             const OHAbility_WebviewAudioMutedRequest *r) {
  return OHAbility_Webview_SetAudioMuted(r, NULL, og_Webview_StopLoading_done,
                                         (void *)(uintptr_t)token);
}
int og_Webview_UpdateDocumentOptions(
    uint64_t token, const OHAbility_WebviewDocumentOptionsRequest *r) {
  return OHAbility_Webview_UpdateDocumentOptions(
      r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
int og_Webview_ResolveDownload(
    uint64_t token, const OHAbility_WebviewResolveDownloadRequest *r) {
  return OHAbility_Webview_ResolveDownload(r, NULL, og_Webview_StopLoading_done,
                                           (void *)(uintptr_t)token);
}
int og_Webview_ResolvePermissionRequest(
    uint64_t token, const OHAbility_WebviewResolvePermissionRequest *r) {
  return OHAbility_Webview_ResolvePermissionRequest(
      r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
int og_Webview_ResolveHttpAuth(
    uint64_t token, const OHAbility_WebviewResolveHttpAuthRequest *r) {
  return OHAbility_Webview_ResolveHttpAuth(r, NULL, og_Webview_StopLoading_done,
                                           (void *)(uintptr_t)token);
}
int og_Webview_ResolveSslError(
    uint64_t token, const OHAbility_WebviewResolveSslErrorRequest *r) {
  return OHAbility_Webview_ResolveSslError(r, NULL, og_Webview_StopLoading_done,
                                           (void *)(uintptr_t)token);
}
int og_Webview_EphemeralCookies(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {.has_incognito = true,
                                            .incognito = true};
  return OHAbility_Webview_DefaultCookies(&r, NULL, cookies_details_done,
                                          (void *)(uintptr_t)token);
}
int og_Webview_EphemeralClearCookies(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {.has_incognito = true,
                                            .incognito = true};
  return OHAbility_Webview_DefaultClearCookies(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
int og_Webview_EphemeralClearWebStorage(uint64_t token) {
  OHAbility_WebviewDefaultStoreRequest r = {.has_incognito = true,
                                            .incognito = true};
  return OHAbility_Webview_DefaultClearWebStorage(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}
int og_Webview_EphemeralSetCookie(uint64_t token, const char *url,
                                  const char *value) {
  OHAbility_WebviewDefaultSetCookieRequest r = {
      .url = url, .value = value, .has_incognito = true, .incognito = true};
  return OHAbility_Webview_DefaultSetCookie(
      &r, NULL, og_Webview_StopLoading_done, (void *)(uintptr_t)token);
}

static void og_Navigation_Ack_done(int s,
                                   const OHAbility_NavigationAcknowledgement *r,
                                   const char *e, void *u) {
  GoAbilityPluginResult((uintptr_t)u, s, r && r->accepted, NULL, (char *)e);
}
int og_Navigation_SetTabs(uint64_t t,
                          const OHAbility_NavigationSetTabsRequest *r) {
  return OHAbility_Navigation_SetTabs(r, NULL, og_Navigation_Ack_done,
                                      (void *)(uintptr_t)t);
}
int og_Navigation_SelectTab(uint64_t t,
                            const OHAbility_NavigationSelectTabRequest *r) {
  return OHAbility_Navigation_SelectTab(r, NULL, og_Navigation_Ack_done,
                                        (void *)(uintptr_t)t);
}
int og_Navigation_SetTabBadge(uint64_t t,
                              const OHAbility_NavigationSetTabBadgeRequest *r) {
  return OHAbility_Navigation_SetTabBadge(r, NULL, og_Navigation_Ack_done,
                                          (void *)(uintptr_t)t);
}
int og_Navigation_SetTabTitle(uint64_t t,
                              const OHAbility_NavigationSetTabTitleRequest *r) {
  return OHAbility_Navigation_SetTabTitle(r, NULL, og_Navigation_Ack_done,
                                          (void *)(uintptr_t)t);
}
int og_Navigation_CloseTabs(uint64_t t,
                            const OHAbility_NavigationCloseTabsRequest *r) {
  return OHAbility_Navigation_CloseTabs(r, NULL, og_Navigation_Ack_done,
                                        (void *)(uintptr_t)t);
}
int og_Navigation_SetBarItems(uint64_t t,
                              const OHAbility_NavigationSetBarItemsRequest *r) {
  return OHAbility_Navigation_SetBarItems(r, NULL, og_Navigation_Ack_done,
                                          (void *)(uintptr_t)t);
}
int og_Navigation_SetStack(uint64_t t,
                           const OHAbility_NavigationSetStackRequest *r) {
  return OHAbility_Navigation_SetStack(r, NULL, og_Navigation_Ack_done,
                                       (void *)(uintptr_t)t);
}
int og_Navigation_PushWindow(uint64_t t,
                             const OHAbility_NavigationPushWindowRequest *r) {
  return OHAbility_Navigation_PushWindow(r, NULL, og_Navigation_Ack_done,
                                         (void *)(uintptr_t)t);
}
int og_Navigation_PopWindow(uint64_t t,
                            const OHAbility_NavigationPopWindowRequest *r) {
  return OHAbility_Navigation_PopWindow(r, NULL, og_Navigation_Ack_done,
                                        (void *)(uintptr_t)t);
}
