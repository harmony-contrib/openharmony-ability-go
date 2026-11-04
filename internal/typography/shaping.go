package typography

// Span replaces the base style for runes [Start,End). The shaper owns native
// fallback, bidi ordering, ligatures and line breaks; frameworks own editing.
type Span struct {
	Start, End                               int
	Style                                    Style
	ObjectWidth, ObjectHeight, ObjectDescent float64
}
type ShapeRequest struct {
	Text            string
	Style           Style
	Spans           []Span
	Width           float64
	RTL, WholeWords bool
}
type FontMetrics struct{ Size, Ascent, Descent, LineGap, UnderlineTop, UnderlineThickness, StrikeTop, StrikeThickness float64 }

// Face owns the native font for as long as a layout or glyph refers to it.
// Implementations must be comparable (normally pointers) and goroutine-safe.
type Face interface {
	Metrics() FontMetrics
	Glyph(id uint32, scale, dx float64) (GlyphImage, error)
}
type GlyphImage struct {
	Pixels                   []byte
	Width, Height, Left, Top int
	Color                    bool
}

// Glyph cluster and line/run ranges use rune indices. Positions are DIPs,
// relative to the line origin, with Y down from the baseline.
type Glyph struct {
	ID            uint32
	Cluster       int
	X, Y, Advance float64
	RTL           bool
}
type Run struct {
	Face       Face
	Start, End int
	Glyphs     []Glyph
}
type Line struct {
	Start, End int
	Runs       []Run
	Carets     []float64
}
type Layout struct{ Lines []Line }
type Shaper interface {
	Shape(ShapeRequest) (Layout, error)
}
