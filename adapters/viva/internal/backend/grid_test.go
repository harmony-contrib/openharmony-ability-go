package viva

import (
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"image"
	"image/color"
	"testing"
)

type gridProvider struct{ styles []typography.Style }

func (*gridProvider) Measure(v string, s typography.Style) (typography.Metrics, error) {
	return typography.Metrics{Width: float64(len([]rune(v))) * 5, Ascent: 8, Descent: 2}, nil
}
func (p *gridProvider) Rasterize(v string, s typography.Style, _ float64) (typography.Image, error) {
	p.styles = append(p.styles, s)
	img := image.NewRGBA(image.Rect(0, 0, len([]rune(v))*5, 10))
	c := color.NRGBA{R: uint8(s.TextColor >> 16), G: uint8(s.TextColor >> 8), B: uint8(s.TextColor), A: uint8(s.TextColor >> 24)}
	for y := 0; y < 10; y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.Set(x, y, c)
		}
	}
	return typography.Image{Pixels: img, Baseline: 8}, nil
}
func TestGridPlacesAndCachesStyledRuns(t *testing.T) {
	p := new(gridProvider)
	d := new(pictureDevice)
	a := &Adapter{device: d, text: newTextEngine(p)}
	l := app.BackendTextLabel{Value: "AB中", Width: 40, Height: 20, FontSize: 10, Weight: 400, Mono: true, CellWidth: 10, Runs: []gfx.TextRun{{Bytes: 2, Cells: 2, Color: gfx.RGB(255, 0, 0)}, {Column: 2, Bytes: 3, Cells: 2, Color: gfx.RGB(0, 255, 0), Weight: 700, Italic: true, Underline: true}}}
	if err := a.setLabels([]app.BackendTextLabel{l}, 1); err != nil {
		t.Fatal(err)
	}
	if len(p.styles) != 3 || p.styles[2].Weight != 700 || !p.styles[2].Italic {
		t.Fatal("lost grid styles", p.styles)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	l.X = 100
	if err := a.setLabels([]app.BackendTextLabel{l}, 1); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if len(p.styles) != 3 || d.uploads != 1 || d.bounds.X != 100 || d.bounds.Width != 40 {
		t.Fatal("grid movement rebuilt glyphs", len(p.styles), d)
	}
	l.Runs[1].Color = gfx.RGB(0, 0, 255)
	if err := a.setLabels([]app.BackendTextLabel{l}, 1); err != nil {
		t.Fatal(err)
	}
	if len(p.styles) != 6 {
		t.Fatal("style change reused stale glyphs")
	}
}
func TestPlacedEditorUsesFrameworkCaretWithoutDuplicateText(t *testing.T) {
	p := new(gridProvider)
	a := &Adapter{device: new(pictureDevice), text: newTextEngine(p), input: &app.BackendTextInput{Placed: true, FontSize: 16, CaretX: 44, CaretY: 88, CaretWidth: 2, CaretHeight: 22, State: app.BackendTextState{Value: "multiline"}}}
	if err := a.renderEditor(host.Frame{Surface: host.Surface{Scale: 2}}); err != nil {
		t.Fatal(err)
	}
	if len(p.styles) != 0 || a.inputCaret.X != 44 || a.inputCaret.Y != 88 || a.inputCaret.Height != 22 {
		t.Fatal("backend duplicated placed text or ignored caret", a.inputCaret)
	}
}
