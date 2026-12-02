package services

// PluginError is a structured error returned by a native or Go-registered plugin.
type PluginError struct {
	Code    string
	Message string
}

func (e *PluginError) Error() string {
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

// PluginHandler serves JSON method calls for a named plugin.
type PluginHandler interface {
	Call(method string, args []byte) ([]byte, error)
}

// PluginHost forwards generic JSON plugin calls and subscribes to plugin events.
type PluginHost interface {
	CallPlugin(plugin, method string, args []byte) ([]byte, error)
	WatchPluginEvents(fn func(plugin, name string, data []byte))
}
