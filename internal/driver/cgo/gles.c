//go:build openharmony && cgo

#include "bridge.h"
#include <EGL/egl.h>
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
extern OHNativeWindow *og_lock_window(void);
extern void og_unlock_window(void);
static EGLDisplay display = EGL_NO_DISPLAY;
static EGLContext context = EGL_NO_CONTEXT;
static EGLSurface surface = EGL_NO_SURFACE;
static EGLConfig config;
static OHNativeWindow *native_window;
static uint64_t surface_generation;
static int current;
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
uintptr_t og_gl_context(void) { return (uintptr_t)eglGetCurrentContext(); }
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

void og_gl_detach_locked(void) {
  if (surface != EGL_NO_SURFACE) {
    eglDestroySurface(display, surface);
    surface = EGL_NO_SURFACE;
  }
  if (native_window) {
    OHAbility_ReleaseNativeWindow(native_window);
    native_window = NULL;
  }
  surface_generation = 0;
}
void og_gl_shutdown(void) {
  /* Called only once the native application thread has stopped rendering. */
  if (display != EGL_NO_DISPLAY && context != EGL_NO_CONTEXT) {
    og_gl_detach_locked();
    eglDestroyContext(display, context);
    context = EGL_NO_CONTEXT;
    eglTerminate(display);
    display = EGL_NO_DISPLAY;
  }
}
int og_gl_begin(uint64_t generation, int w, int h, double pixel_scale) {
  OHNativeWindow *window = og_lock_window();
  if (!window)
    return -2;
  if (current) {
    OHAbility_ReleaseNativeWindow(window);
    og_unlock_window();
    return -3;
  }
  if (display == EGL_NO_DISPLAY) {
    display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
    EGLint major, minor;
    if (display == EGL_NO_DISPLAY || !eglInitialize(display, &major, &minor))
      goto error;
    const EGLint attrs[] = {EGL_SURFACE_TYPE,
                            EGL_WINDOW_BIT,
                            EGL_RENDERABLE_TYPE,
                            EGL_OPENGL_ES3_BIT,
                            EGL_RED_SIZE,
                            8,
                            EGL_GREEN_SIZE,
                            8,
                            EGL_BLUE_SIZE,
                            8,
                            EGL_ALPHA_SIZE,
                            8,
                            EGL_DEPTH_SIZE,
                            0,
                            EGL_STENCIL_SIZE,
                            0,
                            EGL_NONE};
    EGLint n = 0;
    if (!eglChooseConfig(display, attrs, &config, 1, &n) || n == 0)
      goto error;
    if (!eglBindAPI(EGL_OPENGL_ES_API))
      goto error;
    const EGLint ctx[] = {EGL_CONTEXT_CLIENT_VERSION, 3, EGL_NONE};
    context = eglCreateContext(display, config, EGL_NO_CONTEXT, ctx);
    if (context == EGL_NO_CONTEXT)
      goto error;
  }
  if (surface != EGL_NO_SURFACE &&
      (window != native_window || surface_generation != generation))
    og_gl_detach_locked();
  if (surface == EGL_NO_SURFACE) {
    EGLint format = 0;
    eglGetConfigAttrib(display, config, EGL_NATIVE_VISUAL_ID, &format);
    if (OH_NativeWindow_NativeWindowHandleOpt(window, SET_BUFFER_GEOMETRY, w,
                                              h))
      goto error;
    if (format > 0 &&
        OH_NativeWindow_NativeWindowHandleOpt(window, SET_FORMAT, format))
      goto error;
    surface = eglCreateWindowSurface(display, config,
                                     (EGLNativeWindowType)window, NULL);
    if (surface == EGL_NO_SURFACE)
      goto error;
    native_window = window;
    window = NULL;
    surface_generation = generation;
  }
  if (window)
    OHAbility_ReleaseNativeWindow(window);
  window = NULL;
  if (!eglMakeCurrent(display, surface, surface, context))
    goto error;
  current = 1;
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
  fail("begin GLES surface");
  if (display != EGL_NO_DISPLAY)
    eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
  current = 0;
  og_unlock_window();
  return -3;
}
int og_gl_begin_resources(void) {
  extern void og_lock_presentation(void);
  og_lock_presentation();
  if (current || display == EGL_NO_DISPLAY || context == EGL_NO_CONTEXT) {
    og_unlock_window();
    return -2;
  }
  if (!eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, context)) {
    og_unlock_window();
    return fail("lease retained GLES context");
  }
  current = 1;
  return 0;
}
int og_gl_end(int present) {
  if (!current)
    return -3;
  int result = 0;
  if (present && !result) {
    if (!eglSwapBuffers(display, surface))
      result = fail("eglSwapBuffers");
    else
      atomic_fetch_add(&gpu_presents, 1);
  }
  if (!eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE,
                      EGL_NO_CONTEXT) &&
      !result)
    result = fail("unbind EGL context");
  current = 0;
  og_unlock_window();
  return result;
}

void og_gl_count_draw(void) { atomic_fetch_add(&gpu_draws, 1); }
