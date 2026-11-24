//go:build mygo_custom_backend && !js

package mygo

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/backend/render"
	"github.com/egoist/mygo/backend/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (w *window) invalidateDisplay() {
	w.displaySeeded = false
	w.refreshRateKnown = false
	w.colorKnown = false
	w.colorCapabilities = services.DisplayColorInfo{}
	w.colorUnavailable = 0
}

// seedDisplay caches refresh rate and color capabilities from the placement
// display resolved before a sub-window is shown so its initial frame needs no
// synchronous ArkTS display/geometry round-trips.
func (w *window) seedDisplay(displayID int64, displays []services.Display) {
	if w.closed {
		return
	}
	w.displaySeeded = true
	w.refreshRate, w.refreshRateKnown = 0, true
	for _, d := range displays {
		if d.ID == displayID && d.RefreshRate > 0 && !math.IsInf(d.RefreshRate, 0) && !math.IsNaN(d.RefreshRate) {
			w.refreshRate = d.RefreshRate
			break
		}
	}
	w.colorCapabilities, w.colorKnown, w.colorUnavailable = services.DisplayColorInfo{}, true, 0
	if native, ok := w.a.session.Platform().(services.DisplayColor); ok {
		if info, err := native.DisplayColor(displayID); err == nil {
			w.colorCapabilities = info
		} else {
			w.a.serviceError = err
		}
	}
}

// refreshSeededDisplay re-populates a hidden sub-window's display metadata
// right before Show() if an intermediate DisplaysChanged event (such as desktop
// available-area updates during sub-window creation) cleared the initial seed.
func (w *window) refreshSeededDisplay() {
	if w.closed || w.id <= 0 || !w.opts.Surface || w.currentSurface().Valid() || (w.displaySeeded && w.refreshRateKnown && w.colorKnown) {
		return
	}
	if id, _, displays, supported, err := w.initialDisplayPlacement(); supported && err == nil {
		w.seedDisplay(id, displays)
	}
}

// Read services before acquiring the presentation lock. They may synchronously
// dispatch to the application thread which also owns native window changes.
func (w *window) displayColors() services.DisplayColorInfo {
	if w.closed || w.id < 0 || w.a.session == nil || !w.currentSurface().Valid() {
		return services.DisplayColorInfo{}
	}
	if w.colorKnown {
		return w.colorCapabilities
	}
	w.colorKnown = true
	native, ok := w.a.session.Platform().(services.DisplayColor)
	if !ok {
		return services.DisplayColorInfo{}
	}
	system, err := w.a.system()
	if err != nil {
		w.a.serviceError = err
		return services.DisplayColorInfo{}
	}
	displays, err := system.Displays()
	if err != nil {
		w.a.serviceError = err
		return services.DisplayColorInfo{}
	}
	var id int64
	found := false
	if desktop, ok := w.a.session.Platform().(services.DesktopWindows); ok {
		geometry, err := desktop.WindowGeometry(w.id)
		if err == nil {
			id, found = geometry.DisplayID, true
		} else {
			w.a.serviceError = err
		}
	}
	// A sole primary display is unambiguous even when desktop geometry is not
	// exposed by this device. Never guess a primary for a multi-display window.
	if !found && len(displays) == 1 && displays[0].Primary {
		id, found = displays[0].ID, true
	}
	if !found {
		return services.DisplayColorInfo{}
	}
	if !slices.ContainsFunc(displays, func(d services.Display) bool { return d.ID == id }) {
		w.a.serviceError = fmt.Errorf("mygo: window display %d unavailable", id)
		return services.DisplayColorInfo{}
	}
	info, err := native.DisplayColor(id)
	if err != nil {
		w.a.serviceError = err
		return services.DisplayColorInfo{}
	}
	w.colorCapabilities = info
	return info
}

func (w *window) colorSupport() (p3, pq bool) {
	if _, ok := w.a.device.(gpu.ColorGLES); !ok {
		return false, false
	}
	c := w.displayColors()
	// Public native DM_ColorSpace codes, not the ArkTS or NativeBuffer enum.
	p3 = c.ColorSpacesKnown && slices.Contains(c.ColorSpaces, 9) && w.colorUnavailable&(1<<gpu.ColorDisplayP3) == 0
	pq = c.ColorSpacesKnown && slices.Contains(c.ColorSpaces, 3) && c.HDRFormatsKnown && slices.Contains(c.HDRFormats, 2) && w.colorUnavailable&(1<<gpu.ColorBT2020PQ) == 0
	return
}

func (w *window) WideGamut() bool { p3, pq := w.colorSupport(); return p3 || pq }

func (w *window) outputColor(s *render.Scene, hold bool) gpu.ColorSpace {
	if s == nil {
		return gpu.ColorSRGB
	}
	p3, pq := w.colorSupport()
	if !p3 && !pq {
		return gpu.ColorSRGB
	}
	wide, hdr, unknown := hold, false, false
	seen := make(map[uintptr]bool)
	inspectImage := func(img *scene.Image) {
		if img == nil || img.Surface == nil || img.Surface.Native == 0 || seen[img.Surface.Native] {
			return
		}
		seen[img.Surface.Native] = true
		info, err := w.a.videos.colorInfo(img.Surface.Native)
		if err != nil {
			w.a.serviceError = err
			unknown = true
			return
		}
		hdr = hdr || info.Transfer == 1 || info.Transfer == 2
		wide = wide || info.Gamut == 1 || info.Gamut == 2
	}
	inspect := func(s *scene.Scene) {
		wide = wide || len(s.Wide) != 0
		for _, op := range s.Ops {
			inspectImage(op.Image)
		}
		for _, effect := range s.Effects {
			wide = wide || len(effect.WideUniforms) != 0
			for _, img := range effect.Images {
				inspectImage(img)
			}
		}
	}
	inspect(s)
	s.EachCanvas(func(img *scene.Image) { inspect(img.Scene) })
	if unknown {
		return gpu.ColorSRGB
	}
	if hdr {
		if pq {
			return gpu.ColorBT2020PQ
		}
		// P3 SDR output alone cannot preserve HDR highlights. Use the renderer's
		// explicit SDR tone mapping instead of clipping a wide floating image.
		return gpu.ColorSRGB
	}
	if wide {
		if p3 {
			return gpu.ColorDisplayP3
		}
		if pq {
			return gpu.ColorBT2020PQ
		}
	}
	return gpu.ColorSRGB
}
