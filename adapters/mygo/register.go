//go:build openharmony && cgo

package mygo

import (
	"fmt"
	mygohost "github.com/egoist/mygo/host"
	impl "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo/internal/backend"
	"github.com/harmony-contrib/openharmony-ability-go/internal/driver/cgo"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/validation"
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
		probe, err := validation.Text(s)
		if err != nil {
			return nil, err
		}
		pluginProbe, err := validation.Services(s)
		if err != nil {
			return nil, err
		}
		if pluginProbe != "" {
			probe += "; " + pluginProbe
		}
		b, err := impl.New(s)
		if err != nil {
			return nil, err
		}
		b.Detail = func() string {
			detail := ""
			if o.detail != nil {
				detail = o.detail()
			}
			if probe != "" {
				detail = fmt.Sprintf("%s; %s", detail, probe)
			}
			return detail
		}
		if err = mygohost.Use(b); err != nil {
			return nil, err
		}
		b.InstallSystemProxy()
		b.InstallVideo()
		if err = entry(); err != nil {
			b.Close(s)
			return nil, err
		}
		return b, nil
	})
}
