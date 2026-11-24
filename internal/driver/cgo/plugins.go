//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "plugins.h"
#include "bridge.h"
#include <oh_ability_display_layout.h>
*/
import "C"
import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

type pluginResult struct {
	geometry services.WindowGeometry
	checked  bool
	cookies  []services.WebViewCookie
	codes    []int32
	number   float64
	value    int
	text     string
	files    []string
	displays []services.Display
	err      error
}

var pluginCalls = struct {
	sync.Mutex
	next    atomic.Uint64
	pending map[uint64]chan pluginResult
}{pending: map[uint64]chan pluginResult{}}

var inPluginCall atomic.Int32

func pluginError(status int, message string) error {
	if status == 0 {
		return nil
	}
	if status == int(C.OH_ABILITY_ERROR_NOT_FOUND) || status == int(C.OH_ABILITY_ERROR_UNSUPPORTED) {
		return fmt.Errorf("%w: %s", host.ErrUnsupported, message)
	}
	return fmt.Errorf("ability plugin: status=%d %s", status, message)
}
func finishPlugin(token uint64, r pluginResult) {
	pluginCalls.Lock()
	done := pluginCalls.pending[token]
	delete(pluginCalls.pending, token)
	pluginCalls.Unlock()
	if done != nil {
		done <- r
	}
}
func invokePlugin(start func(C.uint64_t) C.int) (pluginResult, error) {
	inPluginCall.Add(1)
	C.og_plugin_call_enter()
	defer func() {
		C.og_plugin_call_leave()
		inPluginCall.Add(-1)
	}()
	token := pluginCalls.next.Add(1)
	done := make(chan pluginResult, 1)
	pluginCalls.Lock()
	pluginCalls.pending[token] = done
	pluginCalls.Unlock()
	if code := start(C.uint64_t(token)); code != 0 {
		pluginCalls.Lock()
		delete(pluginCalls.pending, token)
		pluginCalls.Unlock()
		return pluginResult{}, pluginError(int(code), "")
	}
	result := <-done
	return result, result.err
}
func acceptedPlugin(start func(C.uint64_t) C.int) error {
	r, err := invokePlugin(start)
	if err == nil && r.value == 0 {
		err = fmt.Errorf("ability plugin: operation rejected")
	}
	return err
}

//export GoAbilityPluginResult
func GoAbilityPluginResult(token C.uint64_t, status, value C.int, text, errorText *C.char) {
	finishPlugin(uint64(token), pluginResult{value: int(value), text: C.GoString(text), err: pluginError(int(status), C.GoString(errorText))})
}

//export GoAbilityPluginFiles
func GoAbilityPluginFiles(token C.uint64_t, status C.int, files **C.char, count C.size_t, errorText *C.char) {
	r := pluginResult{err: pluginError(int(status), C.GoString(errorText))}
	if uint64(count) > 4096 {
		r.err = fmt.Errorf("ability plugin: oversized file list")
	} else if files != nil {
		for _, p := range unsafe.Slice(files, int(count)) {
			r.files = append(r.files, C.GoString(p))
		}
	}
	finishPlugin(uint64(token), r)
}

//export GoAbilityPluginDisplays
func GoAbilityPluginDisplays(token C.uint64_t, status C.int, displays *C.OHAbility_DisplaySnapshot, count C.size_t, errorText *C.char) {
	r := pluginResult{err: pluginError(int(status), C.GoString(errorText))}
	if uint64(count) > 64 {
		r.err = fmt.Errorf("ability plugin: oversized display list")
	} else if displays != nil {
		for _, d := range unsafe.Slice(displays, int(count)) {
			v := services.Display{ID: int64(d.id), Width: int(d.width), Height: int(d.height), Scale: float64(d.density_pixels), Primary: bool(d.is_default)}
			if hz := float64(d.refresh_rate); bool(d.has_refresh_rate) && hz > 0 && !math.IsInf(hz, 0) && !math.IsNaN(hz) {
				v.RefreshRate = hz
			}
			if bool(d.has_available_area) {
				v.WorkArea = services.Bounds{X: int(d.available_area.left), Y: int(d.available_area.top), Width: int(d.available_area.width), Height: int(d.available_area.height)}
			}
			r.displays = append(r.displays, v)
		}
	}
	finishPlugin(uint64(token), r)
}

//export GoAbilityDisplaysChanged
func GoAbilityDisplaysChanged() {
	if s := activeSession(); s != nil {
		// Native plugin callbacks run on the ArkTS thread. No framework callback
		// or synchronous native query may run until this callback has returned.
		_ = s.Post(func() {
			if current.Load() == s || activating.Load() == s {
				report(s.Dispatch(host.Event{Kind: host.DisplaysChanged}))
			}
		})
	}
}
func cstring(value string) (*C.char, error) {
	if strings.ContainsRune(value, 0) {
		return nil, fmt.Errorf("ability plugin: NUL in string")
	}
	return C.CString(value), nil
}
func (p *Platform) WindowOperation(request services.WindowRequest) error {
	if request.WindowID < 0 || uint64(request.WindowID) > 1<<32-1 {
		return fmt.Errorf("ability: invalid window ID")
	}
	text, err := cstring(request.Text)
	if err != nil {
		return err
	}
	defer C.free(unsafe.Pointer(text))
	on := C.int(0)
	if request.On {
		on = 1
	}
	err = acceptedPlugin(func(token C.uint64_t) C.int {
		return C.og_plugin_window(token, C.uint32_t(request.WindowID), C.int(request.Action), on, C.int64_t(request.A), C.int64_t(request.B), C.int64_t(request.C), C.int64_t(request.D), text)
	})
	if err != nil {
		return fmt.Errorf("ability window action %d: %w", request.Action, err)
	}
	return nil
}
func (p *Platform) WindowState(maximized bool) (bool, error) { return p.WindowStateFor(0, maximized) }

//export GoAbilityPluginWindowGeometry
func GoAbilityPluginWindowGeometry(token C.uint64_t, status C.int, value *C.OHAbility_WindowDisplayGeometry, errorText *C.char) {
	r := pluginResult{err: pluginError(int(status), C.GoString(errorText))}
	if value != nil {
		convert := func(b C.OHAbility_RawRect) services.Bounds {
			return services.Bounds{X: int(b.left), Y: int(b.top), Width: int(b.width), Height: int(b.height)}
		}
		r.geometry = services.WindowGeometry{DisplayID: int64(value.display_id), Bounds: convert(value.bounds), ContentBounds: convert(value.content_bounds)}
		if bool(value.has_component_bounds) {
			r.geometry.HasComponentBounds = true
			r.geometry.ComponentBounds = convert(value.component_bounds)
		}
	} else if r.err == nil {
		r.err = fmt.Errorf("ability: missing window geometry")
	}
	finishPlugin(uint64(token), r)
}

func (p *Platform) WindowGeometry(windowID int) (services.WindowGeometry, error) {
	if windowID < 0 || uint64(windowID) > 1<<32-1 {
		return services.WindowGeometry{}, fmt.Errorf("ability: invalid window ID")
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_window_geometry(t, C.uint32_t(windowID)) })
	return r.geometry, err
}

func (p *Platform) SetWindowBoundsOnDisplay(windowID int, displayID int64, bounds services.Bounds) error {
	if windowID < 0 || uint64(windowID) > 1<<32-1 || displayID < 0 || displayID > 1<<53-1 ||
		bounds.X < -1<<31 || bounds.X > 1<<31-1 || bounds.Y < -1<<31 || bounds.Y > 1<<31-1 ||
		bounds.Width <= 0 || bounds.Width > 1<<31-1 || bounds.Height <= 0 || bounds.Height > 1<<31-1 {
		return fmt.Errorf("ability: invalid display window bounds")
	}
	r := C.OHAbility_WindowDisplayBoundsRequest{window_id: C.int64_t(windowID), display_id: C.int64_t(displayID),
		x: C.int64_t(bounds.X), y: C.int64_t(bounds.Y), width: C.int64_t(bounds.Width), height: C.int64_t(bounds.Height)}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_window_display_bounds(t, &r) })
}

var _ services.DesktopWindows = (*Platform)(nil)

func (p *Platform) WindowStateFor(windowID int, maximized bool) (bool, error) {
	if windowID < 0 || uint64(windowID) > 1<<32-1 {
		return false, fmt.Errorf("ability: invalid window ID")
	}
	m := C.int(0)
	if maximized {
		m = 1
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_window_state(t, C.uint32_t(windowID), m) })
	return r.value != 0, err
}
func (p *Platform) SetCursorImage(img services.CursorImage) error {
	if img.WindowID < 0 || img.Width < 1 || img.Height < 1 || img.Width > 256 || img.Height > 256 || len(img.RGBA) != img.Width*img.Height*4 || img.HotX < 0 || img.HotX >= img.Width || img.HotY < 0 || img.HotY >= img.Height {
		return fmt.Errorf("ability plugin: invalid cursor image")
	}
	bytes := C.CBytes(img.RGBA)
	defer C.free(bytes)
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_plugin_custom_cursor(t, C.uint32_t(img.WindowID), (*C.uchar)(bytes), C.size_t(len(img.RGBA)), C.uint32_t(img.Width), C.uint32_t(img.Height), C.uint32_t(img.HotX), C.uint32_t(img.HotY))
	})
}
func (p *Platform) url(op int, value string) (pluginResult, error) {
	text, err := cstring(value)
	if err != nil {
		return pluginResult{}, err
	}
	defer C.free(unsafe.Pointer(text))
	return invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_url(t, C.int(op), text) })
}
func (p *Platform) OpenURL(value string) error {
	r, e := p.url(0, value)
	if e == nil && r.value == 0 {
		return fmt.Errorf("ability plugin: URL rejected")
	}
	return e
}
func (p *Platform) OpenFile(value string) error {
	r, e := p.url(1, value)
	if e == nil && r.value == 0 {
		return fmt.Errorf("ability plugin: file open rejected")
	}
	return e
}
func (p *Platform) RevealFile(value string) error {
	r, e := p.url(2, value)
	if e == nil && r.value == 0 {
		return fmt.Errorf("ability plugin: reveal rejected")
	}
	return e
}
func (p *Platform) CheckURLScheme(value string) (bool, error) {
	r, e := p.url(3, value)
	return r.value != 0, e
}
func (p *Platform) Displays() ([]services.Display, error) {
	r, e := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_displays(t) })
	if e != nil {
		return nil, e
	}
	for i := range r.displays {
		d := &r.displays[i]
		if d.ID < 0 {
			return nil, fmt.Errorf("ability: negative display ID")
		}
		var position C.OHAbility_DisplayPosition
		if code := C.OHAbility_DisplayPosition_Get(C.uint64_t(d.ID), &position); code != 0 {
			// A sole primary display defines the coordinate origin even where the
			// device lacks extended-display support. Never invent a multi-screen layout.
			if len(r.displays) == 1 && d.Primary {
				continue
			}
			return nil, pluginError(int(code), "display position")
		}
		d.X, d.Y = int(position.x), int(position.y)
	}
	return r.displays, nil
}
func (p *Platform) BundleCodeDir() (string, error) {
	r, e := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_code_dir(t) })
	return r.text, e
}
func (p *Platform) SetColorMode(mode int) error {
	return pluginError(int(C.og_plugin_color_mode(C.int(mode))), "")
}

// cstrings allocates both strings and their pointer array in C memory.
func cstrings(values []string) (C.OHAbility_StringList, func(), error) {
	if len(values) > 4096 {
		return C.OHAbility_StringList{}, func() {}, fmt.Errorf("ability plugin: oversized string list")
	}
	data := C.calloc(C.size_t(max(1, len(values))), C.size_t(unsafe.Sizeof(uintptr(0))))
	if data == nil {
		return C.OHAbility_StringList{}, func() {}, fmt.Errorf("ability plugin: allocation failed")
	}
	pointers := unsafe.Slice((**C.char)(data), len(values))
	clean := func() {
		for _, p := range pointers {
			C.free(unsafe.Pointer(p))
		}
		C.free(data)
	}
	for i, v := range values {
		p, e := cstring(v)
		if e != nil {
			clean()
			return C.OHAbility_StringList{}, func() {}, e
		}
		pointers[i] = p
	}
	return C.OHAbility_StringList{data: (**C.char)(data), length: C.size_t(len(values))}, clean, nil
}
func normalizeFileFilterPattern(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" || pattern == "*.*" {
		if pattern == "*.*" {
			return "*"
		}
		return pattern
	}
	parts := strings.Split(pattern, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "*" || part == "*.*" {
			return "*"
		}
		part = strings.TrimPrefix(part, "*")
		if !strings.HasPrefix(part, ".") {
			part = "." + part
		}
		out = append(out, part)
	}
	return strings.Join(out, ";")
}
func (p *Platform) ChooseFiles(options services.FileDialog) ([]string, error) {
	if options.Kind != "open-file" && options.Kind != "open-folder" && options.Kind != "save-file" && options.Kind != "open-mixed" {
		return nil, fmt.Errorf("ability plugin: invalid file dialog kind")
	}
	kind, e := cstring(options.Kind)
	if e != nil {
		return nil, e
	}
	defer C.free(unsafe.Pointer(kind))
	location, e := cstring(options.DefaultLocation)
	if e != nil {
		return nil, e
	}
	defer C.free(unsafe.Pointer(location))
	suggested, e := cstring(options.SuggestedName)
	if e != nil {
		return nil, e
	}
	defer C.free(unsafe.Pointer(suggested))
	if len(options.Filters) > 256 {
		return nil, fmt.Errorf("ability plugin: too many file filters")
	}
	memory := C.calloc(C.size_t(max(1, len(options.Filters))), C.size_t(unsafe.Sizeof(C.OHAbility_FileDialogFilter{})))
	if memory == nil {
		return nil, fmt.Errorf("ability plugin: allocation failed")
	}
	defer C.free(memory)
	filters := unsafe.Slice((*C.OHAbility_FileDialogFilter)(memory), len(options.Filters))
	for i, v := range options.Filters {
		normalized := normalizeFileFilterPattern(v.Pattern)
		filters[i].has_name = C.bool(v.Name != "")
		filters[i].has_pattern = C.bool(normalized != "")
		name, e := cstring(v.Name)
		if e != nil {
			return nil, e
		}
		defer C.free(unsafe.Pointer(name))
		filters[i].name = name
		pattern, e := cstring(normalized)
		if e != nil {
			return nil, e
		}
		defer C.free(unsafe.Pointer(pattern))
		filters[i].pattern = pattern
	}
	native := C.OHAbility_FileDialogOptions{dialog_type: kind, allow_many: C.bool(options.Multiple), has_default_location: C.bool(options.DefaultLocation != ""), default_location: location, has_suggested_name: C.bool(options.SuggestedName != ""), suggested_name: suggested, filters: C.OHAbility_FileDialogFilterList{data: (*C.OHAbility_FileDialogFilter)(memory), length: C.size_t(len(filters))}, has_parent_window_id: C.bool(options.HasParentWindow && options.ParentWindowID >= 0), parent_window_id: C.int64_t(options.ParentWindowID)}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_files(t, &native) })
	if err != nil {
		return nil, err
	}
	for i, uri := range r.files {
		path, err := nativeFilePath(uri)
		if err != nil {
			return nil, err
		}
		r.files[i] = path
	}
	return r.files, nil
}
func (p *Platform) ShowPrompt(options services.Prompt) (int, error) {
	message, e := cstring(options.Message)
	if e != nil {
		return -1, e
	}
	defer C.free(unsafe.Pointer(message))
	detail, e := cstring(options.Detail)
	if e != nil {
		return -1, e
	}
	defer C.free(unsafe.Pointer(detail))
	buttons, free, e := cstrings(options.Buttons)
	if e != nil {
		return -1, e
	}
	defer free()
	if options.CancelIndex >= len(options.Buttons) {
		return -1, fmt.Errorf("ability plugin: invalid cancel index")
	}
	native := C.OHAbility_WindowPromptRequest{window_id: C.int64_t(options.WindowID), message: message, has_detail: C.bool(options.Detail != ""), detail: detail, buttons: buttons, has_cancel_index: C.bool(options.CancelIndex >= 0), cancel_index: C.uint32_t(max(0, options.CancelIndex))}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_prompt(t, &native) })
	return r.value, err
}
func (p *Platform) ShowNotification(options services.Notification) error {
	if len(options.Actions) > 3 || len(options.Image) > 16<<20 || len(options.SenderAvatar) > 16<<20 {
		return fmt.Errorf("ability: notification limits exceeded")
	}
	a := &cArena{}
	defer a.free()
	memory := a.alloc(len(options.Actions), unsafe.Sizeof(C.OHAbility_NotificationAction{}))
	if a.err != nil {
		return a.err
	}
	actions := unsafe.Slice((*C.OHAbility_NotificationAction)(memory), len(options.Actions))
	for i, item := range options.Actions {
		actions[i] = C.OHAbility_NotificationAction{id: a.str(item.ID), label: a.str(item.Label)}
	}
	native := C.OHAbility_ShowNotificationRequest{
		tag:             a.str(options.Tag),
		title:           a.str(options.Title),
		body:            a.str(options.Body),
		actions:         C.OHAbility_NotificationActionList{data: (*C.OHAbility_NotificationAction)(memory), length: C.size_t(len(actions))},
		has_silent:      C.bool(options.Silent),
		silent:          C.bool(options.Silent),
		has_group:       C.bool(options.Group != ""),
		group:           a.str(options.Group),
		has_sender_name: C.bool(options.SenderName != ""),
		sender_name:     a.str(options.SenderName),
		has_image:       C.bool(len(options.Image) > 0),
		image:           a.bytes(options.Image),
		has_avatar:      C.bool(len(options.SenderAvatar) > 0),
		avatar:          a.bytes(options.SenderAvatar),
		has_slot:        C.bool(options.Social),
		slot:            a.str(map[bool]string{true: "social"}[options.Social]),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_notification(t, &native, nil) })
}
func (p *Platform) ParseNotificationResponse(uri string) (string, bool, error) {
	a := &cArena{}
	defer a.free()
	request := C.OHAbility_NotificationResponseRequest{uri: a.str(uri)}
	if a.err != nil {
		return "", false, a.err
	}
	result, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_notification_response(t, &request) })
	return result.text, result.value != 0, err
}
func (p *Platform) DismissAllNotifications() error {
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_notification_clear(t) })
}
func (p *Platform) DismissNotification(value string) error {
	tag, e := cstring(value)
	if e != nil {
		return e
	}
	defer C.free(unsafe.Pointer(tag))
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_plugin_notification(t, nil, tag) })
}

//export GoAbilityApplicationReady
func GoAbilityApplicationReady() C.int {
	// The N-API main thread only reads atomic host state. Before an application
	// has produced a frame, keep the platform's conservative close default.
	s := current.Load()
	if s != nil && !s.Closed() && s.Stats().Frames > 0 {
		return 1
	}
	return 0
}

func (p *Platform) SetWindowIcon(rgba []byte, width, height int) error {
	if err := validStatusIcon(rgba, width, height); err != nil {
		return err
	}
	data := C.CBytes(rgba)
	defer C.free(data)
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_plugin_window_icon(t, (*C.uchar)(data), C.size_t(len(rgba)), C.uint32_t(width))
	})
}

var _ services.WindowIcon = (*Platform)(nil)

func (p *Platform) CreateSubWindow(cfg services.SubWindowConfig) (int, error) {
	if cfg.HasDisplayID && (cfg.DisplayID < 0 || cfg.DisplayID > 1<<53-1) {
		return 0, fmt.Errorf("ability: invalid display ID")
	}
	name, err := cstring(cfg.Name)
	if err != nil {
		return 0, err
	}
	defer C.free(unsafe.Pointer(name))
	module, err := cstring(cfg.NativeModuleName)
	if err != nil {
		return 0, err
	}
	defer C.free(unsafe.Pointer(module))
	options := C.OGSubWindow{name: name, native_module_name: module,
		width: C.double(cfg.Width), height: C.double(cfg.Height), x: C.double(cfg.X), y: C.double(cfg.Y),
		decorations: C.bool(cfg.Decorations), transparent: C.bool(cfg.Transparent),
		has_background_color: C.bool(cfg.HasBackground), background_color: C.uint32_t(cfg.BackgroundARGB),
		show: C.bool(cfg.Show), focus: C.bool(cfg.Focus), modal: C.bool(cfg.Modal), independent: C.bool(cfg.Independent)}
	var id C.uint32_t
	var message [256]C.char
	if rc := C.og_create_sub_window(options, C.bool(cfg.HasDisplayID), C.uint64_t(cfg.DisplayID), &id, &message[0], C.size_t(len(message))); rc != 0 {
		return 0, pluginError(int(rc), C.GoString(&message[0]))
	}
	if id == 0 {
		return 0, fmt.Errorf("ability: native sub-window returned main window ID")
	}
	return int(id), nil
}

// ConfigureWindow uses the same typed actions as the optional System service.
func (p *Platform) ConfigureWindow(request services.WindowRequest) error {
	return p.WindowOperation(request)
}
func (p *Platform) DestroySubWindow(windowID int) error {
	if windowID <= 0 {
		return fmt.Errorf("ability: invalid sub-window ID")
	}
	return p.ConfigureWindow(services.WindowRequest{WindowID: windowID, Action: services.WindowDestroy})
}
func (p *Platform) SubWindowSurface(windowID int) (host.Surface, bool) {
	if windowID <= 0 || uint64(windowID) > 1<<32-1 || C.og_window_surface_ready(C.uint32_t(windowID)) == 0 {
		return host.Surface{}, false
	}
	var width, height, x, y C.int
	var scale C.double
	if C.og_metrics_for(C.uint32_t(windowID), &width, &height, &x, &y, &scale) != 0 {
		return host.Surface{}, false
	}
	surface := host.Surface{WindowID: windowID, Generation: 1, Width: int(width), Height: int(height), OriginX: float64(x), OriginY: float64(y), Scale: float64(scale)}
	if s := activeSession(); s != nil && s.Platform() == p {
		if known := s.SurfaceFor(windowID); known.Generation > 0 {
			surface.Generation = known.Generation
		}
	}
	return surface, surface.Valid()
}

var _ services.MultiWindow = (*Platform)(nil)

//export GoAbilityPluginPromptChoice
func GoAbilityPluginPromptChoice(token C.uint64_t, status, index C.int, checked C.bool, errorText *C.char) {
	finishPlugin(uint64(token), pluginResult{value: int(index), checked: bool(checked), err: pluginError(int(status), C.GoString(errorText))})
}
func (p *Platform) ShowPromptChoice(options services.Prompt, choice services.PromptChoice) (services.PromptChoiceResult, error) {
	if choice.Label == "" || options.CancelIndex >= len(options.Buttons) || options.WindowID < 0 {
		return services.PromptChoiceResult{}, fmt.Errorf("ability: invalid prompt choice")
	}
	a := new(cArena)
	defer a.free()
	buttons, free, err := cstrings(options.Buttons)
	if err != nil {
		return services.PromptChoiceResult{}, err
	}
	defer free()
	request := C.OHAbility_WindowPromptChoiceRequest{window_id: C.int64_t(options.WindowID), message: a.str(options.Message), has_detail: C.bool(options.Detail != ""), detail: a.str(options.Detail), buttons: buttons, has_cancel_index: C.bool(options.CancelIndex >= 0), cancel_index: C.uint32_t(max(0, options.CancelIndex)), checkbox_label: a.str(choice.Label), checkbox_checked: C.bool(choice.Checked)}
	if a.err != nil {
		return services.PromptChoiceResult{}, a.err
	}
	result, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_prompt_choice(t, &request) })
	return services.PromptChoiceResult{Index: result.value, Checked: result.checked}, err
}

func (*Platform) PreferredLanguages() ([]string, error) {
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_plugin_languages(t) })
	return r.files, err
}
