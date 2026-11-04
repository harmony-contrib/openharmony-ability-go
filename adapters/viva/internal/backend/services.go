package viva

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	filter "golang.org/x/image/draw"
	"image"
	"image/draw"
	"math"
)

func (a *Adapter) nativeSystem() (services.System, error) {
	if s, ok := a.session.Platform().(services.System); ok {
		return s, nil
	}
	return nil, host.ErrUnsupported
}
func (a *Adapter) queueWindow(r services.WindowRequest) error {
	s, err := a.nativeSystem()
	if err != nil {
		return err
	}
	return a.session.Post(func() {
		if e := s.WindowOperation(r); e != nil {
			a.serviceError = e
		}
	})
}
func (a *Adapter) systemServices(result app.BackendServices) app.BackendServices {
	if e, ok := a.session.Platform().(services.Environment); ok {
		result.PreferredLanguages = func() []string {
			c := e.Configuration()
			if c.Language != "" {
				return []string{c.Language}
			}
			return nil
		}
		result.Appearance = func() app.Appearance {
			c := e.Configuration()
			if !c.Known {
				return app.AppearanceUnknown
			}
			if c.Dark {
				return app.AppearanceDark
			}
			return app.AppearanceLight
		}
	}
	system, err := a.nativeSystem()
	if err != nil {
		return result
	}
	filters := func(values []app.FileFilter) []services.FileFilter {
		var out []services.FileFilter
		for _, f := range values {
			out = append(out, services.FileFilter{Name: f.Name, Pattern: f.Pattern})
		}
		return out
	}
	result.OpenURL = system.OpenURL
	result.SchemeHandlerAvailable = system.CheckURLScheme
	result.OpenFiles = func(o app.OpenFileOptions) ([]string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "open-file", Multiple: o.AllowMultiple, Filters: filters(o.Filters)})
		if err == nil && len(paths) == 0 {
			err = app.ErrCanceled
		}
		return paths, err
	}
	result.OpenDirectory = func(o app.OpenDirectoryOptions) (string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "open-folder"})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", app.ErrCanceled
		}
		return paths[0], nil
	}
	result.SaveFile = func(o app.SaveFileOptions) (string, error) {
		paths, err := system.ChooseFiles(services.FileDialog{Kind: "save-file", SuggestedName: o.SuggestedName, Filters: filters(o.Filters)})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", app.ErrCanceled
		}
		return paths[0], nil
	}
	result.SendNotification = func(n app.Notification) error {
		return system.ShowNotification(services.Notification{Tag: "viva", Title: n.Title, Body: n.Body})
	}
	result.ShowFatalError = func(title, message string) {
		_, err := system.ShowPrompt(services.Prompt{Message: title, Detail: message, Level: 2, Buttons: []string{"OK"}, CancelIndex: 0})
		if err != nil {
			a.serviceError = err
		}
	}
	result.SetAppearance = func(v app.Appearance) {
		mode := -1
		if v == app.AppearanceDark {
			mode = 0
		} else if v == app.AppearanceLight {
			mode = 1
		}
		if err := system.SetColorMode(mode); err != nil {
			a.serviceError = err
		}
	}
	result.SetCursor = func(cursor app.Cursor) error {
		styles := map[app.Cursor]int{app.CursorArrow: 0, app.CursorText: 26, app.CursorHand: 19, app.CursorCrosshair: 13, app.CursorWait: 42, app.CursorResizeHorizontal: 5, app.CursorResizeVertical: 6, app.CursorResizeNWSE: 12, app.CursorResizeNESW: 11, app.CursorNotAllowed: 15}
		return a.session.Post(func() {
			if err := a.cursorState.Apply(system, cursor == app.CursorHidden, styles[cursor]); err != nil {
				a.serviceError = err
			}
		})
	}

	result.SetCursorImage = func(v *ui.CursorImage) error {
		if v == nil {
			return fmt.Errorf("viva: nil cursor image")
		}
		w, h := v.Size()
		x, y := v.Hotspot()
		pixels := v.Pixels()
		rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(pixels); i += 4 {
			rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2], rgba.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], pixels[i+3]
		}
		scale := a.session.Surface().Scale
		if scale <= 0 {
			scale = 1
		}
		factor := scale / float64(v.Scale())
		target := image.NewNRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(w)*factor))), max(1, int(math.Round(float64(h)*factor)))))
		filter.ApproxBiLinear.Scale(target, target.Bounds(), rgba, rgba.Bounds(), draw.Src, nil)
		img := services.CursorImage{RGBA: target.Pix, Width: target.Bounds().Dx(), Height: target.Bounds().Dy(), HotX: int(math.Round(float64(x) * factor)), HotY: int(math.Round(float64(y) * factor))}
		return a.session.Post(func() { a.serviceError = system.SetCursorImage(img) })
	}
	return result
}
func (w window) SetFullscreen(on bool) error {
	system, err := w.nativeSystem()
	if err != nil {
		return err
	}
	if err := system.WindowOperation(services.WindowRequest{Action: services.WindowFullscreen, On: on}); err != nil {
		return err
	}
	w.fullscreen = on
	if w.config != nil && w.config.OnFullscreen != nil {
		w.config.OnFullscreen(on)
	}
	return nil
}
func (w window) Fullscreen() bool { return w.fullscreen }
