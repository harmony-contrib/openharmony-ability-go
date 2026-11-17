#ifndef ABILITY_GO_EXTRAS_H
#define ABILITY_GO_EXTRAS_H
#include <oh_ability_files.h>
#include <oh_ability_system_state.h>
#include <oh_ability_window.h>
#include <stdbool.h>
#include <stdint.h>

int og_files_trash_item(uint64_t token, const char *path);
int og_files_file_icon(uint64_t token, const OHAbility_FileIconRequest *request);

int og_window_set_privacy_mode(uint64_t token, int64_t window_id, bool enabled);
int og_window_set_shadow_radius(uint64_t token, int64_t window_id, bool enabled,
                                double radius);
int og_window_get_title_button_rect(uint64_t token, int64_t window_id);
int og_window_set_input_region(uint64_t token,
                               const OHAbility_WindowInputRegionRequest *request);
int og_window_set_blur(uint64_t token, int64_t window_id, double radius);

int og_system_get_locale_region(uint64_t token);
int og_system_set_app_preferred_language(uint64_t token, const char *tag);
int og_system_get_package_info(uint64_t token);
int og_system_get_network_status(uint64_t token);
int og_system_get_power_status(uint64_t token);
int og_system_request_suspend_delay(uint64_t token, const char *reason);
int og_system_cancel_suspend_delay(uint64_t token, const char *id);
int og_system_set_now_playing(uint64_t token,
                              const OHAbility_SetNowPlayingRequest *request);
#endif
