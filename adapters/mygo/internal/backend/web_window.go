//go:build mygo_custom_backend && !js

package mygo

import "github.com/egoist/mygo/backend"

func (w *window) LoadURL(u string) {
	if w.page != nil {
		w.page.LoadURL(u)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) LoadHTML(content, base string) {
	if w.page != nil {
		w.page.LoadHTML(content, base)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) LoadFile(path, fragment string) {
	if w.page != nil {
		w.page.LoadFile(path, fragment)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) Reload(bypass bool) {
	if w.page != nil {
		w.page.Reload(bypass)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) Eval(script string) {
	if w.page != nil {
		w.page.Eval(script)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) StopLoading() {
	if w.page != nil {
		w.page.StopLoading()
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) GoBack() {
	if w.page != nil {
		w.page.GoBack()
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) GoForward() {
	if w.page != nil {
		w.page.GoForward()
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) SetZoom(zoom float64) {
	if w.page != nil {
		w.page.SetZoom(zoom)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) SetUserAgent(agent string) {
	if w.page != nil {
		w.page.SetUserAgent(agent)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) OpenDevTools() {
	if w.page != nil {
		w.page.OpenDevTools()
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) Print() {
	if w.page != nil {
		w.page.Print()
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) CanGoBack() bool {
	if w.page != nil {
		return w.page.CanGoBack()
	}
	return false
}
func (w *window) CanGoForward() bool {
	if w.page != nil {
		return w.page.CanGoForward()
	}
	return false
}
func (w *window) URL() string {
	if w.page != nil {
		return w.page.URL()
	}
	return ""
}
func (w *window) IsLoading() bool {
	if w.page != nil {
		return w.page.IsLoading()
	}
	return false
}
func (w *window) Zoom() float64 {
	if w.page != nil {
		return w.page.Zoom()
	}
	return 1
}
func (w *window) UserAgent() string {
	if w.page != nil {
		return w.page.UserAgent()
	}
	return ""
}
func (w *window) IsDevToolsOpened() bool {
	if w.page != nil {
		return w.page.IsDevToolsOpened()
	}
	return false
}
func (w *window) CallAsyncFunction(script string, done func(string, error)) {
	if w.page != nil {
		w.page.CallAsyncFunction(script, done)
	} else if done != nil {
		done("", backend.ErrUnsupported)
	}
}
func (w *window) CapturePage(done func([]byte, error)) {
	if w.page != nil {
		w.page.CapturePage(done)
	} else if done != nil {
		done(nil, backend.ErrUnsupported)
	}
}
func (w *window) PrintToPDF(o backend.PDFOptions, done func([]byte, error)) {
	if w.page != nil {
		w.page.PrintToPDF(o, done)
	} else if done != nil {
		done(nil, backend.ErrUnsupported)
	}
}
func (w *window) SetUserScripts(scripts []backend.UserScript) {
	if w.page != nil {
		w.page.SetUserScripts(scripts)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) IsAudible() bool {
	return w.page != nil && w.page.IsAudible()
}
func (w *window) SetAudioMuted(muted bool) {
	if w.page != nil {
		w.page.SetAudioMuted(muted)
	} else {
		w.a.serviceError = backend.ErrUnsupported
	}
}
func (w *window) IsAudioMuted() bool {
	return w.page != nil && w.page.IsAudioMuted()
}
func (w *window) SessionState() []byte {
	if w.page != nil {
		return w.page.SessionState()
	}
	return nil
}
func (w *window) RestoreSessionState(state []byte) bool {
	if w.page != nil {
		return w.page.RestoreSessionState(state)
	}
	return false
}
func (w *window) DroppedFiles() []string {
	if w.page != nil {
		return w.page.DroppedFiles()
	}
	return nil
}
