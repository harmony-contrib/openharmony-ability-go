package viva

import (
	"fmt"
	"math"

	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	backend "github.com/vivaui/viva/host"
	"github.com/vivaui/viva/host/raster"
)

func (a *Adapter) NewOffscreen(c backend.OffscreenConfig) (backend.Offscreen, error) {
	if a.text == nil || a.text.provider == nil {
		return nil, app.ErrUnsupported
	}
	return raster.New(c, a.rasterizeOffscreenLabel)
}
func (a *Adapter) rasterizeOffscreenLabel(l backend.TextLabel, scale float32, width, height int) ([]byte, error) {
	if width < 1 || height < 1 || width > 16384 || height > 16384 || width*height > 16<<20 || scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return nil, fmt.Errorf("viva: invalid offscreen label dimensions")
	}
	var glyph typography.Image
	var err error
	grid := l.Mono || len(l.Runs) > 0
	if grid {
		glyph, err = a.rasterGrid(l, float64(scale))
	} else {
		channel := func(v float64) uint32 { return uint32(min(max(v, 0), 1)*255 + .5) }
		color := channel(l.Color.Alpha)<<24 | channel(l.Color.Red)<<16 | channel(l.Color.Green)<<8 | channel(l.Color.Blue)
		glyph, err = a.text.provider.Rasterize(l.Value, typography.Style{Family: a.text.family, Size: float64(l.FontSize), Weight: float64(l.Weight), Italic: l.Italic, TextColor: color, HasTextColor: true}, float64(scale))
	}
	if err != nil {
		return nil, err
	}
	if glyph.Pixels == nil {
		return nil, fmt.Errorf("viva: native text rasterizer returned no pixels")
	}
	rgba := glyph.Pixels
	out := make([]byte, width*height*4)
	// raster.New applies OriginX/Y to the label's placement. Applying
	// them here again would shift text twice. Match the onscreen vertical layout.
	offsetY := 0
	if !grid {
		offsetY = int(math.Round(float64(height-rgba.Rect.Dy()) / 2))
	}
	for y := 0; y < rgba.Rect.Dy(); y++ {
		dy := y + offsetY
		if dy < 0 || dy >= height {
			continue
		}
		for x := 0; x < min(width, rgba.Rect.Dx()); x++ {
			src := rgba.PixOffset(rgba.Rect.Min.X+x, rgba.Rect.Min.Y+y)
			dst := (dy*width + x) * 4
			out[dst], out[dst+1], out[dst+2], out[dst+3] = rgba.Pix[src+2], rgba.Pix[src+1], rgba.Pix[src], rgba.Pix[src+3]
		}
	}
	return out, nil
}

var _ backend.OffscreenBackend = (*Adapter)(nil)
