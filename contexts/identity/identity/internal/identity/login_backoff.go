package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const (
	backoffKeyLabel = "login-throttle"
	knownIPWindow   = 30 * 24 * time.Hour
)

var ErrLoginBackoff = errors.New("too many failed logins")

type BackoffError struct{ Until time.Time }

func (*BackoffError) Error() string { return ErrLoginBackoff.Error() }

func (*BackoffError) Unwrap() error { return ErrLoginBackoff }

func (s *AuthService) throttleKey(identifier string) []byte {
	derived := hmac.New(sha256.New, s.refreshKey)
	derived.Write([]byte(backoffKeyLabel))
	mac := hmac.New(sha256.New, derived.Sum(nil))
	mac.Write([]byte(identifier))
	return mac.Sum(nil)
}

func (s *AuthService) checkBackoff(ctx context.Context, login store.LoginID, key []byte) error {
	now := s.clock()
	until, err := s.repo.LoginBlockedUntil(ctx, key)
	if err != nil {
		return err
	}
	if !until.After(now) {
		return nil
	}
	c, _ := ctx.Value(clientCtxKey{}).(ClientInfo)
	known, err := s.repo.KnownLoginIP(ctx, login, clip(c.IP, 64), now.Add(-knownIPWindow))
	if err != nil {
		return err
	}
	if !known {
		return &BackoffError{Until: until}
	}
	return nil
}

func (s *AuthService) clearBackoff(ctx context.Context, keys ...[]byte) {
	if err := s.repo.ClearLoginFailures(ctx, keys...); err != nil {
		slog.ErrorContext(ctx, "login back-off not cleared", "error", err)
	}
}

func (s *AuthService) clearBackoffOf(ctx context.Context, userID string) {
	u, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "login back-off not cleared: account not read")
		return
	}
	s.clearBackoff(ctx, s.throttleKey(u.Phone), s.throttleKey(strings.ToLower(u.Email)))
}
