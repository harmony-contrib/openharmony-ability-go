package viva

import (
	"fmt"
	backend "github.com/vivaui/viva/host"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type shortcutBinding struct{ pressed func() }

func (a *Adapter) extendedServices(result backend.Services) backend.Services {
	result.Capabilities = a.capabilities
	result.RegisterGlobalShortcut = a.root().registerShortcut
	if native, ok := a.session.Platform().(services.SleepPrevention); ok {
		result.PreventSleep = func(reason string) (func(), error) {
			release, err := native.PreventSleep(reason)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", app.ErrSleepPreventionUnavailable, err)
			}
			var once sync.Once
			return func() {
				once.Do(func() {
					_ = a.session.Post(func() {
						if err := release(); err != nil {
							a.serviceError = err
						}
					})
				})
			}, nil
		}
	}
	if native, ok := a.session.Platform().(services.Clipboard); ok {
		result.SetClipboardImage = func(png []byte) error {
			return vivaError(native.WriteClipboard([]services.Record{{{Format: "image/png", Bytes: slices.Clone(png)}}}))
		}
		result.SetClipboardHTML = func(html, alt string) error {
			return vivaError(native.WriteClipboard([]services.Record{{{Format: "text/html", Bytes: []byte(html)}, {Format: "text/plain", Bytes: []byte(alt)}}}))
		}
		result.SetClipboardFiles = func(paths []string) error {
			records := make([]services.Record, 0, len(paths))
			for _, path := range paths {
				if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
					return fmt.Errorf("viva: clipboard file must be an absolute path")
				}
				uri := (&url.URL{Scheme: "file", Path: path}).String()
				records = append(records, services.Record{{Format: "text/uri-list", Bytes: []byte(uri)}})
			}
			return vivaError(native.WriteClipboard(records))
		}
		result.ClipboardFiles = func() ([]string, error) {
			records, err := native.ReadClipboard([]string{"text/uri-list"})
			if err != nil {
				return nil, vivaError(err)
			}
			var paths []string
			for _, record := range records {
				for _, rep := range record {
					if rep.Format != "text/uri-list" {
						continue
					}
					for line := range strings.SplitSeq(string(rep.Bytes), "\n") {
						line = strings.TrimSpace(line)
						if line == "" || strings.HasPrefix(line, "#") {
							continue
						}
						u, err := url.Parse(line)
						if err != nil || u.Scheme != "file" || u.Host != "" && u.Host != "localhost" || !filepath.IsAbs(u.Path) || strings.ContainsRune(u.Path, 0) {
							return nil, app.ErrUnsupported
						}
						paths = append(paths, u.Path)
					}
				}
			}
			return paths, nil
		}
	}
	if native, ok := a.session.Platform().(services.Drag); ok {
		result.StartFileDrag = func(paths []string, _ backend.DragEffect) error {
			if len(paths) == 0 {
				return fmt.Errorf("viva: no files to drag")
			}
			uris := make([]string, 0, len(paths))
			entries := make([]services.DragEntry, 0, len(paths)*2)
			for i, path := range paths {
				if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
					return fmt.Errorf("viva: drag file must be an absolute path")
				}
				uri := (&url.URL{Scheme: "file", Path: path}).String()
				uris = append(uris, uri)
				entries = append(entries, services.DragEntry{Type: "general.file-uri", Data: []byte(uri), Item: uint32(i)})
			}
			uriList := []byte(strings.Join(uris, "\r\n"))
			entries = append(entries, services.DragEntry{Type: "text/uri-list", Data: uriList, Item: 0})
			return vivaError(native.StartDrag(services.DragData{
				WindowID: uint32(max(0, a.id)),
				URIs:     uris,
				Entries:  entries,
			}))
		}
	}
	return result
}

func (a *Adapter) capabilities() app.Capabilities {
	var c app.Capability
	p := a.session.Platform()
	if _, ok := p.(services.SleepPrevention); ok {
		c |= app.CapabilityPreventSleep
	}
	if _, ok := p.(services.System); ok {
		c |= app.CapabilityOpenURL | app.CapabilityFileDialogs | app.CapabilityFileDialogsAsync | app.CapabilityDirectoryDialogs | app.CapabilityNotifications | app.CapabilityFullscreen | app.CapabilityWindowFrame | app.CapabilityWindowMinimize | app.CapabilityWindowMaximize | app.CapabilityPageVisibility
		if _, hasNotifResp := p.(services.NotificationResponses); hasNotifResp {
			c |= app.CapabilityNotificationActivation
		}
	}
	if _, ok := p.(services.Drag); ok {
		c |= app.CapabilityFileDrop | app.CapabilityFileDrag
	}
	if _, ok := p.(services.NetworkProxy); ok {
		c |= app.CapabilitySystemProxy
	}
	if _, ok := p.(services.MultiWindow); ok {
		c |= app.CapabilityMultiWindow
	}
	if _, ok := p.(services.Statusbar); ok {
		c |= app.CapabilityStatusItem
	}
	if _, ok := p.(services.Clipboard); ok {
		c |= app.CapabilityClipboardText | app.CapabilityClipboardTextAsync | app.CapabilityClipboardImage | app.CapabilityClipboardImageAsync | app.CapabilityClipboardImageWrite | app.CapabilityClipboardImageWriteAsync | app.CapabilityClipboardFiles | app.CapabilityClipboardHTML
	}
	if _, ok := p.(services.Secrets); ok {
		c |= app.CapabilitySecretStore | app.CapabilitySecretStoreAsync
	}
	if _, ok := p.(services.Audio); ok {
		c |= app.CapabilitySystemSound
	}
	if _, ok := p.(typography.Registry); ok {
		c |= app.CapabilityFontEnumeration | app.CapabilityFontRegistration | app.CapabilityFontRegistrationAsync
	}
	if _, ok := p.(services.WebView); ok {
		c |= app.CapabilityWebView
	}
	if _, ok := p.(services.DeepLink); ok {
		c |= app.CapabilityCustomURLScheme
	}
	if _, ok := p.(services.Environment); ok {
		c |= app.CapabilityReduceMotion | app.CapabilityNativeAppearance
	}
	return app.Capabilities(c)
}

func (a *Adapter) registerShortcut(shortcut app.GlobalShortcut, pressed func()) (func(), error) {
	if a.closed {
		return nil, host.ErrClosed
	}
	native, ok := a.session.Platform().(services.GlobalShortcut)
	if !ok {
		return nil, app.ErrUnsupported
	}
	var parts []string
	for _, v := range []struct {
		flag gfx.Modifiers
		name string
	}{{gfx.ModifierControl, "Control"}, {gfx.ModifierShift, "Shift"}, {gfx.ModifierAlt, "Alt"}, {gfx.ModifierMeta, "Super"}} {
		if shortcut.Modifiers&v.flag != 0 {
			parts = append(parts, v.name)
		}
	}
	canonical, _, _, err := services.ParseShortcut(strings.Join(append(parts, shortcut.Key), "+"))
	if err != nil {
		return nil, err
	}
	if a.shortcuts[canonical] != nil {
		return nil, fmt.Errorf("viva: shortcut already registered")
	}
	if err := native.RegisterShortcut(canonical); err != nil {
		return nil, vivaError(err)
	}
	if a.shortcuts == nil {
		a.shortcuts = map[string]*shortcutBinding{}
	}
	binding := &shortcutBinding{pressed: pressed}
	a.shortcuts[canonical] = binding
	native.WatchShortcuts(func(value string) {
		_ = a.session.Post(func() {
			key, _, _, err := services.ParseShortcut(value)
			if err == nil && !a.closed {
				if b := a.shortcuts[key]; b != nil && b.pressed != nil {
					b.pressed()
				}
			}
		})
	})
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = a.session.Post(func() {
				if a.shortcuts[canonical] != binding {
					return
				}
				binding.pressed = nil
				if err := native.UnregisterShortcut(canonical); err != nil {
					a.serviceError = err
					return
				}
				delete(a.shortcuts, canonical)
			})
		})
	}, nil
}
