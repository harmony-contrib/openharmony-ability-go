//go:build openharmony && cgo

package viva

import (
	impl "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/driver/cgo"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	core "github.com/vivaui/viva/app"
)

// Register installs the framework's custom backend before entry runs.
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
	cgo.Register(name, func(s *host.Session) (host.Handler, error) {
		b, err := impl.New(s)
		if err != nil {
			return nil, err
		}
		b.Detail = o.detail
		if err = core.UseBackend(registeredBackend{b}); err != nil {
			return nil, err
		}
		b.InstallSystemProxy()
		if err = entry(); err != nil {
			b.Close(s)
			return nil, err
		}
		return b, nil
	})
}
