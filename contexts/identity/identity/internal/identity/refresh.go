package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
)

var (
	// ErrInvalidRefreshToken is the single generic refresh failure; it never reveals why.
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	// ErrRefreshUnavailable is a transient database failure; the session is not revoked.
	ErrRefreshUnavailable = errors.New("refresh unavailable")

	// ErrRefreshInternal is a non-transient refresh fault (event build/outbox/conflict, signing).
	ErrRefreshInternal = errors.New("refresh failed")
)

const (
	refreshGrace  = 60 * time.Second
	refreshMaxAge = 90 * 24 * time.Hour
)

// newRefreshToken mints 32 random bytes, base64url without padding (43 chars).
func newRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *AuthService) successorToken(presented string) string {
	mac := hmac.New(sha256.New, s.refreshKey)
	mac.Write([]byte(presented))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SessionRevokedEvent builds the outbox rows for sessions that another package revokes.
func (s *AuthService) SessionRevokedEvent(ctx context.Context, now time.Time) store.EnqueueFn {
	return s.revokedEvent(ctx, now)
}

// revokedEvent builds the SessionRevoked outbox row for a session revoked by refresh.
func (s *AuthService) revokedEvent(ctx context.Context, now time.Time) store.EnqueueFn {
	return sessionRevokedEnqueue(requestIDFromCtx(ctx), now, s.ttl)
}

func sessionRevokedEnqueue(requestID string, now time.Time, ttl time.Duration) store.EnqueueFn {
	return func(revoked store.Session) (store.OutboxRow, error) {
		eventID := uuid.NewString()
		principal := &commonv1.Principal{Id: revoked.UserID, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}
		payload, err := events.BuildSessionRevokedEnvelope(eventID, revoked.ID, revoked.UserID,
			now.Add(ttl), principal, requestID)
		if err != nil {
			return store.OutboxRow{}, err
		}
		return store.OutboxRow{
			EventID:       eventID,
			AggregateType: "User",
			AggregateID:   revoked.UserID,
			EventType:     events.SessionRevokedEventType,
			Payload:       payload,
			RequestID:     requestID,
		}, nil
	}
}

// RefreshSession rotates a refresh token and issues a new access token bound to the
// same session. Tokens and hashes never appear in errors.
func (s *AuthService) RefreshSession(ctx context.Context, refreshToken string) (AuthResult, error) {
	if refreshToken == "" {
		return AuthResult{}, ErrInvalidRefreshToken
	}
	successor := s.successorToken(refreshToken)
	successorHash := hashToken(successor)
	now := s.clock()
	ev := s.revokedEvent(ctx, now)
	c, _ := ctx.Value(clientCtxKey{}).(ClientInfo)
	res, err := s.sessions.RotateRefresh(ctx, hashToken(refreshToken), successorHash, now, refreshGrace, refreshMaxAge, clip(c.IP, 64), clip(c.UserAgent, 256), ev)
	if err != nil {
		return AuthResult{}, mapRotateErr(err)
	}
	switch res.Outcome {
	case store.RotateRotated, store.RotateReplayedInGrace:
	default:
		return AuthResult{}, ErrInvalidRefreshToken
	}

	u, err := s.repo.GetByID(ctx, res.Session.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if err := s.revokeRefreshed(ctx, res.Session, ev); err != nil {
				return AuthResult{}, err
			}
			return AuthResult{}, ErrInvalidRefreshToken
		}
		return AuthResult{}, fmt.Errorf("%w: user lookup", ErrRefreshUnavailable)
	}
	if u.Status == store.StatusDeleted {
		if err := s.revokeRefreshed(ctx, res.Session, ev); err != nil {
			return AuthResult{}, err
		}
		return AuthResult{}, ErrInvalidRefreshToken
	}
	if u.Status == store.StatusSuspended || u.Status == store.StatusBanned {
		if err := s.revokeRefreshed(ctx, res.Session, ev); err != nil {
			return AuthResult{}, err
		}
		return AuthResult{}, ErrAccountLocked
	}
	permissions, err := s.repo.StaffPermissions(ctx, u.ID)
	if err != nil {
		return AuthResult{}, fmt.Errorf("%w: permission lookup", ErrRefreshUnavailable)
	}
	scopes := authz.ScopesForUser(u.Roles, u.Status, permissions)
	if u.MustChangePassword {
		scopes = nil
	}
	signed, err := s.signer.SignWithSession(u.ID, u.DisplayName, "user", scopes, res.Session.ID, u.Status, s.tokenTTL(u.Roles))
	if err != nil {
		return AuthResult{}, ErrRefreshInternal
	}
	out := AuthResult{Token: signed, UserID: u.ID, DisplayName: u.DisplayName, Type: "user", Scopes: scopes, MustChangePassword: u.MustChangePassword}
	if res.Session.RefreshHash == successorHash {
		out.RefreshToken, out.RefreshExpiresAt = successor, res.Session.RefreshExpiresAt
	}
	return out, nil
}

// revokeRefreshed revokes the session a refresh just resolved; an already-gone session is fine.
func (s *AuthService) revokeRefreshed(ctx context.Context, sess store.Session, ev store.EnqueueFn) error {
	if rerr := s.sessions.RevokeSession(ctx, sess.ID, sess.UserID, ev); rerr != nil &&
		!errors.Is(rerr, store.ErrSessionNotFound) {
		if errors.Is(rerr, store.ErrRotateFault) {
			return ErrRefreshInternal
		}
		return ErrRefreshUnavailable
	}
	return nil
}

// mapRotateErr turns repository errors into non-leaking service errors. Database
// ErrRotateFault maps to ErrRefreshInternal; any other error is transient
// (ErrRefreshUnavailable). The cause is not wrapped, as it may embed hash text.
func mapRotateErr(err error) error {
	if errors.Is(err, store.ErrRotateFault) {
		return ErrRefreshInternal
	}
	return ErrRefreshUnavailable
}

// requestIDFromCtx reads the gateway-forwarded request id (trace continuity only).
func requestIDFromCtx(ctx context.Context) string { return reqctx.RequestID(ctx) }
