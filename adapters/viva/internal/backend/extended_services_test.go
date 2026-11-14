package viva

import (
	"errors"
	"testing"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/testsupport"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestShortcutLifetimeAndCapabilities(t *testing.T) {
	a, p := serviceAdapter()
	s := a.Services()
	if !s.Capabilities().Has(app.CapabilityWebView) || s.Capabilities().Has(app.CapabilityClipboardText) {
		t.Fatal(s.Capabilities())
	}
	count := 0
	key := app.GlobalShortcut{Modifiers: gfx.ModifierControl | gfx.ModifierShift, Key: "K"}
	stop, err := s.RegisterGlobalShortcut(key, func() { count++ })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterGlobalShortcut(key, func() {}); err == nil {
		t.Fatal("accepted duplicate")
	}
	p.Shortcut("Shift+Ctrl+k")
	pump(t, a)
	if count != 1 {
		t.Fatal(count)
	}
	stop()
	stop()
	pump(t, a)
	p.Shortcut("Control+Shift+K")
	pump(t, a)
	if count != 1 || len(p.Shortcuts) != 0 {
		t.Fatal(count, p.Shortcuts)
	}
	a.session = host.New(&testsupport.Base{})
	if a.Services().Capabilities() != 0 {
		t.Fatal(a.Services().Capabilities())
	}
	if _, err := a.Services().RegisterGlobalShortcut(key, func() {}); !errors.Is(err, app.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestScreenReaderDoesNotImplyHighContrast(t *testing.T) {
	a, p := serviceAdapter()
	p.Config.AccessibilityEnabled = true
	if a.Services().HighContrast() {
		t.Fatal("screen reader enabled high contrast")
	}
	p.Config.HighContrast = true
	if !a.Services().HighContrast() {
		t.Fatal("high contrast lost")
	}
}

type sleepPlatform struct {
	*testsupport.Platform
	reason   string
	releases int
}

func (p *sleepPlatform) PreventSleep(reason string) (func() error, error) {
	p.reason = reason
	return func() error { p.releases++; return nil }, p.Err
}
func TestSleepLeaseIsIndependentOfDisplay(t *testing.T) {
	p := &sleepPlatform{Platform: testsupport.New()}
	a := &Adapter{session: host.New(p), visible: true}
	services := a.Services()
	if !services.Capabilities().Has(app.CapabilityPreventSleep) {
		t.Fatal("sleep capability missing")
	}
	release, err := services.PreventSleep("download")
	if err != nil {
		t.Fatal(err)
	}
	if p.reason != "download" || len(p.Requests) != 0 {
		t.Fatal("sleep lease changed the display", p.reason, p.Requests)
	}
	release()
	release()
	pump(t, a)
	if p.releases != 1 {
		t.Fatal(p.releases)
	}
	p.Err = errors.New("permission denied")
	if _, err := services.PreventSleep("download"); !errors.Is(err, app.ErrSleepPreventionUnavailable) {
		t.Fatal(err)
	}
}
