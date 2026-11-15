#ifndef ABILITY_GO_PLUGINS_H
#define ABILITY_GO_PLUGINS_H
#include <oh_ability_app_control.h>
#include <oh_ability_files.h>
#include <oh_ability_notification.h>
#include <oh_ability_system_state.h>
#include <oh_ability_url.h>
#include <oh_ability_window.h>
#include <stddef.h>
#include <stdint.h>
int og_plugins_register(void);
void og_plugin_window_closed(uint32_t window_id);
int og_plugin_window(uint64_t, uint32_t, int, int, int64_t, int64_t, int64_t,
                     int64_t, const char *);
int og_plugin_window_icon(uint64_t, const unsigned char *, size_t, uint32_t);
int og_plugin_window_state(uint64_t, uint32_t, int);
int og_plugin_window_geometry(uint64_t, uint32_t);
int og_plugin_window_display_bounds(
    uint64_t, const OHAbility_WindowDisplayBoundsRequest *);
int og_plugin_custom_cursor(uint64_t, uint32_t, const unsigned char *, size_t,
                            uint32_t, uint32_t, uint32_t, uint32_t);
int og_plugin_url(uint64_t, int, const char *);
int og_plugin_files(uint64_t, const OHAbility_FileDialogOptions *);
int og_plugin_prompt_choice(uint64_t,
                            const OHAbility_WindowPromptChoiceRequest *);
int og_plugin_prompt(uint64_t, const OHAbility_WindowPromptRequest *);
int og_plugin_notification_avatar(
    uint64_t, const OHAbility_ShowNotificationAvatarRequest *);
int og_plugin_notification_social(
    uint64_t, const OHAbility_ShowNotificationAvatarRequest *);
int og_plugin_notification(uint64_t,
                           const OHAbility_ShowNotificationOptionsRequest *,
                           const char *);
int og_plugin_displays(uint64_t);
int og_plugin_code_dir(uint64_t);
int og_plugin_prevent_sleep(uint64_t, const char *);
int og_plugin_release_sleep(uint64_t, const char *);
int og_plugin_color_mode(int);
int og_plugin_notification_response(
    uint64_t, const OHAbility_NotificationResponseRequest *);
int og_plugin_notification_clear(uint64_t);
int og_plugin_resolve_proxy(uint64_t, const char *);
int og_plugin_badge(uint64_t, uint32_t);
int og_plugin_languages(uint64_t);
#endif
