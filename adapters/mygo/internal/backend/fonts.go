package mygo

import (
	fontapi "github.com/egoist/mygo/backend/text"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"sync"
)

type fontProvider struct {
	shaper   typography.Shaper
	registry typography.Registry
	mu       sync.Mutex
	err      error
	faces    map[typography.Face]*font
}

func (p *fontProvider) fail(e error) {
	if e != nil {
		p.mu.Lock()
		if p.err == nil {
			p.err = e
		}
		p.mu.Unlock()
	}
}
func (p *fontProvider) Error() error { p.mu.Lock(); defer p.mu.Unlock(); return p.err }
func style(s fontapi.TextStyle) typography.Style {
	return typography.Style{Size: float64(s.FontSize()), Weight: float64(s.Weight), Family: s.Family, Italic: s.Italic, LetterSpacing: float64(s.LetterSpacing), Language: s.Lang, Features: s.Features}
}
func (p *fontProvider) Font(s fontapi.TextStyle) fontapi.NativeFont {
	shaped, err := p.shaper.Shape(typography.ShapeRequest{Text: "Hg", Style: style(s)})
	p.fail(err)
	for _, l := range shaped.Lines {
		for _, r := range l.Runs {
			return p.intern(r.Face)
		}
	}
	return nil
}
func (p *fontProvider) Shape(t []rune, s fontapi.TextStyle, spans []fontapi.TextSpan, width float32, rtl, words bool) []fontapi.NativeLine {
	req := typography.ShapeRequest{Text: string(t), Style: style(s), Width: float64(width), RTL: rtl, WholeWords: words}
	start := 0
	for _, sp := range spans {
		v := s
		if sp.Size > 0 {
			v.Size = sp.Size
		}
		if sp.Weight > 0 {
			v.Weight = sp.Weight
		}
		if sp.Family != "" {
			v.Family = sp.Family
		}
		if sp.Italic {
			v.Italic = true
		}
		if sp.LetterSpacing != 0 {
			v.LetterSpacing = sp.LetterSpacing
		}
		if sp.Features != "" {
			v.Features = sp.Features
		}
		if sp.Lang != "" {
			v.Lang = sp.Lang
		}
		req.Spans = append(req.Spans, typography.Span{Start: start, End: sp.End, Style: style(v), ObjectWidth: float64(sp.ObjectWidth), ObjectHeight: float64(sp.ObjectHeight), ObjectDescent: float64(sp.ObjectDescent)})
		start = sp.End
	}
	result, err := p.shaper.Shape(req)
	p.fail(err)
	out := make([]fontapi.NativeLine, len(result.Lines))
	for i, l := range result.Lines {
		out[i] = fontapi.NativeLine{Start: l.Start, End: l.End, Runs: make([]fontapi.NativeRun, len(l.Runs))}
		for j, r := range l.Runs {
			run := &out[i].Runs[j]
			*run = fontapi.NativeRun{Font: p.intern(r.Face), Start: r.Start, End: r.End, Glyphs: make([]fontapi.NativeGlyph, len(r.Glyphs))}
			for k, g := range r.Glyphs {
				run.Glyphs[k] = fontapi.NativeGlyph{ID: g.ID, Cluster: g.Cluster, X: float32(g.X), Y: float32(g.Y), Advance: float32(g.Advance), RTL: g.RTL}
			}
		}
	}
	// Native line visitors omit placeholder glyphs. Add the framework's normal
	// object glyph at the exact caret supplied by the native paragraph layout.
	for i, l := range result.Lines {
		var face fontapi.NativeFont
		for _, r := range out[i].Runs {
			if r.Font != nil {
				face = r.Font
				break
			}
		}
		for _, sp := range req.Spans {
			if sp.ObjectWidth <= 0 {
				continue
			}
			for at := max(l.Start, sp.Start); at < min(l.End, sp.End); at++ {
				if face == nil {
					face = p.Font(s)
				}
				glyph := fontapi.NativeGlyph{Cluster: at, X: float32(l.Carets[at-l.Start]), Advance: float32(sp.ObjectWidth), Object: true}
				out[i].Runs = append(out[i].Runs, fontapi.NativeRun{Font: face, Start: at, End: at + 1, Glyphs: []fontapi.NativeGlyph{glyph}})
			}
		}
	}

	return out
}
func (p *fontProvider) Register(data []byte, family string) error {
	if p.registry == nil {
		return host.ErrUnsupported
	}
	_, err := p.registry.RegisterFont(data, family)
	return err
}
func (p *fontProvider) Families() []fontapi.FontFamily {
	if p.registry == nil {
		return nil
	}
	families, err := p.registry.FontFamilies()
	p.fail(err)
	out := make([]fontapi.FontFamily, len(families))
	for i, f := range families {
		out[i] = fontapi.FontFamily{Name: f.Name, Monospaced: f.Monospaced, Registered: f.Registered}
	}
	return out
}

type font struct {
	face     typography.Face
	provider *fontProvider
}

func (f *font) Metrics() fontapi.NativeFontMetrics {
	m := f.face.Metrics()
	return fontapi.NativeFontMetrics{Size: float32(m.Size), Ascent: float32(m.Ascent), Descent: float32(m.Descent), LineGap: float32(m.LineGap), UnderlineTop: float32(m.UnderlineTop), UnderlineThickness: float32(m.UnderlineThickness), StrikeTop: float32(m.StrikeTop), StrikeThickness: float32(m.StrikeThickness)}
}
func (f *font) Glyph(id uint32, scale, dx float32, _ fontapi.FontShade, _ bool) fontapi.NativeBitmap {
	b, err := f.face.Glyph(id, float64(scale), float64(dx))
	f.provider.fail(err)
	return fontapi.NativeBitmap{Pixels: b.Pixels, Width: b.Width, Height: b.Height, Left: b.Left, Top: b.Top, Color: b.Color}
}

func (p *fontProvider) intern(face typography.Face) *font {
	if f := p.faces[face]; f != nil {
		return f
	}
	if len(p.faces) > 1024 {
		clear(p.faces)
	}
	if p.faces == nil {
		p.faces = make(map[typography.Face]*font)
	}
	f := &font{face: face, provider: p}
	p.faces[face] = f
	return f
}
