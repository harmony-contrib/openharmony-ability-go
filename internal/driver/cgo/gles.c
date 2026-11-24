//go:build openharmony && cgo

#include "gles.h"
#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <GLES3/gl3.h>
#include <dlfcn.h>
#include <math.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* The bridge serializes native-window disposal with the entire current-context
 * lease. Every lease unbinds before releasing that lock, so the main thread
 * can synchronously destroy an EGL surface before disposing XComponent. */
extern void og_unlock_window(void);
extern void og_surface_first_frame_notify(uint32_t window_id);
static EGLDisplay display = EGL_NO_DISPLAY;
typedef struct {
  EGLContext context;
  uintptr_t identity;
} RenderContext;
/* SDR/P3, float HDR, fixed 10-bit HDR, or a no-config context shared by all. */
static RenderContext contexts[4];
static RenderContext *active_context;
static uintptr_t next_context_identity;
static EGLConfig configs[3];
static bool config_checked[3], no_config, no_config_checked;

static EGLSurface active_surface = EGL_NO_SURFACE;
static uint32_t active_window_id;
typedef struct {
  uint32_t window_id;
  EGLSurface surface;
  OHNativeWindow *native_window;
  uint64_t generation;
  int width, height, color, format;
  RenderContext *context;
  bool in_use;
} WindowSurface;
static WindowSurface windows[33];

static int current;
static _Thread_local bool leased;
static char gpu_description[512], gpu_error[1024];
static atomic_uint_fast64_t gpu_presents, gpu_draws;

const char *og_gl_info(void) { return gpu_description; }
const char *og_gl_error(void) { return gpu_error; }
uint64_t og_gl_presents(void) { return atomic_load(&gpu_presents); }
uint64_t og_gl_draws(void) { return atomic_load(&gpu_draws); }
static void counted_draw(GLenum mode, GLint first, GLsizei count,
                         GLsizei instances) {
  glDrawArraysInstanced(mode, first, count, instances);
  atomic_fetch_add(&gpu_draws, 1);
}
uintptr_t og_gl_context(void) {
  return active_context && eglGetCurrentContext() == active_context->context
             ? active_context->identity
             : 0;
}
uintptr_t og_gl_proc(const char *name) {
  if (!name)
    return 0;
  if (!strcmp(name, "glDrawArraysInstanced"))
    return (uintptr_t)&counted_draw;
  void *p = (void *)eglGetProcAddress(name);
  if (!p)
    p = dlsym(RTLD_DEFAULT, name);
  return (uintptr_t)p;
}

static int fail(const char *what) {
  snprintf(gpu_error, sizeof(gpu_error), "%s: EGL=0x%x GL=0x%x", what,
           eglGetError(), glGetError());
  og_log(gpu_error);
  return -3;
}

static void detach(WindowSurface *entry) {
  if (entry->surface != EGL_NO_SURFACE)
    eglDestroySurface(display, entry->surface);
  if (entry->native_window)
    OHAbility_ReleaseNativeWindow(entry->native_window);
  *entry = (WindowSurface){.surface = EGL_NO_SURFACE};
}
void og_gl_detach_window_locked(uint32_t window_id) {
  for (size_t i = 0; i < 33; i++)
    if (windows[i].in_use && windows[i].window_id == window_id)
      detach(&windows[i]);
}
void og_gl_detach_locked(void) {
  for (size_t i = 0; i < 33; i++)
    if (windows[i].in_use)
      detach(&windows[i]);
}
static WindowSurface *surface_for(uint32_t window_id) {
  WindowSurface *free_entry = NULL;
  for (size_t i = 0; i < 33; i++) {
    if (windows[i].in_use && windows[i].window_id == window_id)
      return &windows[i];
    if (!windows[i].in_use && !free_entry)
      free_entry = &windows[i];
  }
  return free_entry;
}
static bool extension(const char *name) {
  const char *list = eglQueryString(display, EGL_EXTENSIONS);
  if (!list)
    return false;
  size_t n = strlen(name);
  const char *p = list;
  while ((p = strstr(p, name))) {
    if ((p == list || p[-1] == ' ') && (p[n] == ' ' || !p[n]))
      return true;
    p += n;
  }
  return false;
}

static bool initialize(void) {
  if (display != EGL_NO_DISPLAY)
    return true;
  display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
  EGLint major, minor;
  if (display == EGL_NO_DISPLAY || !eglInitialize(display, &major, &minor) ||
      !eglBindAPI(EGL_OPENGL_ES_API)) {
    if (display != EGL_NO_DISPLAY)
      eglTerminate(display);
    display = EGL_NO_DISPLAY;
    return false;
  }
  no_config = extension("EGL_KHR_no_config_context");
  return true;
}

static EGLConfig configuration(int format) {
  if (config_checked[format])
    return configs[format];
  config_checked[format] = true;
  bool floating = extension("EGL_EXT_pixel_format_float");
  if (format == 1 && !floating)
    return NULL;
  int bits = format == 1 ? 16 : format == 2 ? 10 : 8;
  int alpha = format == 1 ? 16 : format == 2 ? 2 : 8;
  EGLint attrs[] = {EGL_SURFACE_TYPE,
                    EGL_WINDOW_BIT,
                    EGL_RENDERABLE_TYPE,
                    EGL_OPENGL_ES3_BIT,
                    EGL_RED_SIZE,
                    bits,
                    EGL_GREEN_SIZE,
                    bits,
                    EGL_BLUE_SIZE,
                    bits,
                    EGL_ALPHA_SIZE,
                    alpha,
                    EGL_DEPTH_SIZE,
                    0,
                    EGL_STENCIL_SIZE,
                    0,
                    EGL_SAMPLE_BUFFERS,
                    0,
                    EGL_NONE,
                    EGL_NONE,
                    EGL_NONE};
  if (floating) {
    attrs[18] = EGL_COLOR_COMPONENT_TYPE_EXT;
    attrs[19] = format == 1 ? EGL_COLOR_COMPONENT_TYPE_FLOAT_EXT
                            : EGL_COLOR_COMPONENT_TYPE_FIXED_EXT;
  }
  EGLint count = 0;
  if (!eglChooseConfig(display, attrs, &configs[format], 1, &count) ||
      count != 1) {
    configs[format] = NULL;
    return NULL;
  }
  return configs[format];
}

static RenderContext *context_for(int format) {
  const EGLint attrs[] = {EGL_CONTEXT_CLIENT_VERSION, 3, EGL_NONE};
  if (no_config) {
    RenderContext *c = &contexts[3];
    if (!no_config_checked) {
      no_config_checked = true;
      c->context =
          eglCreateContext(display, EGL_NO_CONFIG_KHR, EGL_NO_CONTEXT, attrs);
      if (c->context == EGL_NO_CONTEXT) {
        no_config = false;
        (void)eglGetError();
      } else {
        c->identity = ++next_context_identity;
      }
    }
    if (no_config)
      return c;
  }
  RenderContext *c = &contexts[format];
  if (c->context == EGL_NO_CONTEXT) {
    c->context =
        eglCreateContext(display, configs[format], EGL_NO_CONTEXT, attrs);
    if (c->context == EGL_NO_CONTEXT)
      return NULL;
    c->identity = ++next_context_identity;
  }
  return c;
}

void og_gl_shutdown(void) {
  /* Called only once the native application thread has stopped rendering. */
  if (display != EGL_NO_DISPLAY) {
    og_gl_detach_locked();
    for (size_t i = 0; i < 4; i++) {
      if (contexts[i].context != EGL_NO_CONTEXT)
        eglDestroyContext(display, contexts[i].context);
    }
    eglTerminate(display);
  }
  memset(contexts, 0, sizeof(contexts));
  memset(configs, 0, sizeof(configs));
  memset(config_checked, 0, sizeof(config_checked));
  no_config = no_config_checked = false;
  active_context = NULL;
  display = EGL_NO_DISPLAY;
  /* Identities never repeat when an EGL implementation reuses a handle. */
}

static bool make_surface(WindowSurface *entry, OHNativeWindow *window,
                         uint32_t id, uint64_t generation, int w, int h,
                         int color, int format) {
  EGLConfig cfg = configuration(format);
  if (!cfg)
    return false;
  RenderContext *ctx = context_for(format);
  if (!ctx)
    return false;
  EGLint visual = 0;
  if (!eglGetConfigAttrib(display, cfg, EGL_NATIVE_VISUAL_ID, &visual) ||
      visual <= 0 ||
      OH_NativeWindow_NativeWindowHandleOpt(window, SET_BUFFER_GEOMETRY, w,
                                            h) ||
      OH_NativeWindow_NativeWindowHandleOpt(window, SET_FORMAT, visual) ||
      OHAbility_NativeWindowSetColorSpace(window,
                                          (OHAbility_WindowColorSpace)color))
    return false;
  /* The renderer writes encoded values. Keep the GL attachment linear;
   * native-window metadata communicates their meaning to the compositor. */
  EGLint attrs[] = {EGL_GL_COLORSPACE_KHR, EGL_GL_COLORSPACE_LINEAR_KHR,
                    EGL_NONE};
  EGLSurface surface =
      eglCreateWindowSurface(display, cfg, (EGLNativeWindowType)window,
                             extension("EGL_KHR_gl_colorspace") ? attrs : NULL);
  if (surface == EGL_NO_SURFACE)
    return false;
  /* EGL surface setup may itself set window metadata; restore our encoding
   * before the first back buffer is rendered/presented. */
  if (OHAbility_NativeWindowSetColorSpace(window,
                                          (OHAbility_WindowColorSpace)color) ||
      !eglMakeCurrent(display, surface, surface, ctx->context)) {
    eglDestroySurface(display, surface);
    return false;
  }
  glBindFramebuffer(GL_FRAMEBUFFER, 0);
  GLint encoding = 0, sizes[3] = {0};
  glGetFramebufferAttachmentParameteriv(
      GL_DRAW_FRAMEBUFFER, GL_BACK, GL_FRAMEBUFFER_ATTACHMENT_COLOR_ENCODING,
      &encoding);
  for (int i = 0; i < 3; i++)
    glGetFramebufferAttachmentParameteriv(
        GL_DRAW_FRAMEBUFFER, GL_BACK, GL_FRAMEBUFFER_ATTACHMENT_RED_SIZE + i,
        &sizes[i]);
  int bits = color == OH_ABILITY_WINDOW_COLOR_BT2020_PQ ? 10 : 8;
  if (glGetError() != GL_NO_ERROR || encoding != GL_LINEAR || sizes[0] < bits ||
      sizes[1] < bits || sizes[2] < bits) {
    eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    eglDestroySurface(display, surface);
    return false;
  }
  *entry = (WindowSurface){.window_id = id,
                           .surface = surface,
                           .native_window = window,
                           .generation = generation,
                           .width = w,
                           .height = h,
                           .color = color,
                           .format = format,
                           .context = ctx,
                           .in_use = true};
  return true;
}

int og_gl_begin_window_color(uint32_t window_id, uint64_t generation, int w,
                             int h, double pixel_scale, int color) {
  if (leased || color < 0 || color > OH_ABILITY_WINDOW_COLOR_BT2020_PQ)
    return -3;
  OHNativeWindow *window = og_lock_window_for(window_id);
  if (!window)
    return -2;
  if (current) {
    OHAbility_ReleaseNativeWindow(window);
    og_unlock_window();
    return -3;
  }
  OHAbility_Rect rect = {0};
  if (OHAbility_GetContentRectFor(window_id, &rect) || rect.width != w ||
      rect.height != h) {
    OHAbility_ReleaseNativeWindow(window);
    og_unlock_window();
    return -2;
  }
  WindowSurface *entry = surface_for(window_id);
  if (!entry || !initialize())
    goto error;
  if (entry->in_use &&
      (window != entry->native_window || entry->generation != generation ||
       entry->width != w || entry->height != h || entry->color != color))
    detach(entry);
  if (!entry->in_use) {
    bool made = false;
    if (color == OH_ABILITY_WINDOW_COLOR_BT2020_PQ) {
      made = make_surface(entry, window, window_id, generation, w, h, color, 1);
      if (!made) {
        (void)eglGetError();
        (void)glGetError();
        made =
            make_surface(entry, window, window_id, generation, w, h, color, 2);
      }
    } else {
      made = make_surface(entry, window, window_id, generation, w, h, color, 0);
    }
    if (!made)
      goto error;
    window = NULL; // The entry now owns this acquired reference.
  } else if (!eglMakeCurrent(display, entry->surface, entry->surface,
                             entry->context->context)) {
    goto error;
  }
  active_surface = entry->surface;
  active_context = entry->context;
  active_window_id = window_id;
  if (window)
    OHAbility_ReleaseNativeWindow(window);
  current = 1;
  leased = true;
  (void)pixel_scale;
  eglSwapInterval(display, 1);
  if (!gpu_description[0])
    snprintf(gpu_description, sizeof(gpu_description), "%s | %s",
             glGetString(GL_VERSION), glGetString(GL_RENDERER));
  glBindFramebuffer(GL_FRAMEBUFFER, 0);
  glViewport(0, 0, w, h);
  glDisable(GL_DEPTH_TEST);
  glDisable(GL_STENCIL_TEST);
  glDisable(GL_CULL_FACE);
  glDisable(GL_SCISSOR_TEST);
  glEnable(GL_BLEND);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  return 0;
error:
  if (window)
    OHAbility_ReleaseNativeWindow(window);
  fail("negotiate GLES window color/buffer");
  if (display != EGL_NO_DISPLAY) {
    eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    if (entry && entry->in_use)
      detach(entry);
  }
  current = 0;
  leased = false;
  active_surface = EGL_NO_SURFACE;
  active_context = NULL;
  og_unlock_window();
  return color == OH_ABILITY_WINDOW_COLOR_SRGB ? -3 : -4;
}

int og_gl_begin_window(uint32_t id, uint64_t generation, int w, int h,
                       double scale) {
  return og_gl_begin_window_color(id, generation, w, h, scale,
                                  OH_ABILITY_WINDOW_COLOR_SRGB);
}

int og_gl_begin_context(uintptr_t identity) {
  if (leased)
    return -3;
  og_lock_presentation();
  RenderContext *ctx = NULL;
  for (size_t i = 0; i < 4; i++) {
    if (contexts[i].identity == identity && identity)
      ctx = &contexts[i];
  }
  if (current || display == EGL_NO_DISPLAY || !ctx ||
      ctx->context == EGL_NO_CONTEXT) {
    og_unlock_window();
    return -2;
  }
  if (!eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, ctx->context)) {
    og_unlock_window();
    return fail("lease retained GLES context");
  }
  active_surface = EGL_NO_SURFACE;
  active_context = ctx;
  current = 1;
  leased = true;
  return 0;
}

int og_gl_begin_resources(void) {
  uintptr_t identity = no_config ? contexts[3].identity : contexts[0].identity;
  return og_gl_begin_context(identity);
}
int og_gl_end(int present) {
  if (!leased || !current)
    return -3;
  int result = 0;
  bool presented = false;
  uint32_t presented_window = active_window_id;
  if (present && active_surface != EGL_NO_SURFACE) {
    if (!eglSwapBuffers(display, active_surface))
      result = fail("eglSwapBuffers");
    else {
      atomic_fetch_add(&gpu_presents, 1);
      presented = true;
    }
  }
  if (!eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE,
                      EGL_NO_CONTEXT) &&
      !result)
    result = fail("unbind EGL context");
  current = 0;
  leased = false;
  active_surface = EGL_NO_SURFACE;
  active_context = NULL;
  active_window_id = 0;
  og_unlock_window();
  if (presented)
    og_surface_first_frame_notify(presented_window);
  return result;
}

void og_gl_count_draw(void) { atomic_fetch_add(&gpu_draws, 1); }
