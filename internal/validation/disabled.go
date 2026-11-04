//go:build !ability_go_validate

package validation

import "github.com/harmony-contrib/openharmony-ability-go/internal/host"

func Text(*host.Session) (string, error) { return "", nil }

func Services(*host.Session) (string, error) { return "", nil }
