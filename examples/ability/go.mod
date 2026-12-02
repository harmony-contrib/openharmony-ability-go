module github.com/harmony-contrib/openharmony-ability-go/examples/ability

go 1.27.3

require (
	github.com/harmony-contrib/openharmony-ability-go/adapters/viva v0.0.0
	github.com/vivaui/viva v0.0.0
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/harmony-contrib/openharmony-ability-go v0.0.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/harmony-contrib/openharmony-ability-go => ../..

replace github.com/vivaui/viva => ../../../../southorange/viva

replace github.com/harmony-contrib/openharmony-ability-go/adapters/viva => ../../adapters/viva
