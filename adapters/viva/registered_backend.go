package viva

import (
	impl "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/backend"
	vivahost "github.com/vivaui/viva/host"
)

// Keep optional framework interfaces visible through registration.
type registeredBackend struct{ *impl.Adapter }

func (b registeredBackend) NewOffscreen(c vivahost.OffscreenConfig) (vivahost.Offscreen, error) {
	return b.Adapter.NewOffscreen(c)
}
func (b registeredBackend) SetOpenURLHandler(h func(string)) { b.Adapter.SetOpenURLHandler(h) }

var _ vivahost.OffscreenBackend = registeredBackend{}
