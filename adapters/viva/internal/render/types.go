// Package render consumes Viva display lists using a leased GLES target.
package render

import (
	native "github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type Color struct{ R, G, B, A float32 }
type Rect struct{ X, Y, Width, Height float32 }
type Point struct{ X, Y float32 }
type Kind uint8

const (
	Rectangle Kind = iota
	Triangle
	Shadow
)

type Primitive struct {
	Kind                     Kind
	Bounds                   Rect
	Color                    Color
	Radius                   float32
	Points                   [3]Point
	EdgeMask                 uint8
	Shades                   [2]Color
	Shaded                   bool
	ShadowOffset             Point
	ShadowSpread, ShadowBlur float32
	Clip                     Rect
	Clipped                  bool
	Layer                    uint16
}
type Texture uint32
type Info = native.Info

// GLES is implemented by the optional native GLES driver. Geometry is drawn
// by shaders; text/images are uploaded as individual textures, never as a
// rasterized full-window image. Clear, Draw, Upload and Delete need a lease.
// EndGLES(false) releases a lease without presenting (for errors or cleanup).
// ResourceGLES leases the retained GL context after its surface was lost,
// solely to release framework resources before the host destroys the context.
type ResourceGLES = native.ResourceGLES

type GLES interface {
	BeginGLES(host.Surface) error
	EndGLES(present bool) error
	ClearGLES(Color) error
	DrawGLES([]Primitive) error
	UploadGLES(host.Pixels) (Texture, error)
	TextureGLES(Texture, Rect, Rect, bool) error
	DeleteGLES(Texture)
	GLESInfo() Info
}

// NativeViewsGLES clears a region at its compositing layer so native pages
// beneath the drawing surface show through. Higher layers can still paint UI.
type NativeViewsGLES interface{ ClearRegionGLES(Rect) error }

// StyledTextureGLES optionally draws a texture with rounded corners (logical
// pixels) and fade (1 - opacity, in [0, 1]).
type StyledTextureGLES interface {
	TextureStyledGLES(t Texture, bounds, clip Rect, clipped bool, radius, fade float32) error
}

// DynamicTextureGLES optionally allocates an empty GL_TEXTURE_2D handle so a
// hardware video decoder can upload directly into it on the active GLES context.
type DynamicTextureGLES interface {
	CreateTextureGLES() (Texture, error)
}
