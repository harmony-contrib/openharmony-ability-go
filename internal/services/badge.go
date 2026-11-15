package services

import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"strconv"
)

// HarmonyOS badges accept decimal counts. Text badges are explicitly unsupported.
func SetBadgeLabel(platform any, label string) error {
	n, ok := platform.(Badge)
	if !ok {
		return host.ErrUnsupported
	}
	var count uint64
	if label != "" {
		for _, ch := range label {
			if ch < '0' || ch > '9' {
				return fmt.Errorf("%w: nonnumeric badge", host.ErrUnsupported)
			}
		}
		var err error
		count, err = strconv.ParseUint(label, 10, 31)
		if err != nil {
			return err
		}
	}
	return n.SetBadge(uint32(count))
}
