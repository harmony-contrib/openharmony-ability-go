//go:build openharmony && cgo

#include "renderer.h"
#include "gles_shaders.h"
#include <GLES3/gl3.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
extern uintptr_t og_gl_context(void);
extern void og_gl_count_draw(void);
static GLuint scene_program, texture_program, vao, vbo;
static int width, height;
static float scale = 1;
static char gpu_error[1024];
#define current (og_gl_context() != 0)
const char *vr_error(void) { return gpu_error; }
void vr_target(int w, int h, double s) {
  width = w;
  height = h;
  scale = (float)s;
}
static void og_log(const char *s) { (void)s; }
static int fail(const char *what) {
  snprintf(gpu_error, sizeof(gpu_error), "%s GL=0x%x", what, glGetError());
  return -3;
}
static GLuint compile(GLenum type, const char *source) {
  GLuint shader = glCreateShader(type);
  glShaderSource(shader, 1, &source, NULL);
  glCompileShader(shader);
  GLint ok = 0;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &ok);
  if (!ok) {
    glGetShaderInfoLog(shader, sizeof(gpu_error), NULL, gpu_error);
    og_log(gpu_error);
    glDeleteShader(shader);
    return 0;
  }
  return shader;
}
static GLuint link_program(const char *vertex, const char *fragment) {
  GLuint v = compile(GL_VERTEX_SHADER, vertex),
         f = compile(GL_FRAGMENT_SHADER, fragment);
  if (!v || !f) {
    if (v)
      glDeleteShader(v);
    if (f)
      glDeleteShader(f);
    return 0;
  }
  GLuint p = glCreateProgram();
  glAttachShader(p, v);
  glAttachShader(p, f);
  const char *attrs[] = {"inBounds", "inColor", "inStyle", "inShade1",
                         "inShade2"};
  for (GLuint i = 0; i < 5; i++)
    glBindAttribLocation(p, i, attrs[i]);
  glLinkProgram(p);
  glDeleteShader(v);
  glDeleteShader(f);
  GLint ok = 0;
  glGetProgramiv(p, GL_LINK_STATUS, &ok);
  if (!ok) {
    glGetProgramInfoLog(p, sizeof(gpu_error), NULL, gpu_error);
    og_log(gpu_error);
    glDeleteProgram(p);
    return 0;
  }
  return p;
}
static int init_renderer(void) {
  if (scene_program)
    return 0;
  scene_program = link_program(scene_vertex, scene_fragment);
  texture_program = link_program(texture_vertex, texture_fragment);
  if (!scene_program || !texture_program) {
    if (scene_program)
      glDeleteProgram(scene_program);
    if (texture_program)
      glDeleteProgram(texture_program);
    scene_program = texture_program = 0;
    return -3;
  }
  glGenVertexArrays(1, &vao);
  glGenBuffers(1, &vbo);
  return 0;
}
static void set_clip(int clipped, float x, float y, float w, float h) {
  if (!clipped) {
    glDisable(GL_SCISSOR_TEST);
    return;
  }
  int left = (int)floorf(x * scale), top = (int)floorf(y * scale),
      right = (int)ceilf((x + w) * scale), bottom = (int)ceilf((y + h) * scale);
  left = left < 0 ? 0 : left;
  top = top < 0 ? 0 : top;
  right = right > width ? width : right;
  bottom = bottom > height ? height : bottom;
  glEnable(GL_SCISSOR_TEST);
  glScissor(left, height - bottom, right > left ? right - left : 0,
            bottom > top ? bottom - top : 0);
}
int vr_clear_region(float x, float y, float w, float h) {
  if (!current)
    return -3;
  set_clip(1, x, y, w, h);
  glClearColor(0, 0, 0, 0);
  glClear(GL_COLOR_BUFFER_BIT);
  glDisable(GL_SCISSOR_TEST);
  return glGetError() ? fail("GLES native view region") : 0;
}
int vr_clear(float r, float g, float b, float a) {
  if (!current)
    return -3;
  glDisable(GL_SCISSOR_TEST);
  glClearColor(r * a, g * a, b * a, a);
  glClear(GL_COLOR_BUFFER_BIT);
  return glGetError() ? fail("GLES clear") : 0;
}
int vr_shapes(const float *data, int count, int clipped, float x, float y,
              float w, float h) {
  if (!current || !data || count < 1 || count > 65536)
    return -3;
  if (init_renderer())
    return -3;
  glUseProgram(scene_program);
  glUniform2f(glGetUniformLocation(scene_program, "uViewport"), width / scale,
              height / scale);
  glUniform1f(glGetUniformLocation(scene_program, "uPixelSize"), 1 / scale);
  glBindVertexArray(vao);
  glBindBuffer(GL_ARRAY_BUFFER, vbo);
  glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)count * 20 * sizeof(float), data,
               GL_STREAM_DRAW);
  for (GLuint i = 0; i < 5; i++) {
    glEnableVertexAttribArray(i);
    glVertexAttribPointer(i, 4, GL_FLOAT, GL_FALSE, 20 * sizeof(float),
                          (void *)((uintptr_t)i * 4 * sizeof(float)));
    glVertexAttribDivisor(i, 1);
  }
  set_clip(clipped, x, y, w, h);
  glDrawArraysInstanced(GL_TRIANGLES, 0, 6, count);
  og_gl_count_draw();
  return glGetError() ? fail("GLES geometry") : 0;
}
unsigned int vr_upload(const unsigned char *pixels, int w, int h, int stride,
                       int bgra) {
  if (!current || !pixels || w < 1 || h < 1 || stride < w * 4)
    return 0;
  GLuint texture;
  glGenTextures(1, &texture);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  const unsigned char *source = pixels;
  unsigned char *converted = NULL;
  if (bgra || stride != w * 4) {
    converted = malloc((size_t)w * h * 4);
    if (!converted) {
      glDeleteTextures(1, &texture);
      return 0;
    }
    for (int y = 0; y < h; y++)
      for (int x = 0; x < w; x++) {
        const unsigned char *s = pixels + (size_t)y * stride + x * 4;
        unsigned char *d = converted + ((size_t)y * w + x) * 4;
        d[0] = s[bgra ? 2 : 0];
        d[1] = s[1];
        d[2] = s[bgra ? 0 : 2];
        d[3] = s[3];
      }
    source = converted;
  }
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glPixelStorei(GL_UNPACK_ROW_LENGTH, 0);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, w, h, 0, GL_RGBA, GL_UNSIGNED_BYTE,
               source);
  free(converted);
  if (glGetError()) {
    fail("GLES texture upload");
    glDeleteTextures(1, &texture);
    return 0;
  }
  return texture;
}
unsigned int vr_create_texture(void) {
  if (!current)
    return 0;
  GLuint texture = 0;
  glGenTextures(1, &texture);
  if (!texture)
    return 0;
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  if (glGetError()) {
    fail("GLES texture create");
    glDeleteTextures(1, &texture);
    return 0;
  }
  return texture;
}
int vr_texture_styled(unsigned int texture, float x, float y, float w, float h,
                      int clipped, float cx, float cy, float cw, float ch,
                      float radius, float fade) {
  if (!current)
    return -3;
  if (init_renderer())
    return -3;
  if (!current || !texture)
    return -3;
  glUseProgram(texture_program);
  glUniform2f(glGetUniformLocation(texture_program, "uViewport"), width / scale,
              height / scale);
  glUniform4f(glGetUniformLocation(texture_program, "uRect"), x, y, w, h);
  glUniform4f(glGetUniformLocation(texture_program, "uStyle"), radius, fade,
              1.0f / scale, 0.0f);
  glUniform1i(glGetUniformLocation(texture_program, "uTexture"), 0);
  glBindVertexArray(vao);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  set_clip(clipped, cx, cy, cw, ch);
  glDrawArrays(GL_TRIANGLES, 0, 6);
  og_gl_count_draw();
  return glGetError() ? fail("GLES label") : 0;
}
int vr_texture(unsigned int texture, float x, float y, float w, float h,
               int clipped, float cx, float cy, float cw, float ch) {
  return vr_texture_styled(texture, x, y, w, h, clipped, cx, cy, cw, ch, 0.0f,
                           0.0f);
}
void vr_delete(unsigned int texture) {
  if (current && texture)
    glDeleteTextures(1, &texture);
}

void vr_release(void) {
  if (!current)
    return;
  if (scene_program)
    glDeleteProgram(scene_program);
  if (texture_program)
    glDeleteProgram(texture_program);
  if (vbo)
    glDeleteBuffers(1, &vbo);
  if (vao)
    glDeleteVertexArrays(1, &vao);
  scene_program = texture_program = vao = vbo = 0;
}
