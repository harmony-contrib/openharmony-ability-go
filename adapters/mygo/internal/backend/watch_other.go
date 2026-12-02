//go:build mygo_host && !linux && !js

package mygo

import backend "github.com/egoist/mygo/host"

func (*Adapter) NewFileWatch(func(backend.FileWatchNotice)) (backend.FileWatch, error) {
	return nil, backend.ErrUnsupported
}
