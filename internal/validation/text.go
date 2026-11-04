//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"golang.org/x/image/font/gofont/goregular"
	"math"
)

// Exercise the actual system shaper and glyph masks before framework startup.
// This is an integration fixture; normal applications do not run this probe.
func Text(s *host.Session) (string, error) {
	shaper, ok := s.Platform().(typography.Shaper)
	if !ok {
		return "", host.ErrUnsupported
	}
	cases := []struct {
		text string
		rtl  bool
	}{{"office", false}, {"中文排版", false}, {"A😊B", false}, {"e\u0301", false}, {"مرحبا", true}, {"abc אבג", false}}
	registry, ok := s.Platform().(typography.Registry)
	if !ok {
		return "", fmt.Errorf("text probe: font registration missing")
	}
	if _, err := registry.RegisterFont(goregular.TTF, "AbilityProbe"); err != nil {
		return "", err
	}
	families, err := registry.FontFamilies()
	if err != nil {
		return "", err
	}
	registered := false
	for _, f := range families {
		registered = registered || (f.Name == "AbilityProbe" && f.Registered)
	}
	if !registered || len(families) < 2 {
		return "", fmt.Errorf("text probe: missing registered/system families")
	}
	object, err := shaper.Shape(typography.ShapeRequest{Text: "A\uFFFCB", Style: typography.Style{Family: "AbilityProbe", Size: 20, Weight: 400}, Spans: []typography.Span{{Start: 1, End: 2, Style: typography.Style{Size: 20, Weight: 400}, ObjectWidth: 37, ObjectHeight: 25, ObjectDescent: 4}}})
	if err != nil {
		return "", err
	}
	if len(object.Lines) != 1 || len(object.Lines[0].Carets) != 4 {
		return "", fmt.Errorf("text probe: lost inline object range")
	}
	carets := object.Lines[0].Carets
	if math.Abs((carets[2]-carets[1])-37) > .5 {
		return "", fmt.Errorf("text probe: incorrect inline object advance %v", carets)
	}
	total, colored := 0, 0
	for _, test := range cases {
		result, err := shaper.Shape(typography.ShapeRequest{Text: test.text, Style: typography.Style{Size: 20, Weight: 400}, RTL: test.rtl})
		if err != nil {
			return "", err
		}
		visible := false
		n := len([]rune(test.text))
		if len(result.Lines) != 1 || result.Lines[0].Start != 0 || result.Lines[0].End != n {
			return "", fmt.Errorf("text probe: missing document mapping for %q: %+v", test.text, result.Lines)
		}
		for _, line := range result.Lines {
			if line.Start < 0 || line.End > n || line.End < line.Start || len(line.Carets) != line.End-line.Start+1 {
				return "", fmt.Errorf("text probe: invalid line mapping for %q", test.text)
			}
			if !test.rtl && len(line.Carets) > 1 && line.Carets[len(line.Carets)-1] <= 0 {
				return "", fmt.Errorf("text probe: missing end caret for %q: %v", test.text, line.Carets)
			}
			for _, x := range line.Carets {
				if math.IsNaN(x) || math.IsInf(x, 0) {
					return "", fmt.Errorf("text probe: invalid caret")
				}
			}
			for _, run := range line.Runs {
				for _, g := range run.Glyphs {
					if g.Cluster < 0 || g.Cluster > n || math.IsNaN(g.X) || math.IsInf(g.X, 0) {
						return "", fmt.Errorf("text probe: invalid cluster for %q", test.text)
					}
					mask, err := run.Face.Glyph(g.ID, 1, 0)
					if err != nil {
						return "", fmt.Errorf("text probe %q: %w", test.text, err)
					}
					for _, p := range mask.Pixels {
						if p != 0 {
							visible = true
							break
						}
					}
					total++
					if mask.Color {
						colored++
					}
				}
			}
		}
		if !visible {
			return "", fmt.Errorf("text probe: empty masks for %q", test.text)
		}
	}
	return fmt.Sprintf("native-font-probe=%d/%d glyphs=%d color=%d fonts=%d registered=1 inline-object=37", len(cases), len(cases), total, colored, len(families)), nil
}
