/* Execute the production EGL lease/format state machine against the actual
 * SDK declarations. EGL and native-window calls are deterministic substitutes;
 * this verifies ownership and failure paths, not a device compositor. */
#include "gles.h"
#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <GLES3/gl3.h>
#include <assert.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
  int refs, format, width, height;
  OHAbility_WindowColorSpace color;
} Window;
typedef struct {
  int bits, visual;
} Config;
typedef struct {
  Config *config;
  Window *window;
} Surface;
static Window native[34];
static Config cfgs[] = {{8, 1}, {16, 2}, {10, 3}};
static EGLContext now;
static Surface *draw;
static int locked, context_count, surface_count, swaps, no_config_supported,
    no_config_fails;

void og_surface_first_frame_notify(uint32_t window_id) { (void)window_id; }
static int float_supported, float_fails, metadata_fails, wrong_encoding,
    low_bits, missing, make_fails, end_fails;
static int destroyed, acquisitions, releases;
static EGLint egl_error;
static const char *extensions;

OHNativeWindow *og_lock_window_for(uint32_t id) {
  assert(!locked);
  if (missing || id >= 34)
    return NULL;
  locked = 1;
  native[id].refs++;
  acquisitions++;
  return (OHNativeWindow *)&native[id];
}
void og_lock_presentation(void) {
  assert(!locked);
  locked = 1;
}
void og_unlock_window(void) {
  assert(locked);
  locked = 0;
}
void og_log(const char *text) { assert(text); }
void OHAbility_ReleaseNativeWindow(OHNativeWindow *window) {
  Window *w = (Window *)window;
  assert(w->refs > 0);
  w->refs--;
  releases++;
}
int OHAbility_GetContentRectFor(uint32_t id, OHAbility_Rect *rect) {
  assert(locked && id < 34);
  rect->width = native[id].width;
  rect->height = native[id].height;
  return 0;
}
int32_t OH_NativeWindow_NativeWindowHandleOpt(OHNativeWindow *window, int code,
                                              ...) {
  Window *w = (Window *)window;
  va_list ap;
  va_start(ap, code);
  if (code == SET_FORMAT)
    w->format = va_arg(ap, int);
  else {
    assert(code == SET_BUFFER_GEOMETRY);
    assert(va_arg(ap, int) == w->width);
    assert(va_arg(ap, int) == w->height);
  }
  va_end(ap);
  return 0;
}
int OHAbility_NativeWindowSetColorSpace(OHNativeWindow *window,
                                        OHAbility_WindowColorSpace color) {
  if (metadata_fails && color != OH_ABILITY_WINDOW_COLOR_SRGB)
    return 17;
  ((Window *)window)->color = color;
  return 0;
}
EGLDisplay eglGetDisplay(EGLNativeDisplayType native_display) {
  return (EGLDisplay)1;
}
EGLBoolean eglInitialize(EGLDisplay d, EGLint *major, EGLint *minor) {
  *major = 1;
  *minor = 5;
  return EGL_TRUE;
}
EGLBoolean eglBindAPI(EGLenum api) {
  assert(api == EGL_OPENGL_ES_API);
  return EGL_TRUE;
}
const char *eglQueryString(EGLDisplay d, EGLint key) {
  assert(key == EGL_EXTENSIONS);
  return extensions;
}
EGLBoolean eglChooseConfig(EGLDisplay d, const EGLint *attrs,
                           EGLConfig *configs, EGLint size, EGLint *count) {
  int bits = 0;
  for (; attrs[0] != EGL_NONE; attrs += 2)
    if (attrs[0] == EGL_RED_SIZE)
      bits = attrs[1];
  int index = bits == 16 ? 1 : bits == 10 ? 2 : 0;
  if (index == 1 && (!float_supported || float_fails)) {
    *count = 0;
    return EGL_TRUE;
  }
  *configs = &cfgs[index];
  *count = 1;
  return EGL_TRUE;
}
EGLContext eglCreateContext(EGLDisplay d, EGLConfig cfg, EGLContext shared,
                            const EGLint *attrs) {
  assert(shared == EGL_NO_CONTEXT);
  if (cfg == EGL_NO_CONFIG_KHR && (!no_config_supported || no_config_fails)) {
    egl_error = EGL_BAD_CONFIG;
    return EGL_NO_CONTEXT;
  }
  context_count++;
  return malloc(1);
}
EGLBoolean eglGetConfigAttrib(EGLDisplay d, EGLConfig cfg, EGLint attr,
                              EGLint *value) {
  assert(attr == EGL_NATIVE_VISUAL_ID);
  *value = ((Config *)cfg)->visual;
  return EGL_TRUE;
}
EGLSurface eglCreateWindowSurface(EGLDisplay d, EGLConfig cfg,
                                  EGLNativeWindowType window,
                                  const EGLint *attrs) {
  assert(attrs && attrs[0] == EGL_GL_COLORSPACE_KHR &&
         attrs[1] == EGL_GL_COLORSPACE_LINEAR_KHR);
  Surface *s = calloc(1, sizeof(*s));
  s->config = cfg;
  s->window = (Window *)window;
  assert(s->window->format == s->config->visual);
  surface_count++;
  return s;
}
EGLBoolean eglMakeCurrent(EGLDisplay d, EGLSurface draw_surface,
                          EGLSurface read_surface, EGLContext context) {
  assert(draw_surface == read_surface);
  if ((context && make_fails) || (!context && end_fails)) {
    egl_error = EGL_BAD_MATCH;
    return EGL_FALSE;
  }
  now = context;
  draw = draw_surface;
  return EGL_TRUE;
}
EGLContext eglGetCurrentContext(void) { return now; }
EGLBoolean eglDestroySurface(EGLDisplay d, EGLSurface surface) {
  assert(surface && draw != surface);
  free(surface);
  surface_count--;
  destroyed++;
  return EGL_TRUE;
}
EGLBoolean eglDestroyContext(EGLDisplay d, EGLContext context) {
  assert(context && now != context);
  free(context);
  context_count--;
  return EGL_TRUE;
}
EGLBoolean eglTerminate(EGLDisplay d) {
  assert(context_count == 0 && surface_count == 0);
  return EGL_TRUE;
}
EGLBoolean eglSwapBuffers(EGLDisplay d, EGLSurface surface) {
  assert(locked && surface && now);
  swaps++;
  return EGL_TRUE;
}
EGLBoolean eglSwapInterval(EGLDisplay d, EGLint interval) { return EGL_TRUE; }
EGLint eglGetError(void) {
  int e = egl_error;
  egl_error = EGL_SUCCESS;
  return e;
}
__eglMustCastToProperFunctionPointerType eglGetProcAddress(const char *name) {
  return NULL;
}
void glDrawArraysInstanced(GLenum mode, GLint first, GLsizei count,
                           GLsizei instances) {}
GLenum glGetError(void) { return GL_NO_ERROR; }
void glBindFramebuffer(GLenum target, GLuint fb) {
  assert(now && target == GL_FRAMEBUFFER && fb == 0);
}
void glGetFramebufferAttachmentParameteriv(GLenum target, GLenum attachment,
                                           GLenum name, GLint *value) {
  assert(now && draw && target == GL_DRAW_FRAMEBUFFER && attachment == GL_BACK);
  if (name == GL_FRAMEBUFFER_ATTACHMENT_COLOR_ENCODING)
    *value = wrong_encoding ? GL_SRGB : GL_LINEAR;
  else
    *value = low_bits ? 8 : draw->config->bits;
}
const GLubyte *glGetString(GLenum name) {
  return (const GLubyte *)"mock GLES 3";
}
void glViewport(GLint x, GLint y, GLsizei width, GLsizei height) {}
void glDisable(GLenum cap) {}
void glEnable(GLenum cap) {}
void glBlendFunc(GLenum src, GLenum dst) {}

static int begin(unsigned id, unsigned generation, int color) {
  return og_gl_begin_window_color(id, generation, 16, 16, 1, color);
}
static void finish(void) {
  assert(!og_gl_end(0));
  assert(!locked && !og_gl_context());
}
static void shutdown(void) {
  og_gl_shutdown();
  assert(!locked && !now && context_count == 0 && surface_count == 0);
  assert(acquisitions == releases);
  for (int i = 0; i < 34; i++)
    assert(!native[i].refs);
}
static void setup(int shared, int floating) {
  no_config_supported = shared;
  float_supported = floating;
  extensions =
      shared ? (floating ? "EGL_KHR_gl_colorspace EGL_KHR_no_config_context "
                           "EGL_EXT_pixel_format_float"
                         : "EGL_KHR_gl_colorspace EGL_KHR_no_config_context")
             : (floating ? "EGL_KHR_gl_colorspace EGL_EXT_pixel_format_float"
                         : "EGL_KHR_gl_colorspace");
  for (int i = 0; i < 34; i++)
    native[i].width = native[i].height = 16;
}
int main(void) {
  uintptr_t previous = 0;
  for (int shared = 0; shared < 2; shared++)
    for (int floating = 0; floating < 2; floating++) {
      setup(shared, floating);
      assert(!begin(0, 1, 0));
      uintptr_t sdr = og_gl_context();
      assert(sdr && sdr != previous);
      finish();
      assert(!begin(0, 1, 2));
      uintptr_t hdr = og_gl_context();
      assert(hdr && (shared ? (hdr == sdr) : (hdr != sdr)));
      assert(native[0].format == (floating ? 2 : 3) && native[0].color == 2);
      assert(!og_gl_end(1));
      assert(!og_gl_begin_context(sdr));
      assert(og_gl_context() == sdr);
      finish();
      assert(!begin(0, 1, 1));
      assert(og_gl_context() == sdr && native[0].color == 1);
      finish();
      assert(!begin(1, 1, 2));
      finish();
      assert(surface_count == 2);
      assert(!begin(0, 2, 0));
      finish();
      assert(surface_count == 2);
      og_gl_detach_window_locked(0);
      assert(surface_count == 1);
      assert(!og_gl_begin_context(hdr));
      finish();
      previous = hdr;
      shutdown();
    }
  setup(1, 1);
  no_config_fails = 1;
  float_fails = 1;
  assert(!begin(0, 1, 2));
  assert(native[0].format == 3);
  finish();
  shutdown();
  no_config_fails = float_fails = 0;
  setup(0, 1);
  low_bits = 1;
  assert(begin(0, 1, 2) == -4);
  assert(!locked && !surface_count);
  low_bits = 0;
  wrong_encoding = 1;
  assert(begin(0, 1, 1) == -4);
  assert(!locked && !surface_count);
  wrong_encoding = 0;
  metadata_fails = 1;
  assert(begin(0, 1, 2) == -4);
  assert(!locked);
  metadata_fails = 0;
  assert(!begin(0, 1, 0));
  assert(native[0].color == 0);
  finish();
  missing = 1;
  assert(begin(0, 1, 0) == -2);
  missing = 0;
  native[0].width = 17;
  assert(begin(0, 1, 0) == -2);
  assert(!locked);
  native[0].width = 16;
  make_fails = 1;
  assert(begin(0, 1, 0) == -3);
  assert(!locked && !surface_count);
  make_fails = 0;
  assert(!begin(0, 1, 0));
  assert(begin(0, 1, 0) == -3);
  finish();
  assert(og_gl_begin_context(0) == -2 && !locked);
  assert(og_gl_begin_context(UINTPTR_MAX) == -2 && !locked);
  shutdown();
  setup(0, 0);
  for (int i = 0; i < 33; i++) {
    assert(!begin(i, 1, 0));
    finish();
  }
  assert(begin(33, 1, 0) == -3);
  assert(!locked && surface_count == 33);
  shutdown();
  assert(swaps == 4 && destroyed > 30);
  puts("GLES color: shared/separate contexts, float/10-bit fallback, "
       "exact-context cleanup, multiple windows, format rejection and failure "
       "leases passed");
}
