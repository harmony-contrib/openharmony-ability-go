//go:build openharmony && cgo

#define _POSIX_C_SOURCE 200809L
#include "shaping.h"
#include <math.h>
#include <native_drawing/drawing_bitmap.h>
#include <native_drawing/drawing_brush.h>
#include <native_drawing/drawing_canvas.h>
#include <native_drawing/drawing_font.h>
#include <native_drawing/drawing_font_collection.h>
#include <native_drawing/drawing_point.h>
#include <native_drawing/drawing_rect.h>
#include <native_drawing/drawing_register_font.h>
#include <native_drawing/drawing_text_blob.h>
#include <native_drawing/drawing_text_line.h>
#include <native_drawing/drawing_text_run.h>
#include <native_drawing/drawing_text_typography.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>

static pthread_mutex_t fonts_lock = PTHREAD_MUTEX_INITIALIZER;
static OH_Drawing_FontCollection *registered_fonts;
static size_t registered_bytes;
typedef struct FontData {
  void *bytes;
  struct FontData *next;
} FontData;
static FontData *font_data;
static OH_Drawing_FontCollection *fonts(void) {
  if (!registered_fonts)
    registered_fonts = OH_Drawing_CreateSharedFontCollection();
  return registered_fonts;
}
int og_font_register(const unsigned char *data, size_t size,
                     const char *family) {
  if (!data || !size || size > 32 * 1024 * 1024 || !family || !*family)
    return -1;
  pthread_mutex_lock(&fonts_lock);
  if (size > 64 * 1024 * 1024 - registered_bytes || !fonts()) {
    pthread_mutex_unlock(&fonts_lock);
    return -1;
  }
  FontData *owned = calloc(1, sizeof(*owned));
  if (!owned) {
    pthread_mutex_unlock(&fonts_lock);
    return -1;
  }
  owned->bytes = malloc(size);
  if (!owned->bytes) {
    free(owned);
    pthread_mutex_unlock(&fonts_lock);
    return -1;
  }
  memcpy(owned->bytes, data, size);
  int code = (int)OH_Drawing_RegisterFontBuffer(registered_fonts, family,
                                                owned->bytes, size);
  if (code) {
    free(owned->bytes);
    free(owned);
  } else {
    owned->next = font_data;
    font_data = owned;
    registered_bytes += size;
  }
  pthread_mutex_unlock(&fonts_lock);
  return code;
}
struct OGBuilder {
  OH_Drawing_TypographyStyle *style;
  OH_Drawing_FontCollection *fonts;
  OH_Drawing_TypographyCreate *builder;
};
OGBuilder *og_shape_begin(int rtl, int words) {
  OGBuilder *b = calloc(1, sizeof(*b));
  if (!b)
    return NULL;
  pthread_mutex_lock(&fonts_lock);
  b->style = OH_Drawing_CreateTypographyStyle();
  b->fonts = fonts();
  if (!b->style || !b->fonts) {
    og_shape_abort(b);
    return NULL;
  }
  OH_Drawing_SetTypographyTextDirection(b->style, rtl ? TEXT_DIRECTION_RTL
                                                      : TEXT_DIRECTION_LTR);
  OH_Drawing_SetTypographyTextAlign(b->style, TEXT_ALIGN_LEFT);
  // BREAK_WORD permits grapheme boundaries; NORMAL keeps whole words.
  OH_Drawing_SetTypographyTextWordBreakType(
      b->style, words ? WORD_BREAK_TYPE_NORMAL : WORD_BREAK_TYPE_BREAK_WORD);
  b->builder = OH_Drawing_CreateTypographyHandler(b->style, b->fonts);
  if (!b->builder) {
    og_shape_abort(b);
    return NULL;
  }
  return b;
}
void og_shape_abort(OGBuilder *b) {
  if (!b)
    return;
  if (b->builder)
    OH_Drawing_DestroyTypographyHandler(b->builder);
  if (b->style)
    OH_Drawing_DestroyTypographyStyle(b->style);
  free(b);
  pthread_mutex_unlock(&fonts_lock);
}
int og_shape_object(OGBuilder *b, double w, double h, double descent) {
  if (!b || !isfinite(w) || !isfinite(h) || !isfinite(descent) || w <= 0 ||
      w > 1000000 || h < 0 || descent < 0 || h + descent > 1000000)
    return -1;
  OH_Drawing_PlaceholderSpan span = {.width = w,
                                     .height = h + descent,
                                     .alignment = ALIGNMENT_OFFSET_AT_BASELINE,
                                     .baseline = TEXT_BASELINE_ALPHABETIC,
                                     .baselineOffset = h};
  OH_Drawing_TypographyHandlerAddPlaceholder(b->builder, &span);
  return 0;
}
int og_shape_add(OGBuilder *b, const char *text, OGStyle input) {
  if (!b || !text || !isfinite(input.size) || !isfinite(input.weight) ||
      !isfinite(input.spacing) || input.size <= 0 || input.size > 1024)
    return -1;
  OH_Drawing_TextStyle *s = OH_Drawing_CreateTextStyle();
  if (!s)
    return -1;
  OH_Drawing_SetTextStyleFontSize(s, input.size);
  int weight = (int)(input.weight / 100) - 1;
  if (weight < 0)
    weight = 3;
  if (weight > 8)
    weight = 8;
  OH_Drawing_SetTextStyleFontWeight(s, weight);
  OH_Drawing_SetTextStyleColor(s, input.colored ? input.color : 0xffffffff);
  OH_Drawing_SetTextStyleFontStyle(s, input.italic ? FONT_STYLE_ITALIC
                                                   : FONT_STYLE_NORMAL);
  OH_Drawing_SetTextStyleLetterSpacing(s, input.spacing);
  if (input.family && *input.family) {
    char *names = strdup(input.family), *save = NULL;
    if (!names) {
      OH_Drawing_DestroyTextStyle(s);
      return -1;
    }
    const char *list[32];
    int n = 0;
    for (char *v = strtok_r(names, ",", &save); v && n < 32;
         v = strtok_r(NULL, ",", &save)) {
      while (*v == ' ')
        v++;
      list[n++] = v;
    }
    if (n)
      OH_Drawing_SetTextStyleFontFamilies(s, n, list);
    free(names);
  }
  if (input.language && *input.language)
    OH_Drawing_SetTextStyleLocale(s, input.language);
  if (input.features && *input.features) {
    char *features = strdup(input.features), *save = NULL;
    if (!features) {
      OH_Drawing_DestroyTextStyle(s);
      return -1;
    }
    for (char *v = strtok_r(features, ",", &save); v;
         v = strtok_r(NULL, ",", &save)) {
      while (*v == ' ')
        v++;
      char *eq = strchr(v, '=');
      int val = 1;
      if (eq) {
        *eq = 0;
        val = atoi(eq + 1);
      }
      if (strlen(v) == 4)
        OH_Drawing_TextStyleAddFontFeature(s, v, val);
    }
    free(features);
  }
  OH_Drawing_TypographyHandlerPushTextStyle(b->builder, s);
  OH_Drawing_TypographyHandlerAddText(b->builder, text);
  OH_Drawing_TypographyHandlerPopTextStyle(b->builder);
  OH_Drawing_DestroyTextStyle(s);
  return 0;
}
static void metrics(OH_Drawing_Font *f, OGFontMetrics *m) {
  OH_Drawing_Font_Metrics v = {0};
  OH_Drawing_FontGetMetrics(f, &v);
  *m = (OGFontMetrics){OH_Drawing_FontGetTextSize(f),
                       -v.ascent,
                       v.descent,
                       v.leading,
                       -v.underlinePosition,
                       v.underlineThickness,
                       -v.strikeoutPosition,
                       v.strikeoutThickness};
}
void *og_shape_take_font(OGRun *r) {
  void *f = r->font;
  r->font = NULL;
  return f;
}
OGFontKey og_font_key(void *f) {
  return (OGFontKey){(uintptr_t)OH_Drawing_FontGetTypeface(f),
                     OH_Drawing_FontGetTextSize(f), OH_Drawing_FontGetScaleX(f),
                     OH_Drawing_FontGetTextSkewX(f),
                     OH_Drawing_FontIsFakeBoldText(f)};
}
void og_font_free(void *f) {
  if (f)
    OH_Drawing_FontDestroy(f);
}
void og_shape_free(OGShape *s) {
  if (!s)
    return;
  for (size_t i = 0; s->lines && i < s->count; i++) {
    OGLine *l = &s->lines[i];
    for (size_t j = 0; j < l->count; j++) {
      og_font_free(l->runs[j].font);
      free(l->runs[j].glyphs);
    }
    free(l->runs);
    free(l->carets);
  }
  free(s->lines);
  free(s);
}
/* TextLine/Run string-index APIs in the system SkParagraph expose visitor
 * glyph/cluster indices. They cannot be treated as UTF-16 offsets (ligatures,
 * surrogate pairs and fallback change the counts). Use the paragraph's UTF-16
 * range geometry and hit testing for the document mapping instead. */
static size_t character_at(OH_Drawing_Typography *t, double x, double y) {
  OH_Drawing_PositionAndAffinity *p =
      OH_Drawing_TypographyGetGlyphPositionAtCoordinateWithCluster(t, x, y);
  if (!p)
    return 0;
  size_t index = OH_Drawing_GetPositionFromPositionAndAffinity(p);
  OH_Drawing_DestroyPositionAndAffinity(p);
  return index;
}
static void text_carets(OH_Drawing_Typography *t, OGLine *l) {
  size_t at = l->start;
  double trailing = 0;
  while (at < l->end) {
    size_t end = at + 1;
    OH_Drawing_TextBox *boxes = NULL;
    // Native range geometry is empty when either edge splits a grapheme,
    // including surrogate pairs and combining sequences. Grow to the first
    // complete cluster, then snap its internal UTF-16 boundaries to its lead.
    for (;;) {
      boxes = OH_Drawing_TypographyGetRectsForRange(
          t, at, end, RECT_HEIGHT_STYLE_TIGHT, RECT_WIDTH_STYLE_TIGHT);
      if (boxes && OH_Drawing_GetSizeOfTextBox(boxes))
        break;
      if (boxes)
        OH_Drawing_TypographyDestroyTextBox(boxes);
      boxes = NULL;
      if (end == l->end)
        break;
      end++;
    }
    if (boxes) {
      float left = OH_Drawing_GetLeftFromTextBox(boxes, 0),
            right = OH_Drawing_GetRightFromTextBox(boxes, 0);
      bool rtl = OH_Drawing_GetTextDirectionFromTextBox(boxes, 0) ==
                 TEXT_DIRECTION_RTL;
      double leading = rtl ? right : left;
      trailing = rtl ? left : right;
      for (size_t k = at; k < end; k++)
        l->carets[k - l->start] = leading;
      l->carets[end - l->start] = trailing;
      OH_Drawing_TypographyDestroyTextBox(boxes);
    } else {
      for (size_t k = at; k <= end; k++)
        l->carets[k - l->start] = trailing;
    }
    at = end;
  }
}

void *og_shape_build(OGBuilder *b) {
  if (!b)
    return NULL;
  OH_Drawing_Typography *t = OH_Drawing_CreateTypography(b->builder);
  og_shape_abort(b);
  return t;
}
OGShape *og_shape_finish(OGBuilder *b, double width) {
  OH_Drawing_Typography *t = og_shape_build(b);
  if (!t)
    return NULL;
  OH_Drawing_TypographyLayout(t, width > 0 ? width : 1000000);
  OH_Drawing_Array *lines = OH_Drawing_TypographyGetTextLines(t);
  OGShape *s = calloc(1, sizeof(*s));
  if (!lines || !s)
    goto error;
  s->count = OH_Drawing_TypographyGetLineCount(t);
  if (s->count > 65536)
    goto error;
  s->lines = calloc(s->count, sizeof(*s->lines));
  if (s->count && !s->lines)
    goto error;
  for (size_t i = 0; i < s->count; i++) {
    OH_Drawing_TextLine *line = OH_Drawing_GetTextLineByIndex(lines, i);
    OGLine *l = &s->lines[i];
    OH_Drawing_LineMetrics lm = {0};
    if (!OH_Drawing_TypographyGetLineMetricsAt(t, (int)i, &lm))
      goto error;
    l->start = lm.startIndex;
    l->end = lm.endIndex;
    if (l->end < l->start || l->end - l->start > 1000000)
      goto error;
    l->carets = calloc(l->end - l->start + 1, sizeof(double));
    if (!l->carets)
      goto error;
    text_carets(t, l);
    OH_Drawing_Array *runs = OH_Drawing_TextLineGetGlyphRuns(line);
    if (!runs)
      continue;
    size_t count = 0;
    while (count < 65536 && OH_Drawing_GetRunByIndex(runs, count))
      count++;
    l->runs = calloc(count, sizeof(*l->runs));
    if (count && !l->runs) {
      OH_Drawing_DestroyRuns(runs);
      goto error;
    }
    l->count = count;
    double pen = lm.x;
    for (size_t j = 0; j < count; j++) {
      OH_Drawing_Run *run = OH_Drawing_GetRunByIndex(runs, j);
      OGRun *r = &l->runs[j];
      r->font = OH_Drawing_GetRunFont(run);
      if (!r->font) {
        OH_Drawing_DestroyRuns(runs);
        goto error;
      }
      metrics(r->font, &r->metrics);
      r->count = OH_Drawing_GetRunGlyphCount(run);
      if (r->count > 1000000) {
        OH_Drawing_DestroyRuns(runs);
        goto error;
      }
      r->glyphs = calloc(r->count, sizeof(*r->glyphs));
      if (r->count && !r->glyphs) {
        OH_Drawing_DestroyRuns(runs);
        goto error;
      }
      OH_Drawing_Array *gs = OH_Drawing_GetRunGlyphs(run, 0, 0),
                       *ps = OH_Drawing_GetRunPositions(run, 0, 0),
                       *as = OH_Drawing_GetRunGlyphAdvances(run, 0, 0);
      int rtl = OH_Drawing_GetRunTextDirection(run) == TEXT_DIRECTION_RTL;
      float ra = 0, rd = 0, rl = 0;
      double run_width = OH_Drawing_GetRunTypographicBounds(run, &ra, &rd, &rl),
             origin = 0;
      for (size_t k = 0; k < r->count; k++) {
        float x = 0;
        OH_Drawing_PointGetX(OH_Drawing_GetRunPositionsByIndex(ps, k), &x);
        if (!k || x < origin)
          origin = x;
      }
      r->start = l->end;
      r->end = l->start;
      for (size_t k = 0; k < r->count; k++) {
        float x = 0, y = 0, advance = 0;
        OH_Drawing_Point *pos = OH_Drawing_GetRunPositionsByIndex(ps, k),
                         *adv = OH_Drawing_GetRunGlyphAdvanceByIndex(as, k);
        OH_Drawing_PointGetX(pos, &x);
        OH_Drawing_PointGetY(pos, &y);
        OH_Drawing_PointGetX(adv, &advance);
        double absolute_x = pen + x - origin,
               epsilon = fmin(fabs(advance) / 4, 0.01),
               hit_y = lm.y + lm.height / 2;
        size_t a = character_at(t, absolute_x + epsilon, hit_y),
               z = character_at(t, absolute_x + advance - epsilon, hit_y);
        size_t cluster = a < z ? a : z, cluster_end = a > z ? a : z;
        if (advance == 0 && k) {
          cluster = r->glyphs[k - 1].cluster;
          cluster_end = cluster;
        }
        if (cluster < l->start)
          cluster = l->start;
        if (cluster > l->end)
          cluster = l->end;
        if (cluster_end > l->end)
          cluster_end = l->end;
        if (cluster < r->start)
          r->start = cluster;
        if (cluster_end > r->end)
          r->end = cluster_end;
        r->glyphs[k] = (OGGlyph){OH_Drawing_GetRunGlyphsByIndex(gs, k),
                                 (uint32_t)cluster,
                                 absolute_x,
                                 y,
                                 advance,
                                 rtl};
      }
      if (r->end < r->start)
        r->end = r->start;
      pen += run_width;
      OH_Drawing_DestroyRunGlyphs(gs);
      OH_Drawing_DestroyRunPositions(ps);
      OH_Drawing_DestroyRunGlyphAdvances(as);
    }
    OH_Drawing_DestroyRuns(runs);
  }
  OH_Drawing_DestroyTextLines(lines);
  OH_Drawing_DestroyTypography(t);
  return s;
error:
  if (lines)
    OH_Drawing_DestroyTextLines(lines);
  OH_Drawing_DestroyTypography(t);
  og_shape_free(s);
  return NULL;
}

int og_font_glyph(void *original, uint32_t gid, double scale, double dx,
                  OGGlyphImage *out) {
  if (!original || gid > 65535 || scale <= 0 || scale > 16 || !out)
    return -1;
  OH_Drawing_Font *font = OH_Drawing_FontCreate();
  if (!font)
    return -1;
  OH_Drawing_FontSetTypeface(font, OH_Drawing_FontGetTypeface(original));
  OH_Drawing_FontSetTextSize(font,
                             OH_Drawing_FontGetTextSize(original) * scale);
  OH_Drawing_FontSetTextSkewX(font, OH_Drawing_FontGetTextSkewX(original));
  OH_Drawing_FontSetScaleX(font, OH_Drawing_FontGetScaleX(original));
  OH_Drawing_FontSetFakeBoldText(font, OH_Drawing_FontIsFakeBoldText(original));
  OH_Drawing_FontSetHinting(font, OH_Drawing_FontGetHinting(original));
  OH_Drawing_FontSetSubpixel(font, true);
  uint16_t glyph = gid;
  OH_Drawing_Array *bounds = OH_Drawing_RectCreateArray(1);
  OH_Drawing_Rect *box = NULL;
  if (!bounds || OH_Drawing_FontGetBounds(font, &glyph, 1, bounds) ||
      OH_Drawing_RectGetArrayElement(bounds, 0, &box))
    goto error;
  int left = floorf(OH_Drawing_RectGetLeft(box) + dx) - 1,
      top = floorf(OH_Drawing_RectGetTop(box)) - 1;
  int width = ceilf(OH_Drawing_RectGetRight(box) + dx) - left + 1,
      height = ceilf(OH_Drawing_RectGetBottom(box)) - top + 1;
  if (width <= 2 || height <= 2) {
    OH_Drawing_RectDestroyArray(bounds);
    OH_Drawing_FontDestroy(font);
    memset(out, 0, sizeof(*out));
    return 0;
  }
  if (width > 4096 || height > 4096)
    goto error;
  OH_Drawing_Bitmap *bitmap = OH_Drawing_BitmapCreate();
  OH_Drawing_BitmapFormat format = {COLOR_FORMAT_RGBA_8888,
                                    ALPHA_FORMAT_PREMUL};
  OH_Drawing_BitmapBuild(bitmap, width, height, &format);
  OH_Drawing_Canvas *canvas = OH_Drawing_CanvasCreate();
  OH_Drawing_CanvasBind(canvas, bitmap);
  OH_Drawing_CanvasClear(canvas, 0);
  OH_Drawing_Brush *brush = OH_Drawing_BrushCreate();
  OH_Drawing_BrushSetColor(brush, 0xffffffff);
  OH_Drawing_BrushSetAntiAlias(brush, true);
  OH_Drawing_CanvasAttachBrush(canvas, brush);
  OH_Drawing_TextBlob *blob = OH_Drawing_TextBlobCreateFromText(
      &glyph, sizeof(glyph), font, TEXT_ENCODING_GLYPH_ID);
  if (blob)
    OH_Drawing_CanvasDrawTextBlob(canvas, blob, dx - left, -top);
  size_t bytes = (size_t)width * height * 4;
  unsigned char *pixels = malloc(bytes);
  const void *src = OH_Drawing_BitmapGetPixels(bitmap);
  if (pixels && src)
    memcpy(pixels, src, bytes);
  else {
    free(pixels);
    pixels = NULL;
  }
  OH_Drawing_TextBlobDestroy(blob);
  OH_Drawing_CanvasDetachBrush(canvas);
  OH_Drawing_BrushDestroy(brush);
  OH_Drawing_CanvasDestroy(canvas);
  OH_Drawing_BitmapDestroy(bitmap);
  OH_Drawing_RectDestroyArray(bounds);
  OH_Drawing_FontDestroy(font);
  if (!pixels)
    return -1;
  *out = (OGGlyphImage){left, top, width, height, pixels};
  return 0;
error:
  if (bounds)
    OH_Drawing_RectDestroyArray(bounds);
  OH_Drawing_FontDestroy(font);
  return -1;
}
void og_glyph_free(OGGlyphImage *v) {
  free(v->pixels);
  memset(v, 0, sizeof(*v));
}
