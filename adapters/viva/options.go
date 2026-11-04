// Package viva registers unchanged Go UI applications with the
// OpenHarmony Ability host. Native handles and rendering operations stay in
// the adapter implementation.
package viva

type options struct{ detail func() string }
type Option func(*options)

// WithDiagnostics adds a model snapshot to the host's explicit inspection.
// The callback runs on the application's serial UI thread.
func WithDiagnostics(detail func() string) Option { return func(o *options) { o.detail = detail } }
