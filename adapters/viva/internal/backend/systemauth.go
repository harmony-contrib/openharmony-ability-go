package viva

import (
	"context"
	"errors"
	"fmt"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/app/systemauth"
)

type systemAuthProvider struct {
	native services.SystemAuth
}

func (p systemAuthProvider) Method() systemauth.VerificationMethod {
	switch p.native.AuthMethod() {
	case services.AuthBiometric:
		return systemauth.VerificationBiometric
	case services.AuthDevicePassword:
		return systemauth.VerificationDevicePassword
	default:
		return systemauth.VerificationUnavailable
	}
}

func (p systemAuthProvider) Verify(ctx context.Context, reason string) error {
	err := p.native.VerifyUser(ctx, reason)
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	switch {
	case errors.Is(err, services.ErrAuthUnavailable):
		return fmt.Errorf("%w: %v", systemauth.ErrUnavailable, err)
	case errors.Is(err, services.ErrAuthCanceled):
		return fmt.Errorf("%w: %v", systemauth.ErrCanceled, err)
	case errors.Is(err, services.ErrAuthForegroundRequired):
		return fmt.Errorf("%w: %v", systemauth.ErrForegroundRequired, err)
	default:
		return fmt.Errorf("%w: %v", systemauth.ErrFailed, err)
	}
}

// InstallSystemAuth wires Viva's app/systemauth package to OpenHarmony's
// UserAuth biometric/PIN service when the host platform exposes
// services.SystemAuth.
func (a *Adapter) InstallSystemAuth() {
	native, ok := a.session.Platform().(services.SystemAuth)
	if !ok {
		return
	}
	if a.authRelease != nil {
		a.authRelease()
	}
	a.authRelease = systemauth.Use(systemAuthProvider{native: native})
}
