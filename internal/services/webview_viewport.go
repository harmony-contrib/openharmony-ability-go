package services

import (
	"fmt"
	"math"
)

type WebViewRect struct{ X, Y, Width, Height float64 }

// Frame is in window coordinates. Clip and InputRegions are relative to Frame.
type WebViewViewport struct {
	Frame, Clip  WebViewRect
	InputRegions []WebViewRect
}

func (r WebViewRect) valid() bool {
	for _, v := range []float64{r.X, r.Y, r.Width, r.Height} {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return false
		}
	}
	return r.Width >= 0 && r.Height >= 0 && r.Width <= 16384 && r.Height <= 16384
}
func intersectWebRect(a, b WebViewRect) WebViewRect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return WebViewRect{x, y, max(0, min(a.X+a.Width, b.X+b.Width)-x), max(0, min(a.Y+a.Height, b.Y+b.Height)-y)}
}

// ComposeWebView clips a viewport and subtracts higher framework input layers.
// A partial clip changes visibility and hit testing, never the page's layout size.
func ComposeWebView(frame, clip WebViewRect, covers []WebViewRect) (WebViewViewport, error) {
	if !frame.valid() || frame.Width <= 0 || frame.Height <= 0 || !clip.valid() || len(covers) > 256 {
		return WebViewViewport{}, fmt.Errorf("ability: invalid WebView composition")
	}
	clip = intersectWebRect(frame, clip)
	regions := []WebViewRect{}
	if clip.Width > 0 && clip.Height > 0 {
		regions = append(regions, clip)
	}
	for _, cover := range covers {
		if !cover.valid() {
			return WebViewViewport{}, fmt.Errorf("ability: invalid WebView cover")
		}
		var next []WebViewRect
		for _, r := range regions {
			hole := intersectWebRect(r, cover)
			if hole.Width == 0 || hole.Height == 0 {
				next = append(next, r)
				continue
			}
			for _, piece := range []WebViewRect{{r.X, r.Y, r.Width, hole.Y - r.Y}, {r.X, hole.Y + hole.Height, r.Width, r.Y + r.Height - hole.Y - hole.Height}, {r.X, hole.Y, hole.X - r.X, hole.Height}, {hole.X + hole.Width, hole.Y, r.X + r.Width - hole.X - hole.Width, hole.Height}} {
				if piece.Width > 0 && piece.Height > 0 {
					next = append(next, piece)
				}
			}
		}
		if len(next) > 256 {
			return WebViewViewport{}, fmt.Errorf("ability: too many WebView input regions")
		}
		regions = next
	}
	for i := range regions {
		regions[i].X -= frame.X
		regions[i].Y -= frame.Y
	}
	clip.X -= frame.X
	clip.Y -= frame.Y
	return WebViewViewport{Frame: frame, Clip: clip, InputRegions: regions}, nil
}
