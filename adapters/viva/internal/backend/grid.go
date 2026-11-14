package viva

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	filter "golang.org/x/image/draw"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"unicode/utf8"
)

// rasterGrid makes one glyph texture for a retained grid label. Geometry and
// complete windows remain GPU rendered; cell placement and decorations follow
// the same production rules as Viva's built-in fixed-pitch renderers.
func (a *Adapter) rasterGrid(l app.BackendTextLabel, scale float64) (typography.Image, error) {
	w, h := int(math.Ceil(float64(l.Width)*scale)), int(math.Ceil(float64(l.Height)*scale))
	if w < 1 || h < 1 || w > 16384 || h > 16384 || w*h > 16<<20 {
		return typography.Image{}, fmt.Errorf("viva: grid texture exceeds limit")
	}
	if !(l.CellWidth > 0) {
		l.CellWidth = app.BackendTerminalPreeditCellWidth(l.FontSize)
	}
	family := gfx.MonoFamilyName(l.MonoFace)
	if family == "" {
		family = "monospace"
	}
	if fallbacks := gfx.MonoFallbacks(l.MonoFace); len(fallbacks) > 0 {
		family += "," + strings.Join(fallbacks, ",")
	}
	runs := l.Runs
	if len(runs) == 0 {
		runs = app.BackendTerminalPreeditRuns(nil, l.Value, gfx.Color{Red: float32(l.Color.Red), Green: float32(l.Color.Green), Blue: float32(l.Color.Blue), Alpha: float32(l.Color.Alpha)})
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	baseline := float64(app.BackendLabelBaseline(h, float64(l.FontSize)*scale))
	if l.Baseline > 0 {
		baseline = float64(l.Baseline) * scale
	}
	pitch := float64(l.CellWidth) * scale
	offset := 0
	for _, run := range runs {
		end := offset + int(run.Bytes)
		if run.Bytes < 0 || run.Cells < 0 || end < offset || end > len(l.Value) || !utf8.ValidString(l.Value[offset:end]) {
			return typography.Image{}, fmt.Errorf("viva: invalid fixed-pitch text run")
		}
		text := l.Value[offset:end]
		offset = end
		left, right := float64(run.Column)*pitch, float64(run.Column+run.Cells)*pitch
		box := image.Rect(int(math.Round(left)), 0, int(math.Round(right)), h).Intersect(img.Bounds())
		channel := func(v float32) uint32 { return uint32(min(max(v, 0), 1)*255 + .5) }
		argb := channel(run.Color.Alpha)<<24 | channel(run.Color.Red)<<16 | channel(run.Color.Green)<<8 | channel(run.Color.Blue)
		weight := run.Weight
		if weight <= 0 {
			weight = l.Weight
		}
		if weight <= 0 {
			weight = gfx.WeightRegular
		}
		style := typography.Style{Family: family, Size: float64(l.FontSize), Weight: float64(weight), Italic: run.Italic, HasTextColor: true, TextColor: argb}
		paint := func(value string, x, span float64, fit, center bool) error {
			if value == "" || box.Empty() {
				return nil
			}
			m, err := a.text.provider.Measure(value, style)
			if err != nil {
				return err
			}
			glyph, err := a.text.provider.Rasterize(value, style, scale)
			if err != nil {
				return err
			}
			if glyph.Pixels == nil {
				return fmt.Errorf("viva: empty grid glyph")
			}
			source := glyph.Pixels
			y := int(math.Round(baseline - glyph.Baseline))
			if center {
				x += (span - m.Width*scale) / 2
			}
			target := image.Rect(int(math.Round(x)), y, int(math.Round(x))+source.Bounds().Dx(), y+source.Bounds().Dy())
			if fit && m.Width > 0 {
				target.Max.X = target.Min.X + int(math.Round(span))
				filter.ApproxBiLinear.Scale(img.SubImage(box).(*image.RGBA), target, source, source.Bounds(), draw.Over, nil)
			} else {
				cropped := target.Intersect(box)
				draw.Draw(img, cropped, source, cropped.Min.Sub(target.Min), draw.Over)
			}
			return nil
		}
		ascii := true
		for _, v := range text {
			if v < 32 || v > 126 {
				ascii = false
				break
			}
		}
		switch {
		case run.Ligatures && text != "":
			if err := paint(text, left, right-left, true, false); err != nil {
				return typography.Image{}, err
			}
		case ascii:
			for i := range len(text) {
				if err := paint(text[i:i+1], left+float64(i)*pitch, pitch, false, false); err != nil {
					return typography.Image{}, err
				}
			}
		default:
			if err := paint(text, left, right-left, false, utf8.RuneCountInString(text) == 1); err != nil {
				return typography.Image{}, err
			}
		}
		if run.Underline || run.Strike {
			c := color.NRGBA{R: uint8(argb >> 16), G: uint8(argb >> 8), B: uint8(argb), A: uint8(argb >> 24)}
			thick := max(1, int(math.Round(float64(l.FontSize)*scale/16)))
			if run.Underline {
				y := min(h-thick, int(math.Round(baseline+max(1, float64(l.FontSize)*scale*.1))))
				draw.Draw(img, image.Rect(box.Min.X, y, box.Max.X, y+thick).Intersect(box), image.NewUniform(c), image.Point{}, draw.Over)
			}
			if run.Strike {
				y := int(math.Round(baseline - float64(l.FontSize)*scale*.35))
				draw.Draw(img, image.Rect(box.Min.X, y, box.Max.X, y+thick).Intersect(box), image.NewUniform(c), image.Point{}, draw.Over)
			}
		}
	}
	if offset != len(l.Value) {
		return typography.Image{}, fmt.Errorf("viva: fixed-pitch runs do not cover text")
	}
	return typography.Image{Pixels: img, Baseline: baseline}, nil
}
