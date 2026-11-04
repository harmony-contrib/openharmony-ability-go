// Package gpu defines the graphics target supplied by the native host.
// Renderers belong to framework adapters; the host only owns its context.
package gpu

import "github.com/harmony-contrib/openharmony-ability-go/internal/host"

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
