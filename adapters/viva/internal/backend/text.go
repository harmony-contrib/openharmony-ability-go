package viva

import (
	"crypto/sha256"
	"fmt"
	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	backend "github.com/vivaui/viva/host"
	"github.com/vivaui/viva/host/render"
	"github.com/vivaui/viva/text"
	"math"
	"slices"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

type measureKey struct {
	text         string
	size, weight float32
	italic       bool
}
type textLine struct {
	carets []float32
	bytes  []int
	width  float32
}
type registeredFontEntry struct {
	family string
	refs   int
}
type textEngine struct {
	provider   typography.Provider
	shaper     typography.Shaper
	registry   typography.Registry
	cache      map[measureKey]textLine
	err        error
	family     string
	generation uint32
	fontMu     sync.Mutex
	fonts      map[[32]byte]*registeredFontEntry
}

func newTextEngine(p typography.Provider) *textEngine {
	shaper, _ := p.(typography.Shaper)
	registry, _ := p.(typography.Registry)
	return &textEngine{provider: p, shaper: shaper, registry: registry, cache: map[measureKey]textLine{}}
}
func (e *textEngine) line(v string, s, w float32) textLine {
	return e.lineStyle(v, s, w, false)
}
func (e *textEngine) lineStyle(v string, s, w float32, italic bool) textLine {
	k := measureKey{v, s, w, italic}
	if line, ok := e.cache[k]; ok {
		return line
	}
	line := textLine{bytes: []int{0}, carets: []float32{0}}
	if v != "" {
		if e.shaper == nil {
			e.err = fmt.Errorf("viva: native shaping unavailable")
			return line
		}
		result, err := e.shaper.Shape(typography.ShapeRequest{Text: v, Style: typography.Style{Family: e.family, Size: float64(s), Weight: float64(w), Italic: italic}})
		if err != nil {
			e.err = err
			return line
		}
		line.bytes = line.bytes[:0]
		for i := range v {
			line.bytes = append(line.bytes, i)
		}
		line.bytes = append(line.bytes, len(v))
		line.carets = make([]float32, len(line.bytes))
		for _, l := range result.Lines {
			for i, x := range l.Carets {
				if l.Start+i < len(line.carets) {
					line.carets[l.Start+i] = float32(x)
					line.width = max(line.width, float32(x))
				}
			}
		}
	}
	if len(e.cache) >= 256 {
		clear(e.cache)
	}
	e.cache[k] = line
	return line
}
func (e *textEngine) Width(v string, s, w float32) float32 { return e.line(v, s, w).width }
func (e *textEngine) Caret(v string, s, w float32, offset int) float32 {
	return e.CaretStyle(v, s, w, false, offset)
}
func (e *textEngine) CaretStyle(v string, s, w float32, italic bool, offset int) float32 {
	line := e.lineStyle(v, s, w, italic)
	i, found := slices.BinarySearch(line.bytes, min(max(offset, 0), len(v)))
	if !found && i > 0 {
		i--
	}
	if i >= len(line.carets) {
		return line.width
	}
	return line.carets[i]
}
func (e *textEngine) OffsetAt(v string, s, w, x float32) int {
	return e.OffsetAtStyle(v, s, w, false, x)
}
func (e *textEngine) OffsetAtStyle(v string, s, w float32, italic bool, x float32) int {
	line := e.lineStyle(v, s, w, italic)
	best := 0
	distance := float32(math.MaxFloat32)
	for i, p := range line.carets {
		if d := float32(math.Abs(float64(x - p))); d < distance {
			best, distance = i, d
		}
	}
	return line.bytes[best]
}
func (e *textEngine) Selection(dst []gfx.TextSpan, v string, s, w float32, start, end int) []gfx.TextSpan {
	return e.SelectionStyle(dst, v, s, w, false, start, end)
}
func (e *textEngine) SelectionStyle(dst []gfx.TextSpan, v string, s, w float32, italic bool, start, end int) []gfx.TextSpan {
	if start > end {
		start, end = end, start
	}
	line := e.lineStyle(v, s, w, italic)
	var spans []gfx.TextSpan
	for i := 0; i+1 < len(line.bytes); i++ {
		if line.bytes[i+1] <= start || line.bytes[i] >= end {
			continue
		}
		a, b := line.carets[i], line.carets[i+1]
		if a != b {
			spans = append(spans, gfx.TextSpan{X: min(a, b), Width: float32(math.Abs(float64(a - b)))})
		}
	}
	slices.SortFunc(spans, func(a, b gfx.TextSpan) int {
		if a.X < b.X {
			return -1
		}
		if a.X > b.X {
			return 1
		}
		return 0
	})
	base := len(dst)
	for _, sp := range spans {
		if n := len(dst); n > base && dst[n-1].X+dst[n-1].Width >= sp.X-.01 {
			dst[n-1].Width = max(dst[n-1].Width, sp.X+sp.Width-dst[n-1].X)
		} else {
			dst = append(dst, sp)
		}
	}
	return dst
}
func runeAtUnits(value string, units int) int {
	at := 0
	for _, r := range value {
		n := 1
		if r > 0xffff {
			n = 2
		}
		if units < n {
			break
		}
		units -= n
		at++
	}
	return at
}
func byteAtRune(value string, n int) int {
	if n <= 0 {
		return 0
	}
	for i := range value {
		if n == 0 {
			return i
		}
		n--
	}
	return len(value)
}

func (a *Adapter) renderEditor(f host.Frame) error {
	input := a.input
	if input == nil {
		return a.render(f)
	}
	if input.Placed {
		a.inputCaret = host.Rect{X: float64(input.CaretX), Y: float64(input.CaretY), Width: float64(max(input.CaretWidth, 1/float32(f.Surface.Scale))), Height: float64(max(input.CaretHeight, input.FontSize))}
		a.inputScroll = 0
		return a.render(f)
	}

	rectangles, labels := a.rectangles, a.labels
	a.rectangles = slices.Clone(rectangles)
	a.labels = slices.Clone(labels)
	defer func() { a.rectangles = rectangles; a.labels = labels }()
	shown := input.State.Value
	if input.Terminal && !input.State.Composing {
		shown = ""
	}
	if input.Secure {
		r := []rune(shown)
		for i := range r {
			r[i] = '•'
		}
		shown = string(r)
	}
	caretIndex := input.State.Selection.End
	if input.State.Composing {
		caretIndex = input.State.Composition.End
	}
	caret := a.text.Caret(shown, input.FontSize, gfx.WeightRegular, byteAtRune(shown, caretIndex))
	width := a.text.Width(shown, input.FontSize, gfx.WeightRegular)
	scroll := float32(0)
	if !input.Placed {
		scroll = max(0, caret-input.Width+2)
	}
	a.inputScroll = scroll
	x, y := input.X-scroll, input.Y
	a.inputCaret = host.Rect{X: float64(min(max(x+caret, input.X), input.X+input.Width)), Y: float64(y + 2), Width: 1 / f.Surface.Scale, Height: float64(max(1, input.Height-4))}
	clip := gpu.Rect{X: input.X, Y: input.Y, Width: input.Width, Height: input.Height}
	appendRect := func(x0, y0, w, h float32, c gpu.Color) {
		r := render.Rectangle{Layer: input.Layer, Clipped: true}
		r.Bounds.X, r.Bounds.Y, r.Bounds.Width, r.Bounds.Height = x0, y0, w, h
		r.Clip.X, r.Clip.Y, r.Clip.Width, r.Clip.Height = clip.X, clip.Y, clip.Width, clip.Height
		r.Color.Red, r.Color.Green, r.Color.Blue, r.Color.Alpha = c.R, c.G, c.B, c.A
		a.rectangles = append(a.rectangles, r)
	}
	if !input.HideNativeOverlays && !input.Terminal {
		selected := a.text.Selection(nil, shown, input.FontSize, gfx.WeightRegular, byteAtRune(shown, input.State.Selection.Start), byteAtRune(shown, input.State.Selection.End))
		for _, sp := range selected {
			appendRect(x+sp.X, y+2, sp.Width, max(1, input.Height-4), gpu.Color{R: .22, G: .48, B: 1, A: .34})
		}
		appendRect(x+caret, y+2, float32(1/f.Surface.Scale), max(1, input.Height-4), gpu.Color{R: float32(input.Color.Red), G: float32(input.Color.Green), B: float32(input.Color.Blue), A: float32(input.Color.Alpha)})
	}
	if input.State.Composing {
		from := a.text.Caret(shown, input.FontSize, gfx.WeightRegular, byteAtRune(shown, input.State.Composition.Start))
		to := a.text.Caret(shown, input.FontSize, gfx.WeightRegular, byteAtRune(shown, input.State.Composition.End))
		appendRect(x+min(from, to), y+input.Height-2, float32(math.Abs(float64(to-from))), float32(1/f.Surface.Scale), gpu.Color{R: float32(input.Color.Red), G: float32(input.Color.Green), B: float32(input.Color.Blue), A: float32(input.Color.Alpha)})
	}
	if shown != "" {
		extra, err := a.buildLabels([]backend.TextLabel{{Value: shown, X: x, Y: y, Width: max(width, input.Width), Height: input.Height, FontSize: input.FontSize, Weight: gfx.WeightRegular, Color: input.Color, Layer: input.Layer, ShapesBefore: math.MaxUint32, Mono: input.Terminal, MonoFace: input.MonoFace, Clipped: true, Clip: gfx.Rect{X: clip.X, Y: clip.Y, Width: clip.Width, Height: clip.Height}}}, f.Surface.Scale)
		if err != nil {
			return err
		}
		a.labels = append(a.labels, extra...)
	}
	return a.render(f)
}

var _ gfx.TextEngine = (*textEngine)(nil)

func (e *textEngine) SetFontFamily(family string) {
	if e.family != family {
		e.family = family
		e.generation++
		clear(e.cache)
	}
}
func (e *textEngine) FontGeneration() uint32 { return e.generation }

func (e *textEngine) RegisterFont(data []byte) (string, func(), error) {
	if e.registry == nil {
		return "", nil, fmt.Errorf("%w: registering fonts", app.ErrUnsupported)
	}
	if len(data) == 0 {
		return "", nil, fmt.Errorf("viva: empty font data")
	}
	digest := sha256.Sum256(data)
	e.fontMu.Lock()
	if existing := e.fonts[digest]; existing != nil {
		existing.refs++
		family := existing.family
		e.fontMu.Unlock()
		return family, e.unregisterFont(digest), nil
	}
	e.fontMu.Unlock()

	fam, err := e.registry.RegisterFont(data, "")
	if err != nil {
		return "", nil, vivaError(err)
	}
	e.fontMu.Lock()
	if e.fonts == nil {
		e.fonts = make(map[[32]byte]*registeredFontEntry)
	}
	if existing := e.fonts[digest]; existing != nil {
		existing.refs++
	} else {
		e.fonts[digest] = &registeredFontEntry{family: fam.Name, refs: 1}
	}
	e.generation++
	clear(e.cache)
	e.fontMu.Unlock()
	return fam.Name, e.unregisterFont(digest), nil
}

func (e *textEngine) unregisterFont(digest [32]byte) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			e.fontMu.Lock()
			if entry := e.fonts[digest]; entry != nil {
				entry.refs--
				if entry.refs <= 0 {
					delete(e.fonts, digest)
					e.generation++
					clear(e.cache)
				}
			}
			e.fontMu.Unlock()
		})
	}
}

var _ gfx.FontFamilyAware = (*textEngine)(nil)
var _ gfx.FontRegistrar = (*textEngine)(nil)

// Pointer selection is a native editor responsibility. The field/editor from
// Viva still owns its value, undo and composition; the backend supplies shaped
// hit testing and sends its ordinary selection event.
func (a *Adapter) pointerEditor(p host.Pointer) (bool, error) {
	if p.Touch {
		return false, nil
	}
	if p.Action == host.PointerCancel || p.Action == host.PointerUp {
		a.dragging = false
		return false, nil
	}
	i := a.input
	if i == nil || i.Terminal || i.Placed || i.State.Composing || i.HideNativeOverlays {
		a.dragging = false
		return false, nil
	}
	inside := p.X >= float64(i.X) && p.X < float64(i.X+i.Width) && p.Y >= float64(i.Y) && p.Y < float64(i.Y+i.Height)
	if p.Action == host.PointerDown {
		if !inside || p.Button != 1 {
			a.dragging = false
			return false, nil
		}
		a.dragging = true
	} else if p.Action != host.PointerMove || !a.dragging {
		return false, nil
	}
	value := i.State.Value
	if i.Secure {
		value = ""
		for range []rune(i.State.Value) {
			value += "•"
		}
	}
	offset := a.text.OffsetAt(value, i.FontSize, gfx.WeightRegular, float32(p.X)-i.X+a.inputScroll)
	index := utf8.RuneCountInString(value[:offset])
	if p.Action == host.PointerDown {
		a.dragAnchor = index
	}
	return true, a.edit(backend.TextEvent{Kind: backend.TextSetSelection, Selection: text.Range{Start: min(a.dragAnchor, index), End: max(a.dragAnchor, index)}})
}

// The native IME counts UTF-16 units. Deleting a supplementary character
// must not loop twice through the framework's rune/grapheme delete command.
func (a *Adapter) deleteNativeText(forward bool, count int) error {
	if a.input == nil {
		return nil
	}
	value := a.input.State.Value
	runes := []rune(value)
	selection := a.input.State.Selection
	start, end := min(max(selection.Start, 0), len(runes)), min(max(selection.End, 0), len(runes))
	if start > end {
		start, end = end, start
	}
	if start == end {
		caret := len(utf16.Encode(runes[:start]))
		count = min(max(count, 1), 65536)
		if forward {
			target := min(caret+count, len(utf16.Encode(runes)))
			end = runeAtUnits(value, target)
			if len(utf16.Encode(runes[:end])) < target {
				end++
			}
		} else {
			start = runeAtUnits(value, max(0, caret-count))
		}
	}
	return a.edit(backend.TextEvent{Kind: backend.TextInsert, Text: "", HasReplacement: true, Replacement: text.Range{Start: start, End: end}})
}

func (e *textEngine) WidthStyle(v string, size, weight float32, italic bool) float32 {
	return e.lineStyle(v, size, weight, italic).width
}
func (e *textEngine) MonoCell(size float32, face gfx.MonoFace) gfx.MonoCellMetrics {
	family := gfx.MonoFamilyName(face)
	if family == "" {
		family = "monospace"
	}
	if e.provider == nil {
		return gfx.MonoCellMetrics{}
	}
	m, err := e.provider.Measure("M", typography.Style{Family: family, Size: float64(size), Weight: float64(gfx.WeightRegular)})
	if err != nil {
		e.err = err
		return gfx.MonoCellMetrics{}
	}
	return gfx.MonoCellMetrics{Advance: float32(m.Width), Ascent: float32(m.Ascent), Descent: float32(m.Descent)}
}

var _ gfx.StyledTextEngine = (*textEngine)(nil)
var _ gfx.MonoCellEngine = (*textEngine)(nil)

func (e *textEngine) RasterizeText(value string, style gfx.TextStyle, scale float32, width, height int) (gfx.Bitmap, error) {
	if e.provider == nil {
		return gfx.Bitmap{}, gfx.ErrTextRasterizerUnavailable
	}
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width*height > 16<<20 || scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || style.Size <= 0 || math.IsNaN(float64(style.Size)) || math.IsInf(float64(style.Size), 0) {
		return gfx.Bitmap{}, fmt.Errorf("viva: invalid text bitmap dimensions")
	}
	if value == "" {
		return gfx.Bitmap{Pix: make([]byte, width*height*4), Width: width, Height: height, Stride: width * 4}, nil
	}
	a := Adapter{text: e}
	label := backend.TextLabel{Value: value, Width: float32(width) / scale, Height: float32(height) / scale, FontSize: style.Size, Weight: style.Weight, Italic: style.Italic, Color: backend.Color{Red: float64(style.Color.Red), Green: float64(style.Color.Green), Blue: float64(style.Color.Blue), Alpha: float64(style.Color.Alpha)}}
	pixels, err := a.rasterizeOffscreenLabel(label, scale, width, height)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return gfx.Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4}, nil
}

var _ gfx.TextRasterizer = (*textEngine)(nil)
