#ifndef ABILITY_GO_SERVICES_H
#define ABILITY_GO_SERVICES_H
#include <oh_ability_accessibility.h>
#include <oh_ability_accessibility_provider.h>
#include <oh_ability_audio.h>
#include <oh_ability_autostart.h>
#include <oh_ability_deep_link.h>
#include <oh_ability_deep_link_native.h>
#include <oh_ability_drag.h>
#include <oh_ability_global_shortcut.h>
#include <oh_ability_menu.h>
#include <oh_ability_navigation.h>
#include <oh_ability_permission.h>
#include <oh_ability_process.h>
#include <oh_ability_secrets.h>
#include <oh_ability_statusbar.h>
#include <oh_ability_webview.h>
#include <oh_ability_webview_native.h>
#include <stdint.h>
int og_services_register(void);
int og_Accessibility_GetFontScale(
    uint64_t, const OHAbility_AccessibilityGetFontScaleRequest *);
int og_Accessibility_IsOpenAccessibility(
    uint64_t, const OHAbility_AccessibilityIsOpenRequest *);
int og_Accessibility_IsTouchExploreEnabled(
    uint64_t, const OHAbility_AccessibilityIsTouchExploreRequest *);
int og_Accessibility_SubscribeStateChange(
    uint64_t, const OHAbility_AccessibilitySubscribeRequest *);
int og_Autostart_Enable(uint64_t, const OHAbility_AutostartEnableRequest *);
int og_Autostart_Disable(uint64_t, const OHAbility_AutostartDisableRequest *);
int og_Autostart_IsEnabled(uint64_t,
                           const OHAbility_AutostartIsEnabledRequest *);
int og_DeepLink_GetInitialUri(uint64_t,
                              const OHAbility_DeepLinkGetUriRequest *);
int og_DeepLink_GetLatestUri(uint64_t, const OHAbility_DeepLinkGetUriRequest *);
int og_GlobalShortcut_Register(uint64_t,
                               const OHAbility_ShortcutRegisterRequest *);
int og_GlobalShortcut_Unregister(uint64_t,
                                 const OHAbility_ShortcutUnregisterRequest *);
int og_GlobalShortcut_UnregisterAll(
    uint64_t, const OHAbility_ShortcutUnregisterAllRequest *);
int og_Menu_SetMenubarItems(uint64_t,
                            const OHAbility_MenuSetMenubarItemsRequest *);
int og_Menu_SetMenubarVisible(uint64_t,
                              const OHAbility_MenuSetVisibleRequest *);
int og_Menu_PopupItems(uint64_t, const OHAbility_MenuPopupItemsRequest *);
int og_Menu_ExecutePredefined(uint64_t,
                              const OHAbility_MenuPredefinedRequest *);
int og_Statusbar_AddItems(uint64_t, const OHAbility_StatusBarAddItemsRequest *);
int og_Statusbar_UpdateIcon(uint64_t,
                            const OHAbility_StatusBarUpdateIconRequest *);
int og_Statusbar_UpdateTips(uint64_t,
                            const OHAbility_StatusBarUpdateTipsRequest *);
int og_Statusbar_UpdateMenuItems(
    uint64_t, const OHAbility_StatusBarUpdateMenuItemsRequest *);
int og_Statusbar_Remove(uint64_t, const OHAbility_StatusBarRemoveRequest *);
int og_Webview_Remove(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_SetViewport(uint64_t, const OHAbility_WebviewViewportRequest *);
int og_Webview_SetBounds(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_SetVisible(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_LoadUrl(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_LoadHtml(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_Reload(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_SetZoom(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_SetBackgroundColor(uint64_t,
                                  const OHAbility_WebviewControllerRequest *);
int og_Webview_SetWebDebuggingAccess(
    uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_ClearAllBrowsingData(uint64_t,
                                    const OHAbility_WebviewControllerRequest *);
int og_Webview_Create(uint64_t, const OHAbility_WebviewCreateRequest *);
int og_Webview_EvaluateScript(uint64_t, const OHAbility_WebviewScriptRequest *);
int og_Webview_SetUserAgent(uint64_t,
                            const OHAbility_WebviewUserAgentRequest *);
int og_Webview_Print(uint64_t, const OHAbility_WebviewPrintRequest *);
int og_Webview_CreatePdf(uint64_t, const OHAbility_WebviewPrintRequest *);
int og_Webview_CaptureWebview(uint64_t,
                              const OHAbility_WebviewControllerRequest *);
int og_Webview_CookiesDetails(uint64_t,
                              const OHAbility_WebviewControllerRequest *);
int og_Webview_ClearCookies(uint64_t,
                            const OHAbility_WebviewControllerRequest *);
int og_Webview_CookiesWithUrl(uint64_t,
                              const OHAbility_WebviewControllerRequest *);
int og_Webview_SetCookie(uint64_t, const OHAbility_WebviewSetCookieRequest *);
int og_Permission_Request(uint64_t, const OHAbility_PermissionRequestPayload *);
int og_Process_Restart(uint64_t, const OHAbility_RestartRequest *);
int og_drag(uint64_t, int, int, const OHAbility_DragData *);
int og_drag_entries(uint64_t, uint32_t, const OHAbility_DragData *,
                    const OHAbility_DragEntry *, size_t);
int og_Accessibility_AnnounceLive(
    uint64_t, const OHAbility_AccessibilityLiveAnnouncement *);
int og_Accessibility_ObserveReduceMotion(
    uint64_t, const OHAbility_AccessibilityMotionRequest *);
int og_Webview_GoBack(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_GoForward(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_DefaultCookies(uint64_t);
int og_Webview_DefaultClearCookies(uint64_t);
int og_Webview_DefaultClearHttpAuth(uint64_t);
int og_Webview_DefaultClearWebStorage(uint64_t);
int og_Webview_DefaultClearResourceCache(uint64_t);
int og_Webview_DefaultSetCookie(
    uint64_t, const OHAbility_WebviewDefaultSetCookieRequest *);
int og_Webview_SetPointerEvents(uint64_t,
                                const OHAbility_WebviewPointerEventsRequest *);
int og_Webview_Focus(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_StopLoading(uint64_t,
                           const OHAbility_WebviewControllerRequest *);
int og_Webview_CanGoBack(uint64_t, const OHAbility_WebviewControllerRequest *);
int og_Webview_CanGoForward(uint64_t,
                            const OHAbility_WebviewControllerRequest *);
int og_Webview_EvaluateAsyncScript(uint64_t,
                                   const OHAbility_WebviewScriptRequest *);
int og_Webview_ReloadIgnoreCache(uint64_t,
                                 const OHAbility_WebviewControllerRequest *);
int og_Webview_SerializeState(uint64_t,
                              const OHAbility_WebviewControllerRequest *);
int og_Webview_RestoreState(uint64_t,
                            const OHAbility_WebviewRestoreStateRequest *);
int og_Webview_SetAudioMuted(uint64_t,
                             const OHAbility_WebviewAudioMutedRequest *);
int og_Webview_UpdateDocumentOptions(
    uint64_t, const OHAbility_WebviewDocumentOptionsRequest *);
int og_Webview_ResolveDownload(uint64_t,
                               const OHAbility_WebviewResolveDownloadRequest *);
int og_Webview_ResolvePermissionRequest(
    uint64_t, const OHAbility_WebviewResolvePermissionRequest *);
int og_Webview_ResolveHttpAuth(uint64_t,
                               const OHAbility_WebviewResolveHttpAuthRequest *);
int og_Webview_ResolveSslError(uint64_t,
                               const OHAbility_WebviewResolveSslErrorRequest *);
int og_Webview_EphemeralCookies(uint64_t);
int og_Webview_EphemeralClearCookies(uint64_t);
int og_Webview_EphemeralClearWebStorage(uint64_t);
int og_Webview_EphemeralSetCookie(uint64_t, const char *url, const char *value);
int og_Navigation_SetTabs(uint64_t, const OHAbility_NavigationSetTabsRequest *);
int og_Navigation_SelectTab(uint64_t,
                            const OHAbility_NavigationSelectTabRequest *);
int og_Navigation_SetTabBadge(uint64_t,
                              const OHAbility_NavigationSetTabBadgeRequest *);
int og_Navigation_SetTabTitle(uint64_t,
                              const OHAbility_NavigationSetTabTitleRequest *);
int og_Navigation_CloseTabs(uint64_t,
                            const OHAbility_NavigationCloseTabsRequest *);
int og_Navigation_SetBarItems(uint64_t,
                              const OHAbility_NavigationSetBarItemsRequest *);
int og_Navigation_SetStack(uint64_t,
                           const OHAbility_NavigationSetStackRequest *);
int og_Navigation_PushWindow(uint64_t,
                             const OHAbility_NavigationPushWindowRequest *);
int og_Navigation_PopWindow(uint64_t,
                            const OHAbility_NavigationPopWindowRequest *);
#endif
