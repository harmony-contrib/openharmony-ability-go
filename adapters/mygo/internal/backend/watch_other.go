//go:build mygo_custom_backend && !linux && !js

package mygo

import "github.com/egoist/mygo/backend"

func (*Adapter) NewFileWatch(func(backend.FileWatchNotice)) (backend.FileWatch, error) {
	return nil, backend.ErrUnsupported
}
