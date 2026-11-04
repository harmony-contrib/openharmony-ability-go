package viva

import (
	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"image"
	"testing"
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

type pictureProvider struct{ rasters int }

func (*pictureProvider) Measure(string, typography.Style) (typography.Metrics, error) {
	return typography.Metrics{}, nil
}
func (p *pictureProvider) Rasterize(string, typography.Style, float64) (typography.Image, error) {
	p.rasters++
	return typography.Image{Pixels: image.NewRGBA(image.Rect(0, 0, 20, 10))}, nil
}
func TestBitmapReferenceReusesTextureAtItsDrawnSize(t *testing.T) {
	d := &pictureDevice{}
	a := &Adapter{device: d, text: newTextEngine(&pictureProvider{})}
	l := app.BackendTextLabel{Width: 100, Height: 50, Bitmap: make([]byte, 16), BitmapWidth: 2, BitmapHeight: 2, BitmapStride: 8, BitmapID: 7, BitmapVersion: 1, BitmapUpload: true}
	if err := a.setLabels([]app.BackendTextLabel{l}, 2); err != nil {
		t.Fatal(err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	l.Bitmap = nil
	l.BitmapUpload = false
	l.X = 60
	if err := a.setLabels([]app.BackendTextLabel{l}, 2); err != nil {
		t.Fatal("lost retained bitmap", err)
	}
	if err := a.render(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	if d.uploads != 1 || d.bounds.Width != 100 || d.bounds.Height != 50 || d.bounds.X != 60 {
		t.Fatal("bitmap was uploaded again or drawn at source size", d)
	}
	l.BitmapVersion++
	if err := a.setLabels([]app.BackendTextLabel{l}, 2); err == nil {
		t.Fatal("accepted an unknown bitmap version without pixels")
	}
}
func TestMovingTextReusesNativePictureAndTexture(t *testing.T) {
	d, p := &pictureDevice{}, &pictureProvider{}
	a := &Adapter{device: d, text: newTextEngine(p)}
	l := app.BackendTextLabel{Value: "中文", Width: 100, Height: 20, FontSize: 14, Weight: 400}
	for n := range 2 {
		l.X = float32(n * 10)
		if err := a.setLabels([]app.BackendTextLabel{l}, 2); err != nil {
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
