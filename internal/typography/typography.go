// Package typography defines optional native text services shared by adapters.
// UI frameworks retain ownership of layout, editing and glyph/line caches.
package typography

import (
	"image"
	"io"

	"golang.org/x/image/font/sfnt"
)

// ParseFont parses a single font or the first face of a TrueType collection.
// The returned font borrows data, which the caller must keep unchanged.
func ParseFont(data []byte) (*sfnt.Font, error) {
	if len(data) < 4 {
		return nil, io.ErrUnexpectedEOF
	}
	font, err := sfnt.Parse(data)
	if err == nil && !(len(data) >= 4 && string(data[:4]) == "ttcf") {
		return font, nil
	}
	collection, err := sfnt.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	return collection.Font(0)
}

type Style struct {
	Size, Weight       float64
	Family             string
	Italic             bool
	LetterSpacing      float64
	Language, Features string
	// TextColor is unpremultiplied ARGB. Native painting preserves color glyphs.
	// HasTextColor=false requests a white coverage image for GPU tinting.
	TextColor    uint32
	HasTextColor bool
}
type Metrics struct{ Width, Ascent, Descent float64 }
type Image struct {
	Pixels   *image.RGBA
	Baseline float64
}
type Provider interface {
	Measure(string, Style) (Metrics, error)
	Rasterize(string, Style, float64) (Image, error)
}

type Family struct {
	Name                   string
	Monospaced, Registered bool
}
type Registry interface {
	RegisterFont(data []byte, family string) (Family, error)
	FontFamilies() ([]Family, error)
}
