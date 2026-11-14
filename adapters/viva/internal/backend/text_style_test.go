package viva

import (
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/gfx"
	"testing"
)

type styleProvider struct {
	gridProvider
	shapes int
}

func (p *styleProvider) Shape(r typography.ShapeRequest) (typography.Layout, error) {
	p.shapes++
	width := 10.0
	if r.Style.Italic {
		width = 12
	}
	return typography.Layout{Lines: []typography.Line{{Carets: []float64{0, width, 2 * width}}}}, nil
}
func TestStyledTextMeasuresMatchingFaceAndCachesSeparately(t *testing.T) {
	p := &styleProvider{}
	e := newTextEngine(p)
	if e.Width("ab", 16, 400) != 20 || e.WidthStyle("ab", 16, 400, true) != 24 {
		t.Fatal("wrong styled width")
	}
	if e.CaretStyle("ab", 16, 400, true, 1) != 12 || e.OffsetAtStyle("ab", 16, 400, true, 23) != 2 {
		t.Fatal("styled hit testing")
	}
	spans := e.SelectionStyle(nil, "ab", 16, 400, true, 0, 2)
	if len(spans) != 1 || spans[0].Width != 24 || p.shapes != 2 {
		t.Fatal(spans, p.shapes)
	}
	e.SetFontFamily("new family")
	e.Width("ab", 16, 400)
	if p.shapes != 3 {
		t.Fatal("family change retained stale layout")
	}
	m := e.MonoCell(16, gfx.MonoFace(0))
	if m.Advance <= 0 || m.Ascent <= 0 {
		t.Fatal(m)
	}
}

func TestTextBitmapUsesStyledNativePixels(t *testing.T) {
	p := &styleProvider{}
	e := newTextEngine(p)
	bitmap, err := e.RasterizeText("a", gfx.TextStyle{Size: 16, Italic: true, Color: gfx.RGB(255, 0, 0)}, 1, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.styles) != 1 || !p.styles[0].Italic || bitmap.Pix[(5*10)*4+2] != 255 || bitmap.Pix[(5*10)*4] != 0 {
		t.Fatal("native style or BGRA conversion lost")
	}
	if _, err := e.RasterizeText("a", gfx.TextStyle{Size: 16}, 0, 10, 10); err == nil {
		t.Fatal("invalid scale accepted")
	}
}
