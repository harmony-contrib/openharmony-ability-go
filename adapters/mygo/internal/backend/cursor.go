//go:build mygo_custom_backend && !js

package mygo

import (
	"image"
	"math"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

// Original geometric fallbacks for the two styles without SDK preset IDs.
// The shape is rasterized at the window's pixel scale; the hotspot remains the
// tip of the arrow. No global mouse event synthesis is involved.
func fallbackCursor(menu bool, scale float64) services.CursorImage {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 1 {
		scale = 1
	}
	scale = math.Min(scale, 4)
	size := int(math.Ceil(26 * scale))
	rgba := make([]byte, size*size*4)
	polygon := []image.Point{{1, 1}, {1, 18}, {6, 13}, {10, 22}, {13, 20}, {9, 12}, {17, 12}}
	inside := func(x, y float64) bool {
		hit := false
		for i, j := 0, len(polygon)-1; i < len(polygon); j, i = i, i+1 {
			a, b := polygon[i], polygon[j]
			if (float64(a.Y) > y) != (float64(b.Y) > y) && x < float64(b.X-a.X)*(y-float64(a.Y))/float64(b.Y-a.Y)+float64(a.X) {
				hit = !hit
			}
		}
		return hit
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := (float64(x)+0.5)/scale, (float64(y)+0.5)/scale
			opaque, white := inside(px, py), false
			if opaque {
				white = inside(px-0.8, py) && inside(px+0.8, py) && inside(px, py-0.8) && inside(px, py+0.8)
			}
			if menu && px >= 12 && px < 25 && py >= 13 && py < 25 {
				opaque = true
				white = px > 13 && px < 24 && py > 14 && py < 24
				if px >= 15 && px < 22 && ((py >= 16 && py < 17) || (py >= 19 && py < 20) || (py >= 22 && py < 23)) {
					white = false
				}
			}
			if !menu && px >= 13 && px < 25 && py >= 13 && py < 25 {
				// Bent shortcut arrow on a contrasting square badge.
				opaque = true
				white = true
				if (px >= 15 && px < 17 && py >= 18 && py < 23) || (py >= 17 && py < 19 && px >= 15 && px < 23) || (px >= 20 && px < 23 && math.Abs(py-18) < px-19) {
					white = false
				}
			}
			if opaque {
				at := (y*size + x) * 4
				if white {
					rgba[at], rgba[at+1], rgba[at+2] = 255, 255, 255
				}
				rgba[at+3] = 255
			}
		}
	}
	return services.CursorImage{RGBA: rgba, Width: size, Height: size, HotX: int(scale), HotY: int(scale)}
}
