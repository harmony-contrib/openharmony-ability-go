//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "shaping.h"
*/
import "C"
import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"math"
	"runtime"
	"strings"
	"sync"
	"unsafe"
	"weak"
)

type fontKey struct {
	typeface          uintptr
	size, scale, skew float32
	bold              bool
}

var faceCache struct {
	sync.Mutex
	values map[fontKey]weak.Pointer[nativeFace]
}

func internFace(font unsafe.Pointer, metrics typography.FontMetrics) *nativeFace {
	k := C.og_font_key(font)
	key := fontKey{uintptr(k.typeface), float32(k.size), float32(k.scale), float32(k.skew), k.bold != 0}
	faceCache.Lock()
	defer faceCache.Unlock()
	if face := faceCache.values[key].Value(); key.typeface != 0 && face != nil {
		C.og_font_free(font)
		return face
	}
	face := &nativeFace{font: font, metrics: metrics}
	runtime.AddCleanup(face, freeFace, font)
	if len(faceCache.values) > 2048 {
		clear(faceCache.values)
	}
	if faceCache.values == nil {
		faceCache.values = make(map[fontKey]weak.Pointer[nativeFace])
	}
	if key.typeface != 0 {
		faceCache.values[key] = weak.Make(face)
	}
	return face
}

type nativeFace struct {
	font    unsafe.Pointer
	metrics typography.FontMetrics
}

func (f *nativeFace) Metrics() typography.FontMetrics { return f.metrics }
func freeFace(p unsafe.Pointer)                       { C.og_font_free(p) }
func (f *nativeFace) Glyph(id uint32, scale, dx float64) (typography.GlyphImage, error) {
	var out C.OGGlyphImage
	if C.og_font_glyph(f.font, C.uint32_t(id), C.double(scale), C.double(dx), &out) != 0 {
		return typography.GlyphImage{}, fmt.Errorf("ability typography: glyph rasterization failed")
	}
	runtime.KeepAlive(f)
	defer C.og_glyph_free(&out)
	w, h := int(out.width), int(out.height)
	rgba := C.GoBytes(unsafe.Pointer(out.pixels), C.int(w*h*4))
	color := false
	for i := 0; i < len(rgba); i += 4 {
		if rgba[i] != rgba[i+1] || rgba[i+1] != rgba[i+2] {
			color = true
			break
		}
	}
	pixels := rgba
	if !color {
		pixels = make([]byte, w*h)
		for i := range pixels {
			pixels[i] = rgba[i*4+3]
		}
	}
	return typography.GlyphImage{Pixels: pixels, Width: w, Height: h, Left: int(out.left), Top: int(out.top), Color: color}, nil
}

// Shape returns owned Go arrays and native font faces. No borrowed typography
// array, builder string, or native glyph pointer escapes its call.
func (p *Platform) Shape(req typography.ShapeRequest) (typography.Layout, error) {
	if math.IsNaN(req.Width) || math.IsInf(req.Width, 0) || strings.ContainsRune(req.Text, 0) {
		return typography.Layout{}, fmt.Errorf("ability typography: invalid text or width")
	}
	rtl, words := 0, 0
	if req.RTL {
		rtl = 1
	}
	if req.WholeWords {
		words = 1
	}
	builder := C.og_shape_begin(C.int(rtl), C.int(words))
	if builder == nil {
		return typography.Layout{}, fmt.Errorf("ability typography: cannot create shaper")
	}
	pending := true
	defer func() {
		if pending {
			C.og_shape_abort(builder)
		}
	}()
	add := func(value string, style typography.Style) error {
		if value == "" {
			return nil
		}
		if style.Size <= 0 {
			style.Size = 14
		}
		if style.Weight <= 0 {
			style.Weight = 400
		}
		text, family, language, features := C.CString(value), C.CString(style.Family), C.CString(style.Language), C.CString(style.Features)
		defer C.free(unsafe.Pointer(text))
		defer C.free(unsafe.Pointer(family))
		defer C.free(unsafe.Pointer(language))
		defer C.free(unsafe.Pointer(features))
		italic := 0
		if style.Italic {
			italic = 1
		}
		styleC := C.OGStyle{size: C.double(style.Size), weight: C.double(style.Weight), spacing: C.double(style.LetterSpacing), italic: C.int(italic), family: family, language: language, features: features}
		if C.og_shape_add(builder, text, styleC) != 0 {
			return fmt.Errorf("ability typography: invalid style or native allocation failed")
		}
		return nil
	}
	runes := []rune(req.Text)
	at := 0
	for _, span := range req.Spans {
		if span.Start < at || span.End < span.Start || span.End > len(runes) {
			return typography.Layout{}, fmt.Errorf("ability typography: invalid style range")
		}
		if err := add(string(runes[at:span.Start]), req.Style); err != nil {
			return typography.Layout{}, err
		}
		if span.ObjectWidth > 0 {
			for range span.End - span.Start {
				if C.og_shape_object(builder, C.double(span.ObjectWidth), C.double(span.ObjectHeight), C.double(span.ObjectDescent)) != 0 {
					return typography.Layout{}, fmt.Errorf("ability typography: invalid inline object")
				}
			}
		} else if err := add(string(runes[span.Start:span.End]), span.Style); err != nil {
			return typography.Layout{}, err
		}
		at = span.End
	}
	if err := add(string(runes[at:]), req.Style); err != nil {
		return typography.Layout{}, err
	}
	native := C.og_shape_finish(builder, C.double(req.Width))
	pending = false
	if native == nil {
		return typography.Layout{}, fmt.Errorf("ability typography: native shaping failed")
	}
	defer C.og_shape_free(native)
	// Native indices use UTF-16 code units. A supplementary-plane character is
	// one rune to frameworks and two units to the system text engine.
	offsets := []int{0}
	units := 0
	for _, r := range runes {
		units++
		if r > 0xffff {
			units++
		}
		offsets = append(offsets, units)
	}
	indices := []int{0}
	for i, r := range runes {
		indices = append(indices, i+1)
		if r > 0xffff {
			indices[len(indices)-1] = i
			indices = append(indices, i+1)
		}
	}
	index := func(n C.size_t) int { return indices[min(int(n), len(indices)-1)] }
	layout := typography.Layout{Lines: make([]typography.Line, int(native.count))}
	for i, line := range unsafe.Slice(native.lines, int(native.count)) {
		l := &layout.Lines[i]
		l.Start, l.End = index(line.start), index(line.end)
		l.Carets = make([]float64, l.End-l.Start+1)
		carets := unsafe.Slice(line.carets, int(line.end-line.start)+1)
		for j := range l.Carets {
			l.Carets[j] = float64(carets[min(max(offsets[l.Start+j]-int(line.start), 0), len(carets)-1)])
		}
		l.Runs = make([]typography.Run, int(line.count))
		for j := range l.Runs {
			nr := &unsafe.Slice(line.runs, int(line.count))[j]
			m := nr.metrics
			face := internFace(C.og_shape_take_font(nr), typography.FontMetrics{Size: float64(m.size), Ascent: float64(m.ascent), Descent: float64(m.descent), LineGap: float64(m.gap), UnderlineTop: float64(m.underline_top), UnderlineThickness: float64(m.underline_thick), StrikeTop: float64(m.strike_top), StrikeThickness: float64(m.strike_thick)})
			run := &l.Runs[j]
			run.Face = face
			run.Start, run.End = index(nr.start), index(nr.end)
			run.Glyphs = make([]typography.Glyph, int(nr.count))
			for k, g := range unsafe.Slice(nr.glyphs, int(nr.count)) {
				run.Glyphs[k] = typography.Glyph{ID: uint32(g.id), Cluster: index(C.size_t(g.cluster)), X: float64(g.x), Y: float64(g.y), Advance: float64(g.advance), RTL: g.rtl != 0}
			}
		}
	}
	return layout, nil
}
