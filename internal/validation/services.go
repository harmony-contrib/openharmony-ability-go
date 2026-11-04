//go:build openharmony && cgo && ability_go_validate

package validation

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

func Services(s *host.Session) (string, error) {
	native, ok := s.Platform().(services.System)
	if !ok {
		return "", host.ErrUnsupported
	}
	displays, err := native.Displays()
	if err != nil {
		return "", err
	}
	if len(displays) == 0 {
		return "", fmt.Errorf("plugin probe: no displays")
	}
	path, err := native.BundleCodeDir()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", fmt.Errorf("plugin probe: empty bundle directory")
	}
	if _, err := native.WindowState(true); err != nil {
		return "", err
	}
	if _, err := native.CheckURLScheme("abilitygo"); err != nil {
		return "", err
	}
	clipboard, ok := s.Platform().(services.Clipboard)
	if !ok {
		return "", host.ErrUnsupported
	}
	formats, err := clipboard.ClipboardFormats()
	if err != nil {
		return "", err
	}
	if err := clipboard.WatchClipboard(func() {}); err != nil {
		return "", fmt.Errorf("plugin probe clipboard observer: %w", err)
	}
	if err := clipboard.WatchClipboard(nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("ability-c-plugins=4/4 displays=%d clipboard-formats=%d clipboard-watch=1", len(displays), len(formats)), nil
}
