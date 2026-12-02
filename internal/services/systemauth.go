package services

import (
	"context"
	"errors"
)

// AuthMethod describes which system user verification method is available.
type AuthMethod uint8

const (
	AuthUnavailable AuthMethod = iota
	AuthBiometric
	AuthDevicePassword
)

var (
	ErrAuthUnavailable        = errors.New("ability: system authentication unavailable")
	ErrAuthCanceled           = errors.New("ability: system authentication canceled")
	ErrAuthForegroundRequired = errors.New("ability: system authentication requires foreground")
	ErrAuthFailed             = errors.New("ability: system authentication failed")
)

// SystemAuth exposes platform user verification (biometrics / device PIN).
// Implementations must be safe to call from worker goroutines.
type SystemAuth interface {
	AuthMethod() AuthMethod
	VerifyUser(ctx context.Context, reason string) error
}
