//go:build openharmony && cgo

package render

/*
#include "renderer.h"
*/
import "C"
import (
	"fmt"
	native "github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"unsafe"
)

type Device struct{ native.NativeGLES }

func New(n native.NativeGLES) *Device { return &Device{n} }
func (p *Device) BeginGLES(s host.Surface) error {
	if err := p.NativeGLES.BeginGLES(s); err != nil {
		return err
	}
	C.vr_target(C.int(s.Width), C.int(s.Height), C.double(s.Scale))
	return nil
}
func (p *Device) BeginGLESResources() error {
	if r, ok := p.NativeGLES.(native.ResourceGLES); ok {
		return r.BeginGLESResources()
	}
	return host.ErrSurfaceLost
}
func (p *Device) Release() { C.vr_release() }
func glStatus(code C.int) error {
	if code == 0 {
		return nil
	}
	return fmt.Errorf("viva GLES: %s", C.GoString(C.vr_error()))
}
func (p *Device) ClearGLES(c Color) error {
	return glStatus(C.vr_clear(C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A)))
}
func (p *Device) DrawGLES(primitives []Primitive) error {
	for start := 0; start < len(primitives); {
		first := primitives[start]
		end := start + 1
		for end < len(primitives) && end-start < 65536 && primitives[end].Clipped == first.Clipped && primitives[end].Clip == first.Clip {
			end++
		}
		data := make([]float32, 0, (end-start)*20)
		for _, v := range primitives[start:end] {
			bounds := [4]float32{v.Bounds.X, v.Bounds.Y, v.Bounds.Width, v.Bounds.Height}
			style := [4]float32{v.Radius, 0, 0, 0}
			a, b := v.Color, v.Color
			switch v.Kind {
			case Triangle:
				bounds = [4]float32{v.Points[0].X, v.Points[0].Y, v.Points[1].X, v.Points[1].Y}
				style = [4]float32{v.Points[2].X, 1, v.Points[2].Y, float32(v.EdgeMask) + 1}
				if v.Shaded {
					a, b = v.Shades[0], v.Shades[1]
				}
			case Shadow:
				style[1] = 2
				style[2] = v.ShadowBlur
				a = Color{R: v.ShadowOffset.X, G: v.ShadowOffset.Y, B: v.ShadowSpread}
			}
			data = append(data, bounds[:]...)
			data = append(data, v.Color.R, v.Color.G, v.Color.B, v.Color.A)
			data = append(data, style[:]...)
			data = append(data, a.R, a.G, a.B, a.A, b.R, b.G, b.B, b.A)
		}
		clipped := 0
		if first.Clipped {
			clipped = 1
		}
		r := first.Clip
		if err := glStatus(C.vr_shapes((*C.float)(unsafe.Pointer(&data[0])), C.int(end-start), C.int(clipped), C.float(r.X), C.float(r.Y), C.float(r.Width), C.float(r.Height))); err != nil {
			return err
		}
		start = end
	}
	return nil
}
func (p *Device) UploadGLES(pixels host.Pixels) (Texture, error) {
	if err := pixels.Validate(); err != nil {
		return 0, err
	}
	id := C.vr_upload((*C.uchar)(unsafe.Pointer(&pixels.Bytes[0])), C.int(pixels.Width), C.int(pixels.Height), C.int(pixels.Stride), C.int(pixels.Format))
	if id == 0 {
		return 0, fmt.Errorf("ability GLES upload: %s", C.GoString(C.vr_error()))
	}
	return Texture(id), nil
}
func (p *Device) CreateTextureGLES() (Texture, error) {
	id := C.vr_create_texture()
	if id == 0 {
		return 0, fmt.Errorf("ability GLES texture create: %s", C.GoString(C.vr_error()))
	}
	return Texture(id), nil
}
func (p *Device) TextureGLES(t Texture, r, c Rect, clipped bool) error {
	return p.TextureStyledGLES(t, r, c, clipped, 0, 0)
}
func (p *Device) TextureStyledGLES(t Texture, r, c Rect, clipped bool, radius, fade float32) error {
	v := 0
	if clipped {
		v = 1
	}
	return glStatus(C.vr_texture_styled(C.uint(t), C.float(r.X), C.float(r.Y), C.float(r.Width), C.float(r.Height), C.int(v), C.float(c.X), C.float(c.Y), C.float(c.Width), C.float(c.Height), C.float(radius), C.float(fade)))
}
func (p *Device) DeleteGLES(t Texture) { C.vr_delete(C.uint(t)) }

func (p *Device) ClearRegionGLES(r Rect) error {
	return glStatus(C.vr_clear_region(C.float(r.X), C.float(r.Y), C.float(r.Width), C.float(r.Height)))
}
