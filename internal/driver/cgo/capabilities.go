//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "services.h"
#include "bridge.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"

	audiostream "github.com/harmony-contrib/openharmony-ability-go/internal/driver/audio"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func (*Platform) SetSecret(service, account string, data []byte) error {
	a := new(cArena)
	defer a.free()
	s, k, b := a.str(service), a.str(account), a.bytes(data)
	if a.err != nil {
		return a.err
	}
	return pluginError(int(C.OHAbility_SecretSet(s, k, b.data, b.length)), "set secret")
}
func (*Platform) Secret(service, account string) ([]byte, error) {
	a := new(cArena)
	defer a.free()
	s, k := a.str(service), a.str(account)
	if a.err != nil {
		return nil, a.err
	}
	var data *C.uint8_t
	var size C.size_t
	code := C.OHAbility_SecretGet(s, k, &data, &size)
	defer C.free(unsafe.Pointer(data))
	if code == C.OH_ABILITY_ERROR_NOT_FOUND {
		return nil, services.ErrSecretNotFound
	}
	if err := pluginError(int(code), "get secret"); err != nil {
		return nil, err
	}
	if size > 1024 || (size > 0 && data == nil) {
		return nil, fmt.Errorf("ability: invalid secret buffer")
	}
	return C.GoBytes(unsafe.Pointer(data), C.int(size)), nil
}
func (*Platform) DeleteSecret(service, account string) error {
	a := new(cArena)
	defer a.free()
	s, k := a.str(service), a.str(account)
	if a.err != nil {
		return a.err
	}
	code := C.OHAbility_SecretDelete(s, k)
	if code == C.OH_ABILITY_ERROR_NOT_FOUND {
		return nil
	}
	return pluginError(int(code), "delete secret")
}

func (*Platform) OpenAudioStream(sampleRate, channels int) (services.AudioStream, error) {
	if sampleRate < 8000 || sampleRate > 192000 || channels < 1 || channels > 2 {
		return nil, fmt.Errorf("ability: invalid audio format")
	}
	var native *C.OHAbility_AudioStream
	if err := pluginError(int(C.OHAbility_AudioStreamOpen(C.int32_t(sampleRate), C.int32_t(channels), &native)), "open audio"); err != nil {
		return nil, err
	}
	return audiostream.New(channels, sampleRate, func(samples []float32) error {
		code := C.OHAbility_AudioStreamWrite(native, (*C.float)(unsafe.Pointer(&samples[0])), C.size_t(len(samples)/channels))
		if code == C.OH_ABILITY_ERROR_QUEUE_FULL {
			return host.ErrQueueFull
		}
		return pluginError(int(code), "write audio")
	}, func() error { C.OHAbility_AudioStreamClose(native); return nil }), nil
}
func (*Platform) PlaySystemSound(kind int) error {
	if kind < 0 || kind > 2 {
		return fmt.Errorf("ability: invalid system sound")
	}
	return pluginError(int(C.OHAbility_AudioPlaySystemSound(C.int32_t(kind))), "system sound")
}

func (*Platform) SetDropEnabled(enabled bool) error {
	value := C.int(0)
	if enabled {
		value = 1
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_drag(t, 0, value, nil) })
}
func (*Platform) SetDropOperation(operation int) error {
	if operation != 0 && operation != 1 {
		return fmt.Errorf("ability: invalid drop operation")
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_drag(t, 1, C.int(operation), nil) })
}
func (*Platform) StartDrag(data services.DragData) error {
	if data.PreviewWidth < 0 || data.PreviewWidth > 8192 || data.PreviewHeight < 0 || data.PreviewHeight > 8192 ||
		len(data.PreviewRGBA) != data.PreviewWidth*data.PreviewHeight*4 {
		return fmt.Errorf("ability: invalid drag preview")
	}
	for _, uri := range data.URIs {
		if strings.ContainsAny(uri, "\r\n") {
			return fmt.Errorf("ability: invalid drag URI")
		}
	}
	a := new(cArena)
	defer a.free()
	preview := a.bytes(data.PreviewRGBA)
	r := C.OHAbility_DragData{text: a.str(data.Text), uris_newline: a.str(strings.Join(data.URIs, "\n")),
		pointer_id: C.int32_t(data.PointerID), preview_rgba: preview.data,
		preview_width: C.uint32_t(data.PreviewWidth), preview_height: C.uint32_t(data.PreviewHeight),
		preview_touch_x: C.float(data.PreviewHotX), preview_touch_y: C.float(data.PreviewHotY)}
	if a.err != nil {
		return a.err
	}
	if len(data.Entries) > C.OH_ABILITY_DRAG_MAX_ENTRIES {
		return fmt.Errorf("ability: too many drag entries")
	}
	memory := a.alloc(len(data.Entries), unsafe.Sizeof(C.OHAbility_DragEntry{}))
	if a.err != nil {
		return a.err
	}
	entries := unsafe.Slice((*C.OHAbility_DragEntry)(memory), len(data.Entries))
	total := 0
	for i, entry := range data.Entries {
		total += len(entry.Data)
		if total > 16<<20 {
			return fmt.Errorf("ability: drag entries exceed 16 MiB")
		}
		bytes := a.bytes(entry.Data)
		entries[i] = C.OHAbility_DragEntry{_type: a.str(services.NativeDragFormat(entry.Type)), data: bytes.data, length: bytes.length, item: C.uint32_t(entry.Item)}
	}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int {
		return C.og_drag_entries(t, C.uint32_t(data.WindowID), &r, (*C.OHAbility_DragEntry)(memory), C.size_t(len(entries)))
	})
}

func (*Platform) UpdateAccessibilityTree(windowID int, nodes []services.AccessibilityNode) error {
	if windowID < 0 {
		return nil
	}
	if len(nodes) > 4096 {
		return fmt.Errorf("ability: accessibility tree too large")
	}
	if len(nodes) == 0 {
		return pluginError(int(C.OHAbility_UpdateAccessibilityTree(C.uint32_t(windowID), nil, 0)), "clear accessibility tree")
	}
	a := new(cArena)
	defer a.free()
	mem := a.alloc(len(nodes), unsafe.Sizeof(C.OHAbility_AccessibilityNode{}))
	if a.err != nil {
		return a.err
	}
	out := unsafe.Slice((*C.OHAbility_AccessibilityNode)(mem), len(nodes))
	var width, height C.int
	var scale, ox, oy C.double
	if windowID > 0 {
		var x, y C.int
		C.og_metrics_for(C.uint32_t(windowID), &width, &height, &x, &y, &scale)
		ox, oy = C.double(x), C.double(y)
	} else {
		C.og_metrics(&width, &height, &scale)
		C.og_surface_origin(&ox, &oy)
	}
	if scale <= 0 {
		scale = 1
	}
	for i, n := range nodes {
		children := a.alloc(len(n.ChildIDs), unsafe.Sizeof(C.int64_t(0)))
		if a.err != nil {
			return a.err
		}
		for j, id := range n.ChildIDs {
			unsafe.Slice((*C.int64_t)(children), len(n.ChildIDs))[j] = C.int64_t(id)
		}
		out[i] = C.OHAbility_AccessibilityNode{id: C.int64_t(n.ID), parent_id: C.int64_t(n.ParentID), child_ids: (*C.int64_t)(children), child_count: C.size_t(len(n.ChildIDs)),
			role: a.str(n.Role), label: a.str(n.Label), value: a.str(n.Value), description: a.str(n.Description),
			x: C.float(C.double(n.X)*scale + ox), y: C.float(C.double(n.Y)*scale + oy), width: C.float(C.double(n.Width) * scale), height: C.float(C.double(n.Height) * scale),
			focused: C.bool(n.Focused), focusable: C.bool(n.Focusable), disabled: C.bool(n.Disabled), checked: C.bool(n.Checked), has_checked: C.bool(n.HasChecked), selected: C.bool(n.Selected),
			password: C.bool(n.Password), editable: C.bool(n.Editable), scrollable: C.bool(n.Scrollable), actions: C.uint32_t(n.Actions)}
	}
	if a.err != nil {
		return a.err
	}
	return pluginError(int(C.OHAbility_UpdateAccessibilityTree(C.uint32_t(windowID), (*C.OHAbility_AccessibilityNode)(mem), C.size_t(len(nodes)))), "update accessibility tree")
}
func (*Platform) AnnounceAccessibility(text string, assertive bool) error {
	a := new(cArena)
	defer a.free()
	r := C.OHAbility_AccessibilityLiveAnnouncement{text: a.str(text), assertive: C.bool(assertive)}
	if a.err != nil {
		return a.err
	}
	return acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_AnnounceLive(t, &r) })
}

//export GoAbilityPermissionResult
func GoAbilityPermissionResult(token C.uint64_t, status C.int, codes *C.int32_t, count C.size_t, errorText *C.char) {
	r := pluginResult{err: pluginError(int(status), C.GoString(errorText))}
	if count > 4096 || (count > 0 && codes == nil) {
		r.err = fmt.Errorf("ability: invalid permission result")
	} else {
		for _, code := range unsafe.Slice(codes, int(count)) {
			r.codes = append(r.codes, int32(code))
		}
	}
	finishPlugin(uint64(token), r)
}
func (*Platform) RequestPermissions(permissions []string) ([]int32, error) {
	if len(permissions) == 0 {
		return []int32{}, nil
	}
	if len(permissions) > 4096 {
		return nil, fmt.Errorf("ability: too many permissions")
	}
	a := new(cArena)
	defer a.free()
	mem := a.alloc(len(permissions), unsafe.Sizeof(uintptr(0)))
	if a.err != nil {
		return nil, a.err
	}
	for i, permission := range permissions {
		unsafe.Slice((**C.char)(mem), len(permissions))[i] = a.str(permission)
	}
	if a.err != nil {
		return nil, a.err
	}
	r := C.OHAbility_PermissionRequestPayload{permissions: C.OHAbility_StringList{data: (**C.char)(mem), length: C.size_t(len(permissions))}}
	result, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Permission_Request(t, &r) })
	if err == nil && len(result.codes) != len(permissions) {
		err = fmt.Errorf("ability: incomplete permission result")
	}
	return result.codes, err
}
func (*Platform) RestartProcess() error {
	r := C.OHAbility_RestartRequest{}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Process_Restart(t, &r) })
	if err == nil && out.value != 0 {
		return fmt.Errorf("ability: restart failed: %d", out.value)
	}
	return err
}

var (
	_ services.Secrets           = (*Platform)(nil)
	_ services.Audio             = (*Platform)(nil)
	_ services.Drag              = (*Platform)(nil)
	_ services.AccessibilityTree = (*Platform)(nil)
	_ services.Permission        = (*Platform)(nil)
	_ services.Process           = (*Platform)(nil)
)
