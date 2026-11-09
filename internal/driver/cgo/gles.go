//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"unsafe"
)

func glStatus(code C.int) error {
	if code == 0 {
		return nil
	}
	if code == -2 {
		return host.ErrSurfaceLost
	}
	return fmt.Errorf("ability GLES: %s", C.GoString(C.og_gl_error()))
}
func (p *Platform) BeginGLES(s host.Surface) error {
	if s.WindowID < 0 || uint64(s.WindowID) > 1<<32-1 || !s.Valid() {
		return host.ErrSurfaceLost
	}
	// A retained descriptor must match the executor's latest geometry and attachment.
	if session := current.Load(); session != nil && session.Platform() == p {
		if known := session.SurfaceFor(s.WindowID); known.Generation > 0 && known != s {
			return host.ErrSurfaceLost
		}
	}
	return glStatus(C.og_gl_begin_window(C.uint32_t(s.WindowID), C.uint64_t(s.Generation), C.int(s.Width), C.int(s.Height), C.double(s.Scale)))
}
func (p *Platform) BeginGLESResources() error { return glStatus(C.og_gl_begin_resources()) }
func (p *Platform) EndGLES(present bool) error {
	v := 0
	if present {
		v = 1
	}
	return glStatus(C.og_gl_end(C.int(v)))
}
func (p *Platform) GLESInfo() gpu.Info {
	return gpu.Info{Version: C.GoString(C.og_gl_info()), Presents: uint64(C.og_gl_presents()), Draws: uint64(C.og_gl_draws())}
}
func (p *Platform) GLESProcAddress(name string) uintptr {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return uintptr(C.og_gl_proc(n))
}
func (p *Platform) GLESIdentity() uintptr { return uintptr(C.og_gl_context()) }
