package viva

import (
	impl "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/backend"
	"github.com/vivaui/viva/app"
)

// Keep optional framework interfaces visible through registration.
type registeredBackend struct{ *impl.Adapter }

func (b registeredBackend) NewOffscreen(c app.BackendOffscreenConfig) (app.BackendOffscreen, error) {
	return b.Adapter.NewOffscreen(c)
}
func (b registeredBackend) SetOpenURLHandler(h func(string)) { b.Adapter.SetOpenURLHandler(h) }

var _ app.OffscreenBackend = registeredBackend{}
