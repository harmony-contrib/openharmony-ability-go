//go:build openharmony && cgo

// Package cgo implements host.Platform using openharmony-ability-c.
// Applications register their factory from init; their main function is not
// called when Go is embedded as a c-archive or c-shared library.
package cgo

/*
#cgo CFLAGS: -std=c11
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"fmt"
	"image"
	"math"
	"os"
	"os/openharmony"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unsafe"

	_ "github.com/harmony-contrib/openharmony-ability-c"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
)

type Factory func(*host.Session) (host.Handler, error)

var factories = struct {
	sync.Mutex
	values map[string]Factory
}{values: make(map[string]Factory)}
var current atomic.Pointer[host.Session]
var activating atomic.Pointer[host.Session]
var selected atomic.Value
var requested atomic.Value
var lastError atomic.Value

func activeSession() *host.Session {
	if s := activating.Load(); s != nil {
		return s
	}
	return current.Load()
}

// SetSurfaceTexture opts into texture-backed XComponent rendering (API 18+) so
// native UI alpha-blends cleanly over underlay WebViews. Call from init before
// the render surface mounts.
func SetSurfaceTexture(enabled bool) error {
	on := C.int(0)
	if enabled {
		on = 1
	}
	return status(C.og_set_surface_texture(on))
}

// Register installs one selectable application before the native session starts.
func Register(name string, factory Factory) {
	factories.Lock()
	defer factories.Unlock()
	if name == "" || factory == nil || factories.values[name] != nil {
		panic("ability: invalid or duplicate factory")
	}
	factories.values[name] = factory
	if selected.Load() == nil {
		selected.Store(name)
		requested.Store(name)
	}
}

type Platform struct {
	serviceState
	lastText host.TextState
	hasText  bool
}

func (*Platform) Wake() error { return status(C.og_wake()) }
func (*Platform) StepEvent() error {
	rc := C.og_step_event()
	if rc == 0 {
		return host.ErrClosed
	}
	if rc > 0 {
		return nil
	}
	return status(rc)
}
func (p *Platform) SetTextInput(t host.TextState) error {
	if p.hasText && p.lastText == t {
		return nil
	}
	text := utf16.Encode([]rune(t.Surrounding))
	if t.Secure {
		for i := range text {
			text[i] = '•'
		}
	}
	var data *C.uint16_t
	if len(text) > 0 {
		// The state contains a pointer. Use C-owned storage so passing the
		// containing struct never exposes an unpinned Go pointer to C. The
		// Ability API copies the UTF-16 buffer before returning.
		data = (*C.uint16_t)(C.CBytes(unsafe.Slice((*byte)(unsafe.Pointer(&text[0])), len(text)*2)))
		defer C.free(unsafe.Pointer(data))
	}
	var width, height C.int
	var scale C.double
	C.og_metrics(&width, &height, &scale)
	var originX, originY C.double
	C.og_surface_origin(&originX, &originY)
	native := C.OHAbility_TextInputState{text: data, length: C.size_t(len(text)), selection_start: C.int32_t(t.Selection.Start), selection_end: C.int32_t(t.Selection.End), active: C.bool(t.Active), multiline: C.bool(t.Multiline), secure: C.bool(t.Secure), caret_x: C.double(t.Caret.X)*scale + originX, caret_y: C.double(t.Caret.Y)*scale + originY, caret_width: C.double(max(t.Caret.Width, 1)) * scale, caret_height: C.double(max(t.Caret.Height, 1)) * scale}
	if err := status(C.OHAbility_UpdateTextInput(&native)); err != nil {
		return err
	}
	p.lastText = t
	p.hasText = true
	return nil
}

func (*Platform) Capabilities() host.Capabilities {
	return host.Capabilities{Touch: true, Keyboard: true, TextInput: true, Composition: true, MultipleSurfaces: true, GLES: true}
}

func (*Platform) Insets(windowID int) host.Insets {
	if windowID < 0 {
		return host.Insets{}
	}
	var top, left, bottom, right C.double
	C.og_insets(C.uint32_t(windowID), &top, &left, &bottom, &right)
	return host.Insets{Top: float64(top), Left: float64(left), Bottom: float64(bottom), Right: float64(right)}
}

func (*Platform) SetBackAvailable(on bool) {
	if on {
		C.og_set_back_available(1)
	} else {
		C.og_set_back_available(0)
	}
}
func status(code C.int) error {
	if code == 0 {
		return nil
	}
	if code == -2 {
		return host.ErrSurfaceLost
	}
	return fmt.Errorf("ability native: %d", int(code))
}
func report(err error) {
	if err == nil {
		return
	}
	lastError.Store(err.Error())
	c := C.CString(err.Error())
	defer C.free(unsafe.Pointer(c))
	C.og_log(c)
}
func activate(name string) error {
	factories.Lock()
	factory := factories.values[name]
	factories.Unlock()
	if factory == nil {
		return fmt.Errorf("ability: unknown example %q", name)
	}
	p := new(Platform)
	p.initServices()
	s := host.New(p)
	activating.Store(s)
	h, err := factory(s)
	if err != nil {
		activating.CompareAndSwap(s, nil)
		s.Close()
		p.closeVideos()
		p.closeCameras()
		p.closeProtocols()
		return err
	}
	if err = s.Attach(h); err != nil {
		activating.CompareAndSwap(s, nil)
		s.Close()
		p.closeVideos()
		p.closeCameras()
		p.closeProtocols()
		return err
	}
	old := current.Swap(s)
	activating.CompareAndSwap(s, nil)
	if old != nil {
		old.Close()
		old.Platform().(*Platform).closeVideos()
		old.Platform().(*Platform).closeCameras()
		old.Platform().(*Platform).closeProtocols()
	}
	p.startServices(s)
	selected.Store(name)
	lastError.Store("")
	var w, hgt C.int
	var scale C.double
	var ox, oy C.double
	C.og_surface_origin(&ox, &oy)
	if C.og_metrics(&w, &hgt, &scale) == 0 && w > 0 && hgt > 0 {
		return s.Dispatch(host.Event{Kind: host.SurfaceCreated, Insets: p.Insets(0), Surface: host.Surface{Width: int(w), Height: int(hgt), Scale: float64(scale), OriginX: float64(ox), OriginY: float64(oy)}})
	}
	return nil
}

//export GoAbilityInit
func GoAbilityInit() C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	base := C.GoString(C.OHAbility_GetBasePath())
	if base != "" {
		cache := filepath.Join(base, ".ability-go-cache")
		temp := filepath.Join(cache, "tmp")
		if err := os.MkdirAll(temp, 0700); err != nil {
			report(err)
			return -1
		}
		if err := openharmony.Configure(openharmony.Config{FilesDir: base, CacheDir: cache, TempDir: temp}); err != nil {
			report(err)
			return -1
		}
	}
	name, _ := selected.Load().(string)
	if err := activate(name); err != nil {
		report(err)
		return -1
	}
	for {
		req, _ := requested.Load().(string)
		if req == "" || req == name {
			break
		}
		name = req
		if err := activate(name); err != nil {
			report(err)
			return -1
		}
	}
	return 0
}

//export GoAbilityEvent
func GoAbilityEvent(raw *C.OGEvent) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := current.Load()
	if s == nil || raw == nil {
		return
	}
	e := host.Event{WindowID: int(raw.window_id), Kind: host.EventKind(raw.kind), Time: time.Now(), Text: C.GoString(raw.text), Count: int(raw.count), Range: host.TextRange{Start: int(raw.start), End: int(raw.end)}, Command: int(raw.command), Focused: raw.focused != 0, Dark: raw.dark != 0, Precise: raw.precise != 0,
		Insets:  host.Insets{Top: float64(raw.inset_top), Left: float64(raw.inset_left), Bottom: float64(raw.inset_bottom), Right: float64(raw.inset_right)},
		Surface: host.Surface{WindowID: int(raw.window_id), Width: int(raw.width), Height: int(raw.height), Scale: float64(raw.scale), OriginX: float64(raw.origin_x), OriginY: float64(raw.origin_y)},
		Pointer: host.Pointer{Action: host.PointerAction(raw.action), ID: int32(raw.id), Button: uint8(raw.button), Touch: raw.touch != 0, X: float64(raw.x), Y: float64(raw.y), ScreenX: float64(raw.screen_x), ScreenY: float64(raw.screen_y), Pressure: float64(raw.pressure)},
		Key:     host.Key{Code: int32(raw.code), Rune: rune(raw.count), Down: raw.down != 0}, X: float64(raw.x), Y: float64(raw.y)}
	if e.Kind >= host.DragEnter && e.Kind <= host.DragEnd {
		e.Drag = host.Drag{X: e.X, Y: e.Y, Text: e.Text, Operation: int(raw.operation), Result: int(raw.result),
			HasGlobalPoint: raw.drag_has_global != 0, GlobalX: float64(raw.drag_global_x), GlobalY: float64(raw.drag_global_y)}
		if raw.drag_entry_count <= C.OH_ABILITY_DRAG_MAX_ENTRIES && raw.drag_entries != nil {
			for _, entry := range unsafe.Slice(raw.drag_entries, int(raw.drag_entry_count)) {
				if entry.length <= 16<<20 && (entry.length == 0 || entry.data != nil) {
					e.Drag.Entries = append(e.Drag.Entries, host.DragEntry{Type: services.MIMEDragFormat(C.GoString(entry._type)), Data: C.GoBytes(unsafe.Pointer(entry.data), C.int(entry.length)), Item: uint32(entry.item)})
				}
			}
		}
		for _, uri := range strings.Split(C.GoString(raw.uris), "\n") {
			if uri != "" {
				e.Drag.URIs = append(e.Drag.URIs, uri)
			}
		}
	}
	if e.Kind == host.AccessibilityAction {
		e.AccessAction = host.AccessAction{NodeID: int64(raw.node_id), Action: int32(raw.action), Argument: C.GoString(raw.argument)}
	}
	if e.Kind == host.ScrollInput {
		e.Pointer.X, e.Pointer.Y = float64(raw.pointer_x), float64(raw.pointer_y)
	}
	if e.Kind == host.SurfaceCreated || e.Kind == host.SurfaceChanged || e.Kind == host.SurfaceDestroyed || e.Kind == host.SurfaceMoved || e.Kind == host.FocusChanged {
		if p, ok := s.Platform().(*Platform); ok {
			p.hasText = false
		}
	}
	if p, ok := s.Platform().(*Platform); ok {
		if e.Kind == host.Foreground {
			p.drainOpenURL(false)
		}
		if e.Kind == host.ConfigurationChanged {
			p.invalidateAccessibilityState()
			e.Configuration = p.Configuration()
			e.Dark = e.Configuration.Dark
		}
	}
	err := s.Dispatch(e)
	if err != host.ErrSurfaceLost && err != host.ErrClosed {
		report(err)
	}
}

//export GoAbilityQuit
func GoAbilityQuit() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if s := current.Swap(nil); s != nil {
		s.Platform().(*Platform).closeProtocols()
		s.Close()
		s.Platform().(*Platform).closeVideos()
		s.Platform().(*Platform).closeCameras()
	}
}

//export GoAbilitySelect
func GoAbilitySelect(value *C.char) C.int {
	name := C.GoString(value)
	factories.Lock()
	exists := factories.values[name] != nil
	factories.Unlock()
	if !exists {
		return -1
	}
	requested.Store(name)
	s := current.Load()
	if s == nil {
		return 0
	}
	if active, _ := selected.Load().(string); active == name {
		return 0
	}
	if err := s.Post(func() { report(activate(name)) }); err != nil {
		return -1
	}
	return 0
}

//export GoAbilityMetric
func GoAbilityMetric(index C.int) C.longlong {
	s := current.Load()
	if s == nil {
		return 0
	}
	v := s.Stats()
	switch index {
	case 0:
		return C.longlong(v.Events)
	case 1:
		return C.longlong(v.Frames)
	case 2:
		return C.longlong(v.Wakes)
	case 3:
		return C.longlong(v.SurfaceGeneration)
	}
	return 0
}

//export GoAbilityDetail
func GoAbilityDetail() *C.char {
	s := current.Load()
	if s == nil {
		return C.CString("")
	}
	return C.CString(s.Stats().Detail)
}

//export GoAbilityName
func GoAbilityName() *C.char { name, _ := selected.Load().(string); return C.CString(name) }

//export GoAbilityError
func GoAbilityError() *C.char { err, _ := lastError.Load().(string); return C.CString(err) }

func nativeStyle(s typography.Style) (C.OGStyle, func()) {
	if s.Size <= 0 {
		s.Size = 14
	}
	if s.Weight <= 0 {
		s.Weight = 400
	}
	family, language, features := C.CString(s.Family), C.CString(s.Language), C.CString(s.Features)
	italic := 0
	if s.Italic {
		italic = 1
	}
	colored := 0
	if s.HasTextColor {
		colored = 1
	}
	return C.OGStyle{size: C.double(s.Size), weight: C.double(s.Weight), spacing: C.double(s.LetterSpacing), italic: C.int(italic), color: C.uint32_t(s.TextColor), colored: C.int(colored), family: family, language: language, features: features}, func() {
		C.free(unsafe.Pointer(family))
		C.free(unsafe.Pointer(language))
		C.free(unsafe.Pointer(features))
	}
}
func (*Platform) Measure(text string, style typography.Style) (typography.Metrics, error) {
	value := C.CString(text)
	defer C.free(unsafe.Pointer(value))
	native, free := nativeStyle(style)
	defer free()
	var m C.OGTextMetrics
	err := status(C.og_measure(value, native, &m))
	return typography.Metrics{Width: float64(m.width), Ascent: float64(m.ascent), Descent: float64(m.descent)}, err
}
func (p *Platform) Rasterize(text string, style typography.Style, scale float64) (typography.Image, error) {
	if !(scale > 0) || scale > 16 || math.IsInf(scale, 0) || math.IsNaN(scale) {
		return typography.Image{}, fmt.Errorf("ability: invalid text scale")
	}
	m, err := p.Measure(text, style)
	if err != nil {
		return typography.Image{}, err
	}
	w, h := int(math.Ceil(m.Width*scale))+4, int(math.Ceil((m.Ascent+m.Descent)*scale))+4
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || w*h > 16<<20 {
		return typography.Image{}, fmt.Errorf("ability: text bitmap too large")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	value := C.CString(text)
	defer C.free(unsafe.Pointer(value))
	native, free := nativeStyle(style)
	defer free()
	err = status(C.og_raster(value, native, C.double(scale), (*C.uchar)(unsafe.Pointer(&img.Pix[0])), C.int(w), C.int(h)))
	return typography.Image{Pixels: img, Baseline: m.Ascent * scale}, err
}

// IsApplicationThread reports the actual Ability C executor, not a Go goroutine.
func (p *Platform) IsApplicationThread() bool { return C.og_is_application_thread() != 0 }

// Terminate requests native Ability shutdown asynchronously, after Go cleanup.
// The ArkTS host installs its context-bound exit handler during window setup.
func (p *Platform) Terminate() error { return status(C.og_terminate()) }
