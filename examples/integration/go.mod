module github.com/harmony-contrib/openharmony-ability-go/examples/integration

go 1.27.3

require (
	github.com/egoist/mygo v0.0.0
	github.com/harmony-contrib/openharmony-ability-go v0.0.0
	github.com/harmony-contrib/openharmony-ability-go/adapters/mygo v0.0.0
	github.com/harmony-contrib/openharmony-ability-go/adapters/viva v0.0.0
	github.com/vivaui/viva v0.0.0
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/egoist/mygo => ../../../../southorange/mygo

replace github.com/harmony-contrib/openharmony-ability-go/adapters/mygo => ../../adapters/mygo

replace github.com/harmony-contrib/openharmony-ability-go => ../..

replace github.com/vivaui/viva => ../../../../southorange/viva

replace github.com/harmony-contrib/openharmony-ability-go/adapters/viva => ../../adapters/viva
