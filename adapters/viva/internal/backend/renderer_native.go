//go:build openharmony && cgo

package viva

import (
	"github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	native "github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
)

func newRenderer(n native.NativeGLES) render.GLES { return render.New(n) }
