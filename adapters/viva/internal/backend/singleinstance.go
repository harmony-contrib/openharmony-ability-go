package viva

import (
	"slices"
	"sync"

	"github.com/vivaui/viva/app/singleinstance"
)

// InstallSingleInstance wires Viva's app/singleinstance package for an Ability
// process whose singleton lifecycle is owned by OpenHarmony rather than a Unix
// socket in /run/user or a user config directory.
func (a *Adapter) InstallSingleInstance() {
	if a.singleInstRelease != nil {
		a.singleInstRelease()
	}
	var (
		mu       sync.Mutex
		handlers = make(map[string]func([]string))
	)
	a.singleInstRelease = singleinstance.UseClaimer(func(id string, args []string, onLaunch func([]string)) (func(), bool, error) {
		mu.Lock()
		if existing := handlers[id]; existing != nil {
			mu.Unlock()
			copied := slices.Clone(args)
			go existing(copied)
			return nil, false, nil
		}
		handlers[id] = onLaunch
		mu.Unlock()
		return func() {
			mu.Lock()
			delete(handlers, id)
			mu.Unlock()
		}, true, nil
	})
}
