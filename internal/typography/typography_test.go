package typography

import (
	"encoding/binary"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestParseFontCollectionFirstFace(t *testing.T) {
	// Build a one-face TTC from the redistributable Go font. TTC table offsets
	// are relative to the collection, so relocate the face's table directory.
	data := make([]byte, 16+len(goregular.TTF))
	copy(data, "ttcf")
	binary.BigEndian.PutUint32(data[4:], 0x00010000)
	binary.BigEndian.PutUint32(data[8:], 1)
	binary.BigEndian.PutUint32(data[12:], 16)
	copy(data[16:], goregular.TTF)
	for i := 0; i < int(binary.BigEndian.Uint16(data[20:])); i++ {
		offset := 16 + 12 + i*16 + 8
		binary.BigEndian.PutUint32(data[offset:], binary.BigEndian.Uint32(data[offset:])+16)
	}
	if _, err := sfnt.Parse(data); err == nil {
		t.Fatal("fixture must require collection parsing")
	}
	for name, bytes := range map[string][]byte{"ttf": goregular.TTF, "ttc": data} {
		t.Run(name, func(t *testing.T) {
			f, err := ParseFont(bytes)
			if err != nil {
				t.Fatal(err)
			}
			family, err := f.Name(nil, sfnt.NameIDFamily)
			if err != nil || family != "Go" {
				t.Fatalf("family=%q err=%v", family, err)
			}
			glyph, err := f.GlyphIndex(nil, 'M')
			if err != nil || glyph == 0 {
				t.Fatalf("glyph=%d err=%v", glyph, err)
			}
			advance, err := f.GlyphAdvance(nil, glyph, fixed.I(16), font.HintingNone)
			if err != nil || advance <= 0 {
				t.Fatalf("advance=%v err=%v", advance, err)
			}
		})
	}
}
func TestParseFontRejectsMalformedCollection(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("ttcf"), make([]byte, 16), []byte("not a font")} {
		if _, err := ParseFont(data); err == nil {
			t.Fatal("accepted malformed font")
		}
	}
}
