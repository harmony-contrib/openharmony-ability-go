#ifndef ABILITY_GO_SHAPING_H
#define ABILITY_GO_SHAPING_H
#include <stddef.h>
#include <stdint.h>
typedef struct {
  double size, weight, spacing;
  int italic;
  uint32_t color;
  int colored;
  const char *family, *language, *features;
} OGStyle;
typedef struct {
  double size, ascent, descent, gap, underline_top, underline_thick, strike_top,
      strike_thick;
} OGFontMetrics;
typedef struct {
  uint32_t id, cluster;
  double x, y, advance;
  int rtl;
} OGGlyph;
typedef struct {
  void *font;
  size_t start, end, count;
  OGGlyph *glyphs;
  OGFontMetrics metrics;
} OGRun;
typedef struct {
  size_t start, end, count;
  OGRun *runs;
  double *carets;
} OGLine;
typedef struct {
  size_t count;
  OGLine *lines;
} OGShape;
typedef struct OGBuilder OGBuilder;
int og_font_register(const unsigned char *, size_t, const char *);
OGBuilder *og_shape_begin(int rtl, int words);
int og_shape_object(OGBuilder *, double, double, double);
int og_shape_add(OGBuilder *, const char *, OGStyle);
OGShape *og_shape_finish(OGBuilder *, double width);
void og_shape_abort(OGBuilder *);
void *og_shape_build(OGBuilder *);
void og_shape_free(OGShape *);
void *og_shape_take_font(OGRun *);
void og_font_free(void *);
typedef struct {
  uintptr_t typeface;
  float size, scale, skew;
  int bold;
} OGFontKey;
OGFontKey og_font_key(void *);
typedef struct {
  int left, top, width, height;
  unsigned char *pixels;
} OGGlyphImage;
int og_font_glyph(void *, uint32_t, double scale, double dx, OGGlyphImage *);
void og_glyph_free(OGGlyphImage *);
#endif
