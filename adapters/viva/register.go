//go:build openharmony && cgo

package viva

import (
	impl "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/driver/cgo"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	vivahost "github.com/vivaui/viva/host"
)

// Register installs Viva's host backend before entry runs.
// Call once from init; entry constructs the application's normal framework UI.
func Register(name string, entry func() error, opts ...Option) {
	if entry == nil {
		panic("ability: nil application entry")
	}
	var o options
	for _, apply := range opts {
		if apply != nil {
			apply(&o)
		}
	}
	surfaceTexture := true
	if o.surfaceTexture != nil {
		surfaceTexture = *o.surfaceTexture
	}
	_ = cgo.SetSurfaceTexture(surfaceTexture)
	cgo.Register(name, func(s *host.Session) (host.Handler, error) {
		b, err := impl.New(s)
		if err != nil {
			return nil, err
		}
		b.Detail = o.detail
		if err = vivahost.Use(registeredBackend{b}); err != nil {
			return nil, err
		}
		b.InstallSystemProxy()
		b.InstallAudio()
		b.InstallVideo()
		b.InstallSingleInstance()
		b.InstallSystemAuth()
		b.InstallFileWatch()
		if err = entry(); err != nil {
			b.Close(s)
			return nil, err
		}
		return b, nil
	})
}
