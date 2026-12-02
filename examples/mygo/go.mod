module github.com/harmony-contrib/openharmony-ability-go/examples/mygo

go 1.27.3

require (
	github.com/egoist/mygo v0.0.0-00010101000000-000000000000
	github.com/harmony-contrib/openharmony-ability-go v0.0.0-20261202114158-6e2ff14b24a2
	github.com/harmony-contrib/openharmony-ability-go/adapters/mygo v0.0.0-20261202114158-6e2ff14b24a2
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/harmony-contrib/openharmony-ability-c v0.0.0-20261202120144-27a729cf907c // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/egoist/mygo => github.com/richerfu/mygo v0.0.0-20261202090337-854a990811b6

replace github.com/harmony-contrib/openharmony-ability-go => ../..

replace github.com/harmony-contrib/openharmony-ability-go/adapters/mygo => ../../adapters/mygo
