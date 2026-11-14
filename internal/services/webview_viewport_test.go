package services

import (
	"math"
	"testing"
)

func TestWebViewComposition(t *testing.T) {
	frame := WebViewRect{10, 20, 100, 80}
	view, err := ComposeWebView(frame, WebViewRect{20, 25, 80, 60}, []WebViewRect{{40, 40, 20, 20}, {45, 45, 10, 10}, {500, 500, 10, 10}})
	if err != nil || view.Frame != frame || view.Clip != (WebViewRect{10, 5, 80, 60}) {
		t.Fatal(view, err)
	}
	area := float64(0)
	for i, r := range view.InputRegions {
		area += r.Width * r.Height
		for _, other := range view.InputRegions[:i] {
			overlap := intersectWebRect(r, other)
			if overlap.Width*overlap.Height != 0 {
				t.Fatal("overlapping regions", view)
			}
		}
	}
	if area != 80*60-20*20 {
		t.Fatal(area, view)
	}
	view, err = ComposeWebView(frame, frame, []WebViewRect{frame})
	if err != nil || len(view.InputRegions) != 0 {
		t.Fatal(view, err)
	}
	if _, err = ComposeWebView(WebViewRect{Width: math.NaN()}, frame, nil); err == nil {
		t.Fatal("accepted NaN")
	}
}
