//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "bridge.h"
#include "extras.h"
*/
import "C"

import (
	"encoding/base64"
	"fmt"
	"sync"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type extraResult struct {
	bounds services.Bounds
	locale services.LocaleRegionInfo
	pkg    services.PackageMetadata
	net    services.NetworkStatusInfo
	power  services.PowerStatusInfo
	err    error
}

var extraCalls = struct {
	sync.Mutex
	pending map[uint64]chan extraResult
}{pending: map[uint64]chan extraResult{}}

func finishExtra(token uint64, r extraResult) {
	extraCalls.Lock()
	ch := extraCalls.pending[token]
	delete(extraCalls.pending, token)
	extraCalls.Unlock()
	if ch != nil {
		ch <- r
	}
}

func invokeExtra(start func(C.uint64_t) C.int) (extraResult, error) {
	inPluginCall.Add(1)
	C.og_plugin_call_enter()
	defer func() {
		C.og_plugin_call_leave()
		inPluginCall.Add(-1)
	}()
	token := pluginCalls.next.Add(1)
	ch := make(chan extraResult, 1)
	extraCalls.Lock()
	extraCalls.pending[token] = ch
	extraCalls.Unlock()
	if code := start(C.uint64_t(token)); code != 0 {
		extraCalls.Lock()
		delete(extraCalls.pending, token)
		extraCalls.Unlock()
		return extraResult{}, pluginError(int(code), "")
	}
	res := <-ch
	return res, res.err
}

//export GoAbilityPluginTitleButtonRect
func GoAbilityPluginTitleButtonRect(token C.uint64_t, status C.int, right, top, width, height C.int32_t, errText *C.char) {
	finishExtra(uint64(token), extraResult{
		bounds: services.Bounds{X: int(right), Y: int(top), Width: int(width), Height: int(height)},
		err:    pluginError(int(status), C.GoString(errText)),
	})
}

//export GoAbilityPluginLocaleRegion
func GoAbilityPluginLocaleRegion(token C.uint64_t, status C.int, locale, preferred *C.char, firstWeekday, hourCycle C.int32_t, errText *C.char) {
	finishExtra(uint64(token), extraResult{
		locale: services.LocaleRegionInfo{
			Locale:            C.GoString(locale),
			PreferredLanguage: C.GoString(preferred),
			FirstWeekday:      int(firstWeekday),
			HourCycle:         int(hourCycle),
		},
		err: pluginError(int(status), C.GoString(errText)),
	})
}

//export GoAbilityPluginPackageInfo
func GoAbilityPluginPackageInfo(token C.uint64_t, status C.int, identifier, name, version, errText *C.char) {
	finishExtra(uint64(token), extraResult{
		pkg: services.PackageMetadata{
			Identifier: C.GoString(identifier),
			Name:       C.GoString(name),
			Version:    C.GoString(version),
		},
		err: pluginError(int(status), C.GoString(errText)),
	})
}

//export GoAbilityPluginNetworkStatus
func GoAbilityPluginNetworkStatus(token C.uint64_t, status C.int, online, metered C.bool, errText *C.char) {
	finishExtra(uint64(token), extraResult{
		net: services.NetworkStatusInfo{Online: bool(online), Metered: bool(metered)},
		err: pluginError(int(status), C.GoString(errText)),
	})
}

//export GoAbilityPluginPowerStatus
func GoAbilityPluginPowerStatus(token C.uint64_t, status C.int, onBattery, hasBattery C.bool, errText *C.char) {
	finishExtra(uint64(token), extraResult{
		power: services.PowerStatusInfo{OnBattery: bool(onBattery), HasBattery: bool(hasBattery)},
		err:   pluginError(int(status), C.GoString(errText)),
	})
}

//export GoAbilitySystemStateChanged
func GoAbilitySystemStateChanged(kind *C.char) {
	value := C.GoString(kind)
	if value == "" {
		return
	}
	if s := activeSession(); s != nil {
		_ = s.Post(func() {
			if p, ok := s.Platform().(*Platform); ok {
				p.sysMu.RLock()
				cb := p.sysCallbacks.StateChanged
				p.sysMu.RUnlock()
				if cb != nil {
					cb(value)
				}
			}
		})
	}
}

//export GoAbilityMediaCommand
func GoAbilityMediaCommand(command *C.char, positionMS C.int64_t) {
	cmd := C.GoString(command)
	pos := int64(positionMS)
	if cmd == "" {
		return
	}
	if s := activeSession(); s != nil {
		_ = s.Post(func() {
			if p, ok := s.Platform().(*Platform); ok {
				p.sysMu.RLock()
				cb := p.sysCallbacks.MediaCommand
				p.sysMu.RUnlock()
				if cb != nil {
					cb(cmd, pos)
				}
			}
		})
	}
}

func (*Platform) TrashItem(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("ability: trash path must not be empty")
	}
	a := new(cArena)
	defer a.free()
	p := a.str(path)
	if a.err != nil {
		return "", a.err
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_files_trash_item(t, p) })
	return r.text, err
}

func (*Platform) FileIcon(path, extension string, sizePx int) ([]byte, error) {
	if sizePx <= 0 {
		sizePx = 48
	}
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_FileIconRequest{
		has_path:      C.bool(path != ""),
		path:          a.str(path),
		has_extension: C.bool(extension != ""),
		extension:     a.str(extension),
		size_px:       C.int32_t(sizePx),
	}
	if a.err != nil {
		return nil, a.err
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_files_file_icon(t, &req) })
	if err != nil {
		return nil, err
	}
	if r.text == "" {
		return nil, fmt.Errorf("ability: empty file icon")
	}
	return base64.StdEncoding.DecodeString(r.text)
}

func (*Platform) SetWindowPrivacyMode(windowID int, enabled bool) error {
	if windowID < 0 {
		return fmt.Errorf("ability: invalid window ID")
	}
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_window_set_privacy_mode(t, C.int64_t(windowID), C.bool(enabled))
	})
}

func (*Platform) SetWindowShadow(windowID int, enabled bool, radius float64) error {
	if windowID < 0 {
		return fmt.Errorf("ability: invalid window ID")
	}
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_window_set_shadow_radius(t, C.int64_t(windowID), C.bool(enabled), C.double(radius))
	})
}

func (*Platform) WindowTitleButtonRect(windowID int) (services.Bounds, error) {
	if windowID < 0 {
		return services.Bounds{}, fmt.Errorf("ability: invalid window ID")
	}
	r, err := invokeExtra(func(t C.uint64_t) C.int {
		return C.og_window_get_title_button_rect(t, C.int64_t(windowID))
	})
	return r.bounds, err
}

func (*Platform) SetWindowInputRegion(windowID int, rects []services.Bounds, reset bool) error {
	if windowID < 0 || len(rects) > 256 {
		return fmt.Errorf("ability: invalid input region")
	}
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_WindowInputRegionRequest{
		window_id: C.int64_t(windowID),
		reset:     C.bool(reset),
	}
	if len(rects) > 0 {
		mem := a.alloc(len(rects), unsafe.Sizeof(C.OHAbility_RawRect{}))
		if mem != nil {
			slice := unsafe.Slice((*C.OHAbility_RawRect)(mem), len(rects))
			for i, r := range rects {
				slice[i] = C.OHAbility_RawRect{
					left:   C.int32_t(r.X),
					top:    C.int32_t(r.Y),
					width:  C.int32_t(r.Width),
					height: C.int32_t(r.Height),
				}
			}
			req.rects = C.OHAbility_RawRectList{data: (*C.OHAbility_RawRect)(mem), length: C.size_t(len(rects))}
		}
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_window_set_input_region(t, &req) })
}

func (*Platform) SetWindowBlur(windowID int, radius float64) error {
	if windowID < 0 || radius < 0 {
		return fmt.Errorf("ability: invalid window blur")
	}
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_window_set_blur(t, C.int64_t(windowID), C.double(radius))
	})
}

func (*Platform) LocaleRegion() (services.LocaleRegionInfo, error) {
	r, err := invokeExtra(func(t C.uint64_t) C.int { return C.og_system_get_locale_region(t) })
	return r.locale, err
}

func (*Platform) SetAppPreferredLanguage(tag string) (bool, error) {
	a := new(cArena)
	defer a.free()
	v := a.str(tag)
	if a.err != nil {
		return false, a.err
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_system_set_app_preferred_language(t, v) })
	return r.value != 0, err
}

func (*Platform) PackageInfo() (services.PackageMetadata, error) {
	r, err := invokeExtra(func(t C.uint64_t) C.int { return C.og_system_get_package_info(t) })
	return r.pkg, err
}

func (*Platform) NetworkStatus() (services.NetworkStatusInfo, error) {
	r, err := invokeExtra(func(t C.uint64_t) C.int { return C.og_system_get_network_status(t) })
	return r.net, err
}

func (*Platform) PowerStatus() (services.PowerStatusInfo, error) {
	r, err := invokeExtra(func(t C.uint64_t) C.int { return C.og_system_get_power_status(t) })
	return r.power, err
}

var suspendDelays = struct {
	sync.Mutex
	next int
	ids  map[int]string
}{ids: map[int]string{}}

func (*Platform) RequestSuspendDelay(reason string) (int, error) {
	a := new(cArena)
	defer a.free()
	v := a.str(reason)
	if a.err != nil {
		return 0, a.err
	}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_system_request_suspend_delay(t, v) })
	if err != nil {
		return 0, err
	}
	if r.text == "" {
		return 0, fmt.Errorf("ability: empty suspend delay id")
	}
	suspendDelays.Lock()
	suspendDelays.next++
	id := suspendDelays.next
	suspendDelays.ids[id] = r.text
	suspendDelays.Unlock()
	return id, nil
}

func (*Platform) CancelSuspendDelay(id int) error {
	suspendDelays.Lock()
	nativeID, ok := suspendDelays.ids[id]
	if ok {
		delete(suspendDelays.ids, id)
	}
	suspendDelays.Unlock()
	if !ok {
		return fmt.Errorf("ability: unknown suspend delay id %d", id)
	}
	a := new(cArena)
	defer a.free()
	v := a.str(nativeID)
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_system_cancel_suspend_delay(t, v) })
}

func (*Platform) SetNowPlaying(spec services.NowPlayingSpec) error {
	a := new(cArena)
	defer a.free()
	req := C.OHAbility_SetNowPlayingRequest{
		active:      C.bool(spec.Active),
		title:       a.str(spec.Title),
		artist:      a.str(spec.Artist),
		album:       a.str(spec.Album),
		has_artwork: C.bool(len(spec.Artwork) > 0),
		artwork:     a.bytes(spec.Artwork),
		state:       a.str(spec.State),
		duration_ms: C.int64_t(spec.DurationMS),
		position_ms: C.int64_t(spec.PositionMS),
		rate:        C.double(spec.Rate),
		commands:    C.uint32_t(spec.Commands),
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_system_set_now_playing(t, &req) })
}

func (p *Platform) WatchSystemEvents(callbacks services.SystemEventCallbacks) {
	p.sysMu.Lock()
	p.sysCallbacks = callbacks
	p.sysMu.Unlock()
}

var (
	_ services.FileManager    = (*Platform)(nil)
	_ services.WindowControls = (*Platform)(nil)
	_ services.SystemDetails  = (*Platform)(nil)
)
