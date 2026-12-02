package viva

import (
	"image"
	"testing"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	backend "github.com/vivaui/viva/host"
)

type pictureDevice struct {
	uploads, deletes int
	bounds           gpu.Rect
}

func (*pictureDevice) BeginGLES(host.Surface) error   { return nil }
func (*pictureDevice) EndGLES(bool) error             { return nil }
func (*pictureDevice) ClearGLES(gpu.Color) error      { return nil }
func (*pictureDevice) DrawGLES([]gpu.Primitive) error { return nil }
func (d *pictureDevice) UploadGLES(host.Pixels) (gpu.Texture, error) {
	d.uploads++
	return gpu.Texture(d.uploads), nil
}
func (d *pictureDevice) DeleteGLES(gpu.Texture) { d.deletes++ }
func (d *pictureDevice) TextureGLES(_ gpu.Texture, b, _ gpu.Rect, _ bool) error {
	d.bounds = b
	return nil
}
func (*pictureDevice) GLESInfo() gpu.Info { return gpu.Info{} }

type pictureProvider struct {
	rasters int
	scales  []float64
}

func (*pictureProvider) Measure(string, typography.Style) (typography.Metrics, error) {
	return typography.Metrics{}, nil
}
func (p *pictureProvider) Rasterize(_ string, _ typography.Style, scale float64) (typography.Image, error) {
	p.rasters++
	p.scales = append(p.scales, scale)
	w := max(1, int(20*scale+0.5))
	h := max(1, int(10*scale+0.5))
	return typography.Image{Pixels: image.NewRGBA(image.Rect(0, 0, w, h))}, nil
}
func TestBitmapReferenceReusesTextureAtItsDrawnSize(t *testing.T) {
	d := &pictureDevice{}
	a := &Adapter{device: d, text: newTextEngine(&pictureProvider{})}
	l := backend.TextLabel{Width: 100, Height: 50, Bitmap: make([]byte, 16), BitmapWidth: 2, BitmapHeight: 2, BitmapStride: 8, BitmapID: 7, BitmapVersion: 1, BitmapUpload: true}
	if err := a.setLabels([]backend.TextLabel{l}, 2); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	l.Bitmap = nil
	l.BitmapUpload = false
	l.X = 60
	if err := a.setLabels([]backend.TextLabel{l}, 2); err != nil {
		t.Fatal("lost retained bitmap", err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if d.uploads != 1 || d.bounds.Width != 100 || d.bounds.Height != 50 || d.bounds.X != 60 {
		t.Fatal("bitmap was uploaded again or drawn at source size", d)
	}
	l.BitmapVersion++
	if err := a.setLabels([]backend.TextLabel{l}, 2); err == nil {
		t.Fatal("accepted an unknown bitmap version without pixels")
	}
}
func TestMovingTextReusesNativePictureAndTexture(t *testing.T) {
	d, p := &pictureDevice{}, &pictureProvider{}
	a := &Adapter{device: d, text: newTextEngine(p)}
	l := backend.TextLabel{Value: "中文", Width: 100, Height: 20, FontSize: 14, Weight: 400}
	for n := range 2 {
		l.X = float32(n * 10)
		if err := a.setLabels([]backend.TextLabel{l}, 2); err != nil {
			t.Fatal(err)
		}
		if err := a.render(host.Frame{}); err != nil {
			t.Fatal(err)
		}
	}
	if d.uploads != 1 || p.rasters != 1 {
		t.Fatal("placement forced native shaping or upload", d.uploads, p.rasters)
	}
}

func TestSurfaceScaleChangeRerasterizesRetainedLabels(t *testing.T) {
	d, p := &pictureDevice{}, &pictureProvider{}
	s := host.New(&testsupport.Base{})
	a := &Adapter{session: s, device: d, text: newTextEngine(p), visible: true}
	_, err := a.OpenWindow(backend.Config{
		Width:  640,
		Height: 480,
		TextLabels: []backend.TextLabel{
			{Value: "Viva", Width: 100, Height: 24, FontSize: 20, Weight: 400},
		},
		OnResize: func(backend.Size) (backend.Frame, error) {
			// Simulate Viva's framebuilder omitting TextLabels when label content is unchanged.
			return backend.Frame{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.scales) != 1 || p.scales[0] != 1 {
		t.Fatalf("initial scales = %v, want [1]", p.scales)
	}
	if err := a.Event(s, host.Event{
		Kind:    host.SurfaceCreated,
		Surface: host.Surface{Width: 1260, Height: 2720, Scale: 3.25},
	}); err != nil {
		t.Fatal(err)
	}
	if len(p.scales) != 2 || p.scales[1] != 3.25 {
		t.Fatalf("scales after SurfaceCreated = %v, want [1 3.25]", p.scales)
	}
	if got := a.labels[0].picture.width; got != 65 {
		t.Fatalf("first-frame label texture width = %d, want 65 at 3.25x", got)
	}
	if err := a.Frame(s, host.Frame{Surface: host.Surface{Width: 1260, Height: 2720, Scale: 3.25}}); err != nil {
		t.Fatal(err)
	}
	if len(p.scales) != 2 {
		t.Fatalf("steady-state frame re-rasterized labels: scales=%v", p.scales)
	}
	if err := a.Event(s, host.Event{
		Kind:    host.SurfaceChanged,
		Surface: host.Surface{Width: 800, Height: 1200, Scale: 2},
	}); err != nil {
		t.Fatal(err)
	}
	if len(p.scales) != 3 || p.scales[2] != 2 || a.labels[0].picture.width != 40 {
		t.Fatalf("scales after SurfaceChanged = %v, width=%d", p.scales, a.labels[0].picture.width)
	}
}
