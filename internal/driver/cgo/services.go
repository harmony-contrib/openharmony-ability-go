//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "services.h"
*/
import "C"

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type serviceState struct {
	videoMu                              sync.Mutex
	videos                               map[*nativeVideo]bool
	videosClosed                         bool
	cameraMu                             sync.Mutex
	cameras                              map[*nativeCamera]bool
	camerasClosed                        bool
	reduceMotion                         bool
	initialURL, latestURL                string
	pendingURLs                          []string
	onOpenURL                            func(string)
	onMenuClick, onMenuOpen, onMenuClose func(string)
	onStatusIcon                         func(string)
	onStatusMenu                         func(string, string)
	onShortcut                           func(string)
	statusID                             string
	shortcuts                            map[string]uint32
	webMu                                sync.RWMutex
	webviews                             map[string]float64
	webCallbacks                         map[string]services.WebViewCallbacks
	protocols                            map[string]services.WebViewProtocolHandler
	sysMu                                sync.RWMutex
	sysCallbacks                         services.SystemEventCallbacks
	accessStateMu                        sync.RWMutex
	accessState                          services.AccessibilityState
	accessStateKnown                     bool
	navMu                                sync.RWMutex
	navCallbacks                         services.NavigationCallbacks
}

var initialLink struct {
	sync.Once
	url string
}

// Observations belong to the native module and survive switching Go examples.
// They may arrive before an application's Session has been activated.
var observedReduceMotion atomic.Bool

func (p *Platform) initServices() {
	p.reduceMotion = observedReduceMotion.Load()
	initialLink.Do(func() {
		uri := C.OHAbility_DeepLink_TakeInitialUri()
		defer C.free(unsafe.Pointer(uri))
		initialLink.url = C.GoString(uri)
	})
	p.initialURL = initialLink.url
	p.shortcuts = make(map[string]uint32)
	p.webviews = make(map[string]float64)
	p.webCallbacks = make(map[string]services.WebViewCallbacks)
	p.protocols = make(map[string]services.WebViewProtocolHandler)
}
func (p *Platform) startServices(s *host.Session) {
	report(s.Post(func() {
		if value := observedReduceMotion.Load(); p.reduceMotion != value {
			p.reduceMotion = value
			config := p.Configuration()
			report(s.Dispatch(host.Event{Kind: host.ConfigurationChanged, Dark: config.Dark, Configuration: config}))
		}
		if p.initialURL != "" {
			p.deliverURL(p.initialURL, false)
		}
		p.drainOpenURL(false)
		request := C.OHAbility_AccessibilitySubscribeRequest{}
		// Subscription is optional; failure is visible in diagnostics.
		report(acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_SubscribeStateChange(t, &request) }))
		a := new(cArena)
		defer a.free()
		motion := C.OHAbility_AccessibilityMotionRequest{id: a.str("default")}
		if a.err != nil {
			report(a.err)
			return
		}
		report(acceptedPlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_ObserveReduceMotion(t, &motion) }))
		_, _ = p.refreshAccessibilityState()
	}))
}
func (p *Platform) invalidateAccessibilityState() {
	p.accessStateMu.Lock()
	p.accessStateKnown = false
	p.accessStateMu.Unlock()
}
func (p *Platform) cachedAccessibilityState() (services.AccessibilityState, bool) {
	p.accessStateMu.RLock()
	state, ok := p.accessState, p.accessStateKnown
	p.accessStateMu.RUnlock()
	if ok {
		state.ReduceMotion = observedReduceMotion.Load()
		return state, true
	}
	return services.AccessibilityState{}, false
}
func (p *Platform) refreshAccessibilityState() (services.AccessibilityState, error) {
	a, err := p.AccessibilityState()
	if err == nil {
		p.accessStateMu.Lock()
		p.accessState = a
		p.accessStateKnown = true
		p.accessStateMu.Unlock()
	}
	return a, err
}
func (p *Platform) SetAutostart(enabled bool) error {
	return acceptedPlugin(func(t C.uint64_t) C.int {
		if enabled {
			r := C.OHAbility_AutostartEnableRequest{}
			return C.og_Autostart_Enable(t, &r)
		}
		r := C.OHAbility_AutostartDisableRequest{}
		return C.og_Autostart_Disable(t, &r)
	})
}
func (p *Platform) AutostartEnabled() (bool, error) {
	r := C.OHAbility_AutostartIsEnabledRequest{}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Autostart_IsEnabled(t, &r) })
	return out.value != 0, err
}
func (p *Platform) AccessibilityState() (services.AccessibilityState, error) {
	out := services.AccessibilityState{FontScale: 1, ReduceMotion: observedReduceMotion.Load()}
	font := C.OHAbility_AccessibilityGetFontScaleRequest{}
	r, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_GetFontScale(t, &font) })
	if err != nil {
		return out, err
	}
	if r.number <= 0 || math.IsNaN(r.number) || math.IsInf(r.number, 0) {
		return out, fmt.Errorf("ability: invalid accessibility font scale")
	}
	out.FontScale = r.number
	open := C.OHAbility_AccessibilityIsOpenRequest{}
	r, err = invokePlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_IsOpenAccessibility(t, &open) })
	if err != nil {
		return out, err
	}
	out.Enabled = r.value != 0
	touch := C.OHAbility_AccessibilityIsTouchExploreRequest{}
	r, err = invokePlugin(func(t C.uint64_t) C.int { return C.og_Accessibility_IsTouchExploreEnabled(t, &touch) })
	out.TouchExploreEnabled = r.value != 0
	return out, err
}
func (p *Platform) InitialURL() (string, error) { return p.initialURL, nil }
func (p *Platform) LatestURL() (string, error) {
	r := C.OHAbility_DeepLinkGetUriRequest{}
	out, err := invokePlugin(func(t C.uint64_t) C.int { return C.og_DeepLink_GetLatestUri(t, &r) })
	return out.text, err
}
func (p *Platform) WatchOpenURL(fn func(string)) {
	p.onOpenURL = fn
	if fn != nil {
		pending := p.pendingURLs
		p.pendingURLs = nil
		for _, uri := range pending {
			if p.onOpenURL != nil {
				p.onOpenURL(uri)
			} else {
				p.pendingURLs = append(p.pendingURLs, uri)
			}
		}
	}
}
func (p *Platform) deliverURL(uri string, force bool) {
	if uri == "" || (!force && uri == p.latestURL) {
		return
	}
	p.latestURL = uri
	if p.onOpenURL != nil {
		p.onOpenURL(uri)
	} else {
		p.pendingURLs = append(p.pendingURLs, uri)
	}
}
func (p *Platform) drainOpenURL(force bool) {
	uri, err := p.LatestURL()
	if err != nil {
		report(err)
		return
	}
	p.deliverURL(uri, force)
}

//export GoAbilityOpenURL
func GoAbilityOpenURL(uri *C.char) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Called on the application executor; copy even if the watcher posts work.
	value := C.GoString(uri)
	if s := activeSession(); s != nil {
		p := s.Platform().(*Platform)
		if value != "" {
			p.deliverURL(value, true)
		} else {
			p.drainOpenURL(true)
		}
	}
}
func (p *Platform) WatchMenu(click, open func(string))  { p.onMenuClick, p.onMenuOpen = click, open }
func (p *Platform) WatchMenuClose(closeFn func(string)) { p.onMenuClose = closeFn }
func (p *Platform) WatchStatusItems(icon func(string), menu func(string, string)) {
	p.onStatusIcon, p.onStatusMenu = icon, menu
}
func (p *Platform) WatchShortcuts(fn func(string)) { p.onShortcut = fn }
func (p *Platform) WatchWebView(id string, callbacks services.WebViewCallbacks) {
	p.webMu.Lock()
	p.webCallbacks[id] = callbacks
	p.webMu.Unlock()
}

//export GoAbilityPluginNumber
func GoAbilityPluginNumber(token C.uint64_t, status C.int, number C.double, errorText *C.char) {
	finishPlugin(uint64(token), pluginResult{number: float64(number), err: pluginError(int(status), C.GoString(errorText))})
}

//export GoAbilityServiceEvent
func GoAbilityServiceEvent(kind C.int, a, b, c *C.char, value C.int) C.int {
	// No borrowed C strings or N-API values survive this callback.
	x, y, z, n := C.GoString(a), C.GoString(b), C.GoString(c), int(value)
	motion := int(kind) == 7 && x == "default"
	if motion {
		observedReduceMotion.Store(n != 0)
	}
	s := activeSession()
	if s == nil {
		if motion {
			return 1
		}
		return 0
	}
	if err := s.Post(func() {
		p := s.Platform().(*Platform)
		switch int(kind) {
		case 1:
			p.invalidateAccessibilityState()
			config := p.Configuration()
			config.AccessibilityEnabled = n != 0
			p.accessStateMu.Lock()
			if p.accessStateKnown {
				p.accessState.Enabled = n != 0
			}
			p.accessStateMu.Unlock()
			report(s.Dispatch(host.Event{Kind: host.ConfigurationChanged, Dark: config.Dark, Configuration: config}))
		case 7:
			if x != "default" || p.reduceMotion == (n != 0) {
				return
			}
			p.reduceMotion = n != 0
			config := p.Configuration()
			report(s.Dispatch(host.Event{Kind: host.ConfigurationChanged, Dark: config.Dark, Configuration: config}))
		case 2:
			if p.onMenuClick != nil {
				p.onMenuClick(x)
			}
		case 3:
			if p.onMenuOpen != nil {
				p.onMenuOpen(x)
			}
		case 8:
			if p.onMenuClose != nil {
				p.onMenuClose(x)
			}
		case 4:
			if p.statusID != "" && p.onStatusIcon != nil {
				p.onStatusIcon(p.statusID)
			}
		case 5:
			if p.statusID != "" && p.onStatusMenu != nil {
				p.onStatusMenu(p.statusID, x)
			}
		case 6:
			if p.onShortcut != nil && x == "Pressed" {
				for shortcut, id := range p.shortcuts {
					if id == uint32(n) {
						p.onShortcut(shortcut)
						break
					}
				}
			}
		default:
			p.webMu.RLock()
			cb := p.webCallbacks[x]
			p.webMu.RUnlock()
			switch int(kind) {
			case 10:
				if cb.PageBegin != nil {
					cb.PageBegin(y)
				}
			case 11:
				if cb.PageEnd != nil {
					cb.PageEnd(y)
				}
			case 12:
				if cb.TitleChange != nil {
					cb.TitleChange(y)
				}
			case 13:
				if cb.Navigation != nil {
					cb.Navigation(y)
				}
			case 14:
				if cb.NewWindow != nil {
					cb.NewWindow(y)
				}
			case 15:
				if cb.DownloadStart != nil {
					cb.DownloadStart(y)
				}
			case 16:
				if cb.DownloadEnd != nil {
					cb.DownloadEnd(y, z, n != 0)
				}
			case 17:
				if cb.PrintState != nil {
					cb.PrintState(y, z)
				}
			case 18:
				if cb.AudioState != nil {
					cb.AudioState(n != 0)
				}
			case 19:
				if cb.WindowExit != nil {
					cb.WindowExit()
				}
			case 20:
				if cb.RenderExited != nil {
					cb.RenderExited(y, n)
				}
			}
		}
	}); err != nil {
		report(err)
		return 0
	}
	return 1
}

// cArena owns all request pointers until the C facade has copied the request.
// No Go pointer is installed in C or retained as callback userdata.
type cArena struct {
	allocations []unsafe.Pointer
	err         error
}

func (a *cArena) alloc(count int, size uintptr) unsafe.Pointer {
	if a.err != nil {
		return nil
	}
	p := C.calloc(C.size_t(max(count, 1)), C.size_t(size))
	if p == nil {
		a.err = fmt.Errorf("ability plugin: allocation failed")
		return nil
	}
	a.allocations = append(a.allocations, p)
	return p
}
func (a *cArena) str(s string) *C.char {
	if a.err != nil {
		return nil
	}
	p, err := cstring(s)
	if err != nil {
		a.err = err
		return nil
	}
	a.allocations = append(a.allocations, unsafe.Pointer(p))
	return p
}
func (a *cArena) bytes(b []byte) C.OHAbility_ByteList {
	if len(b) == 0 {
		return C.OHAbility_ByteList{}
	}
	p := a.alloc(len(b), 1)
	if p == nil {
		return C.OHAbility_ByteList{}
	}
	copy(unsafe.Slice((*byte)(p), len(b)), b)
	return C.OHAbility_ByteList{data: (*C.uint8_t)(p), length: C.size_t(len(b))}
}
func (a *cArena) free() {
	for _, p := range a.allocations {
		C.free(p)
	}
}

var (
	_ services.Autostart        = (*Platform)(nil)
	_ services.Accessibility    = (*Platform)(nil)
	_ services.DeepLink         = (*Platform)(nil)
	_ services.Menu             = (*Platform)(nil)
	_ services.MenuCloseWatcher = (*Platform)(nil)
	_ host.Stepper              = (*Platform)(nil)
	_ services.Statusbar        = (*Platform)(nil)
	_ services.GlobalShortcut   = (*Platform)(nil)
	_ services.WebView          = (*Platform)(nil)
)
