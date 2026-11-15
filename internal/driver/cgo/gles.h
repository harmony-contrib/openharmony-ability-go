#ifndef ABILITY_GO_GLES_H
#define ABILITY_GO_GLES_H
#include <oh_ability.h>
#include <oh_ability_window_color.h>
#include <stdint.h>

OHNativeWindow *og_lock_window_for(uint32_t window_id);
void og_unlock_window(void);
void og_lock_presentation(void);
void og_log(const char *text);
int og_gl_begin_window(uint32_t window_id, uint64_t generation, int w, int h,
                       double pixel_scale);
int og_gl_begin_window_color(uint32_t window_id, uint64_t generation, int w,
                             int h, double pixel_scale, int color);
int og_gl_begin_resources(void);
int og_gl_begin_context(uintptr_t identity);
int og_gl_end(int present);
void og_gl_detach_locked(void);
void og_gl_detach_window_locked(uint32_t window_id);
void og_gl_shutdown(void);
const char *og_gl_info(void);
const char *og_gl_error(void);
uint64_t og_gl_presents(void);
uint64_t og_gl_draws(void);
uintptr_t og_gl_proc(const char *name);
uintptr_t og_gl_context(void);
#endif
