//go:build mygo_host && !js

package mygo

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func mapDeviceError(err error) error {
	if errors.Is(err, host.ErrUnsupported) {
		return backend.ErrUnsupported
	}
	return err
}

var (
	_ backend.InsetSurface  = (*window)(nil)
	_ backend.TouchSurface  = (*window)(nil)
	_ backend.DeviceBackend = (*Adapter)(nil)
)

// Haptic plays a tactile haptic feedback pattern on the device.
func (a *Adapter) Haptic(kind string) {
	if d, ok := a.session.Platform().(services.Device); ok {
		a.serviceError = d.PlayHaptic(kind)
	}
}

// SetSystemBars configures status/navigation bar icon style ("auto", "light",
// or "dark") and visibility.
func (a *Adapter) SetSystemBars(style string, hidden bool) {
	d, ok := a.session.Platform().(services.Device)
	if !ok {
		return
	}
	winID := 0
	if w := a.mainWindow(); w != nil && w.id >= 0 {
		winID = w.id
	}
	_ = a.session.Post(func() {
		if a.closed {
			return
		}
		if err := d.SetSystemBars(winID, style, hidden); err != nil {
			a.serviceError = err
		}
	})
}

// SetOrientations limits the permitted screen orientations (0 for any).
func (a *Adapter) SetOrientations(mask uint32) {
	d, ok := a.session.Platform().(services.Device)
	if !ok {
		return
	}
	_ = a.session.Post(func() {
		if a.closed {
			return
		}
		if err := d.SetOrientations(mask); err != nil {
			a.serviceError = err
		}
	})
}

// Share presents the system share sheet for s and invokes done when finished.
func (a *Adapter) Share(s backend.ShareRequest, done func(error)) {
	_ = a.session.Post(func() {
		if a.closed {
			if done != nil {
				done(backend.ErrUnsupported)
			}
			return
		}
		d, ok := a.session.Platform().(services.Device)
		if !ok {
			if done != nil {
				done(backend.ErrUnsupported)
			}
			return
		}
		err := d.Share(services.ShareRequest{
			Text:  s.Text,
			URL:   s.URL,
			Paths: slices.Clone(s.Paths),
			X:     s.X,
			Y:     s.Y,
		})
		if done != nil {
			done(mapDeviceError(err))
		}
	})
}

// SaveFile lets the user pick a destination via the native save dialog and
// copies the file at path there.
func (a *Adapter) SaveFile(path, name string, done func(saved string, err error)) {
	_ = a.session.Post(func() {
		if a.closed {
			if done != nil {
				done("", backend.ErrUnsupported)
			}
			return
		}
		sys, err := a.system()
		if err != nil {
			if done != nil {
				done("", mapDeviceError(err))
			}
			return
		}
		suggested := name
		if suggested == "" && path != "" {
			suggested = filepath.Base(path)
		}
		parentID, hasParent := dialogs{a}.dialogParent(nil)
		paths, err := sys.ChooseFiles(services.FileDialog{
			Kind:            "save-file",
			SuggestedName:   suggested,
			HasParentWindow: hasParent,
			ParentWindowID:  parentID,
		})
		if err != nil {
			if done != nil {
				done("", mapDeviceError(err))
			}
			return
		}
		if len(paths) == 0 || paths[0] == "" {
			if done != nil {
				done("", nil)
			}
			return
		}
		dest := paths[0]
		if err := copyFileContents(path, dest); err != nil {
			if done != nil {
				done("", err)
			}
			return
		}
		if done != nil {
			done(dest, nil)
		}
	})
}

func copyFileContents(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Battery reports the current battery level, charging, and low-power state.
func (a *Adapter) Battery() backend.BatteryStatus {
	if d, ok := a.session.Platform().(services.Device); ok {
		if st, err := d.BatteryStatus(); err == nil {
			return backend.BatteryStatus{
				Level:    st.Level,
				Charging: st.Charging,
				LowPower: st.LowPower,
			}
		}
	}
	if sd, ok := a.session.Platform().(services.SystemDetails); ok {
		if ps, err := sd.PowerStatus(); err == nil && ps.HasBattery {
			return backend.BatteryStatus{Level: -1, Charging: !ps.OnBattery}
		}
	}
	return backend.BatteryStatus{Level: -1}
}

// SetBarItems records and pushes the navigation bar items for w.
func (a *Adapter) SetBarItems(win backend.Window, items []backend.BarItem) {
	w, ok := win.(*window)
	if !ok || w.closed {
		return
	}
	w.barItems = slices.Clone(items)
	nav := a.navigationService()
	if nav == nil {
		return
	}
	a.watchNavigation()
	navItems := make([]services.NavigationBarItem, len(items))
	for i, it := range items {
		navItems[i] = services.NavigationBarItem{
			ID:      i + 1,
			Title:   it.Title,
			Symbol:  it.Symbol,
			IconPNG: slices.Clone(it.Icon),
		}
	}
	if err := nav.SetBarItems(w.id, navItems); err != nil {
		a.serviceError = err
	}
}

// Insets reports safe-area and keyboard edge insets in logical DIPs.
func (w *window) Insets() backend.Insets {
	return w.insets
}

// Haptic plays a tactile feedback pattern for the touch surface.
func (w *window) Haptic(kind string) {
	if w.a != nil {
		w.a.Haptic(kind)
	}
}

// ShowEditMenu presents the editing commands ("cut", "copy", "paste",
// "selectAll") near (x, y) in logical DIPs; selections arrive as
// SurfaceCommand events on the window handler.
func (w *window) ShowEditMenu(x, y float64, actions []string) {
	if w.closed || len(actions) == 0 {
		w.HideEditMenu()
		return
	}
	n, err := w.a.watchMenu()
	if err != nil {
		w.a.serviceError = err
		return
	}
	w.a.editMenuGen++
	gen := w.a.editMenuGen
	w.a.editMenuWindow = w
	items := make([]services.MenuItem, 0, len(actions))
	for _, action := range actions {
		if action == "" {
			continue
		}
		items = append(items, services.MenuItem{
			ID:      fmt.Sprintf("edit:%d:%s", gen, action),
			Title:   editMenuTitle(action),
			Enabled: true,
		})
	}
	if len(items) == 0 {
		w.HideEditMenu()
		return
	}
	px, py := int(math.Round(x)), int(math.Round(y))
	if err := n.PopupMenu(w.id, items, px, py, true); err != nil {
		w.a.serviceError = err
		w.a.editMenuWindow = nil
	}
}

// HideEditMenu invalidates any pending touch edit-menu selection.
func (w *window) HideEditMenu() {
	if w.a != nil && w.a.editMenuWindow == w {
		w.a.editMenuGen++
		w.a.editMenuWindow = nil
	}
}

func (a *Adapter) handleEditMenuClick(id string) {
	rest, ok := strings.CutPrefix(id, "edit:")
	if !ok {
		return
	}
	sep := strings.IndexByte(rest, ':')
	if sep <= 0 {
		return
	}
	gen, err := strconv.ParseUint(rest[:sep], 10, 64)
	if err != nil || gen != a.editMenuGen {
		return
	}
	action := rest[sep+1:]
	w := a.editMenuWindow
	a.editMenuWindow = nil
	if w == nil || w.closed || w.handler == nil || action == "" {
		return
	}
	w.handler.SurfaceEvent(backend.SurfaceEvent{
		Kind: backend.SurfaceCommand,
		Text: action,
		Mods: w.mods,
	})
}

func editMenuTitle(action string) string {
	switch action {
	case "cut":
		return "Cut"
	case "copy":
		return "Copy"
	case "paste":
		return "Paste"
	case "selectAll":
		return "Select All"
	default:
		return action
	}
}

// ShowMagnifier tracks the requested magnifier anchor in logical DIPs.
// OpenHarmony NDK does not expose a standalone system text magnifier overlay.
func (w *window) ShowMagnifier(x, y float64) {
	w.magnifierVisible = true
	w.magnifierX, w.magnifierY = x, y
}

// HideMagnifier hides the tracked magnifier state.
func (w *window) HideMagnifier() {
	w.magnifierVisible = false
}

// SetBackAvailable configures whether the host intercepts system back gestures
// for this window instead of letting OpenHarmony run predictive back.
func (w *window) SetBackAvailable(on bool) {
	w.backAvailable = on
	if w.a != nil {
		w.a.syncBackAvailable()
	}
}

func (a *Adapter) syncBackAvailable() {
	bc, ok := a.session.Platform().(services.BackController)
	if !ok {
		return
	}
	any := false
	for _, w := range a.windows {
		if !w.closed && (w.backAvailable || w.stackDepth > 1 || w.pushedParent != nil) {
			any = true
			break
		}
	}
	bc.SetBackAvailable(any)
}

func (w *window) handleBackPress() error {
	if w.opts.Surface && w.handler != nil {
		for _, k := range []backend.Key{backend.KeyEscape, backend.KeyBack} {
			taken := w.handler.SurfaceEvent(backend.SurfaceEvent{
				Kind: backend.KeyPressed,
				Key:  k,
				Mods: w.mods,
			})
			w.handler.SurfaceEvent(backend.SurfaceEvent{
				Kind: backend.KeyReleased,
				Key:  k,
				Mods: w.mods,
			})
			if taken {
				return w.a.err
			}
		}
	}
	if w.page != nil && w.page.CanGoBack() {
		w.page.GoBack()
		return w.a.err
	}
	if w.backAvailable {
		return w.a.err
	}
	if w.id > 0 {
		if w.handler != nil && w.handler.ShouldClose() {
			w.Close()
		}
		return w.a.err
	}
	if w.a.handler != nil && w.a.handler.QuitRequested() {
		w.a.Quit()
	}
	return w.a.err
}
