// Package gpu defines the graphics target supplied by the native host.
// Renderers belong to framework adapters; the host only owns its context.
package gpu

import (
	"errors"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type ColorSpace uint8

const (
	ColorSRGB ColorSpace = iota
	ColorDisplayP3
	ColorBT2020PQ
)

var ErrColorUnavailable = errors.New("requested GLES window color is unavailable")

// ColorGLES acquires a window with the requested encoding and sufficient
// precision, or returns an error without retaining a context lease. It does
// not silently select another color space. The caller checks display support.
type ColorGLES interface {
	BeginColorGLES(host.Surface, ColorSpace) error
}

// ContextGLES reacquires the exact retained context which owns a renderer's
// resources, including after the window switches to a different pixel format.
type ContextGLES interface{ BeginGLESContext(identity uintptr) error }

type Info struct {
	Version, Renderer string
	Presents, Draws   uint64
}
type ResourceGLES interface{ BeginGLESResources() error }
type NativeGLES interface {
	BeginGLES(host.Surface) error
	EndGLES(bool) error
	GLESInfo() Info
	GLESProcAddress(string) uintptr
	GLESIdentity() uintptr
}
