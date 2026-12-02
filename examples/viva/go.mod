module github.com/harmony-contrib/openharmony-ability-go/examples/viva

go 1.27.3

require (
	github.com/harmony-contrib/openharmony-ability-go/adapters/viva v0.0.0-20261202114158-6e2ff14b24a2
	github.com/vivaui/viva v0.0.0-00010101000000-000000000000
)

require (
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/harmony-contrib/openharmony-ability-c v0.0.0-20261202120144-27a729cf907c // indirect
	github.com/harmony-contrib/openharmony-ability-go v0.0.0-20261202114158-6e2ff14b24a2 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/harmony-contrib/openharmony-ability-go => ../..

replace github.com/harmony-contrib/openharmony-ability-go/adapters/viva => ../../adapters/viva

replace github.com/vivaui/viva => github.com/richerfu/viva v0.0.0-20261202094211-2ddac621837e
