// Package mygo registers unchanged Go UI applications with the
// OpenHarmony Ability host. Native handles and rendering operations stay in
// the adapter implementation.
package mygo

type options struct {
	detail         func() string
	surfaceTexture *bool
}
type Option func(*options)

// WithDiagnostics adds a model snapshot to the host's explicit inspection.
// The callback runs on the application's serial UI thread.
func WithDiagnostics(detail func() string) Option { return func(o *options) { o.detail = detail } }

// WithSurfaceTexture controls whether the native render surface uses a
// texture-backed XComponent (API 18+) for underlay WebView alpha compositing.
// MyGo defaults to true; pure native UI apps without embedded WebViews can pass
// false to keep direct SURFACE presentation.
func WithSurfaceTexture(enabled bool) Option {
	return func(o *options) { o.surfaceTexture = &enabled }
}
