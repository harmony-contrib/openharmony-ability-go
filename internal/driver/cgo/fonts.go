//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include <native_drawing/drawing_font_mgr.h>
#include "shaping.h"
*/
import "C"
import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"golang.org/x/image/font/sfnt"
	"math"
	"sort"
	"strings"
	"sync"
	"unsafe"
)

var registeredFamilies = struct {
	sync.Mutex
	values map[string]typography.Family
}{values: map[string]typography.Family{}}

func (p *Platform) RegisterFont(data []byte, family string) (typography.Family, error) {
	if len(data) == 0 || len(data) > 32<<20 {
		return typography.Family{}, fmt.Errorf("ability: invalid font data")
	}
	parsed, err := typography.ParseFont(data)
	if err != nil {
		return typography.Family{}, err
	}
	if family == "" {
		family, err = parsed.Name(nil, sfnt.NameIDFamily)
		if err != nil {
			return typography.Family{}, err
		}
	}
	if family == "" || strings.ContainsRune(family, 0) {
		return typography.Family{}, fmt.Errorf("ability: invalid font family")
	}
	name := C.CString(family)
	defer C.free(unsafe.Pointer(name))
	code := C.og_font_register((*C.uchar)(unsafe.Pointer(&data[0])), C.size_t(len(data)), name)
	if code != 0 {
		return typography.Family{}, fmt.Errorf("ability: register font: %d", int(code))
	}
	f := typography.Family{Name: family, Registered: true}
	a, e1 := p.Measure("i", typography.Style{Family: family, Size: 16, Weight: 400})
	b, e2 := p.Measure("M", typography.Style{Family: family, Size: 16, Weight: 400})
	f.Monospaced = e1 == nil && e2 == nil && math.Abs(a.Width-b.Width) < .01
	registeredFamilies.Lock()
	registeredFamilies.values[family] = f
	registeredFamilies.Unlock()
	return f, nil
}
func (p *Platform) FontFamilies() ([]typography.Family, error) {
	mgr := C.OH_Drawing_FontMgrCreate()
	if mgr == nil {
		return nil, fmt.Errorf("ability: font manager unavailable")
	}
	defer C.OH_Drawing_FontMgrDestroy(mgr)
	values := map[string]typography.Family{}
	count := int(C.OH_Drawing_FontMgrGetFamilyCount(mgr))
	if count < 0 || count > 16384 {
		return nil, fmt.Errorf("ability: invalid native font count")
	}
	for i := 0; i < count; i++ {
		name := C.OH_Drawing_FontMgrGetFamilyName(mgr, C.int(i))
		if name == nil {
			continue
		}
		value := C.GoString(name)
		C.OH_Drawing_FontMgrDestroyFamilyName(name)
		a, e1 := p.Measure("i", typography.Style{Family: value, Size: 16, Weight: 400})
		b, e2 := p.Measure("M", typography.Style{Family: value, Size: 16, Weight: 400})
		values[value] = typography.Family{Name: value, Monospaced: e1 == nil && e2 == nil && math.Abs(a.Width-b.Width) < .01}
	}
	registeredFamilies.Lock()
	for n, f := range registeredFamilies.values {
		values[n] = f
	}
	registeredFamilies.Unlock()
	out := make([]typography.Family, 0, len(values))
	for _, f := range values {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}
