//go:build openharmony && cgo

package cgo

/*
#include "services.h"
*/
import "C"
import (
	"fmt"
	"sync/atomic"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

var nextShortcut atomic.Uint32

func (p *Platform) RegisterShortcut(shortcut string) error {
	name, mods, key, err := services.ParseShortcut(shortcut)
	if err != nil {
		return err
	}
	if _, exists := p.shortcuts[name]; exists {
		return fmt.Errorf("ability: shortcut already registered")
	}
	id := nextShortcut.Add(1)
	if id == 0 {
		return fmt.Errorf("ability: shortcut IDs exhausted")
	}
	a := new(cArena)
	defer a.free()
	modifiers, free, err := cstrings(mods)
	if err != nil {
		return err
	}
	defer free()
	r := C.OHAbility_ShortcutRegisterRequest{id: C.uint32_t(id), modifiers: modifiers, key: a.str(key)}
	if a.err != nil {
		return a.err
	}
	err = acceptedPlugin(func(t C.uint64_t) C.int { return C.og_GlobalShortcut_Register(t, &r) })
	if err == nil {
		p.shortcuts[name] = id
	}
	return err
}
func (p *Platform) UnregisterShortcut(shortcut string) error {
	name, _, _, err := services.ParseShortcut(shortcut)
	if err != nil {
		return err
	}
	id, exists := p.shortcuts[name]
	if !exists {
		return nil
	}
	r := C.OHAbility_ShortcutUnregisterRequest{id: C.uint32_t(id)}
	err = acceptedPlugin(func(t C.uint64_t) C.int { return C.og_GlobalShortcut_Unregister(t, &r) })
	if err == nil {
		delete(p.shortcuts, name)
	}
	return err
}
func (p *Platform) IsShortcutRegistered(shortcut string) (bool, error) {
	name, _, _, err := services.ParseShortcut(shortcut)
	if err != nil {
		return false, err
	}
	_, exists := p.shortcuts[name]
	return exists, nil
}
func (p *Platform) UnregisterAllShortcuts() error {
	r := C.OHAbility_ShortcutUnregisterAllRequest{}
	err := acceptedPlugin(func(t C.uint64_t) C.int { return C.og_GlobalShortcut_UnregisterAll(t, &r) })
	if err == nil {
		clear(p.shortcuts)
	}
	return err
}
