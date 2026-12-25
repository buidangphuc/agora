package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type sellerGranter interface {
	GrantSeller(ctx context.Context, userID, version string, now time.Time, enqueue store.SellerEnqueueFn, inTx func(context.Context) error) (store.SellerGrantResult, error)
}

func (s *AuthService) WithSellerTerms(versions []string) *AuthService {
	s.sellerTerms = append([]string(nil), versions...)
	return s
}

func (s *AuthService) roleGrantedEvent(ctx context.Context) store.SellerEnqueueFn {
	requestID := requestIDFromCtx(ctx)
	return func(g store.SellerGrant) (store.OutboxRow, error) {
		eventID := uuid.NewString()
		principal := &commonv1.Principal{Id: g.UserID, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}
		payload, err := events.BuildUserRoleGranted(eventID, g.UserID, g.Role, g.GrantedAt, principal, requestID)
		if err != nil {
			return store.OutboxRow{}, err
		}
		return store.OutboxRow{
			EventID:       eventID,
			AggregateType: "User",
			AggregateID:   g.UserID,
			EventType:     events.UserRoleGrantedEventType,
			Payload:       payload,
			RequestID:     requestID,
		}, nil
	}
}

func (s *AuthService) BecomeSeller(ctx context.Context, sid, termsVersion string) (AuthResult, error) {
	if len(s.sellerTerms) == 0 || termsVersion != s.sellerTerms[0] {
		return AuthResult{}, ErrInvalidInput
	}
	p, ok := auth.FromContext(ctx)
	if !ok || p.ID == "" || sid == "" {
		return AuthResult{}, ErrInvalidInput
	}
	granter, ok := s.repo.(sellerGranter)
	if !ok {
		return AuthResult{}, errors.New("user repository does not support seller grant")
	}
	list, err := s.sessions.ListSessions(ctx, p.ID)
	if err != nil {
		return AuthResult{}, err
	}
	live := false
	for _, sess := range list {
		if sess.ID == sid && !sess.Revoked {
			live = true
			break
		}
	}
	if !live {
		return AuthResult{}, store.ErrSessionNotFound
	}
	ev := auditx.Event{
		ActorID:    p.ID,
		Action:     auditx.ActionAuthBecomeSeller,
		TargetType: auditx.TargetUser,
		TargetID:   p.ID,
		Metadata:   map[string]string{"terms_version": termsVersion, "result": "granted"},
	}
	audit := func(txCtx context.Context) error {
		return s.gate.Do(txCtx, ev, func(context.Context) error { return nil })
	}
	res, err := granter.GrantSeller(ctx, p.ID, termsVersion, s.clock(), s.roleGrantedEvent(ctx), audit)
	if err != nil {
		return AuthResult{}, err
	}
	u := res.User
	scopes := authz.ScopesForUser(u.Roles, u.Status)
	signed, err := s.signer.SignWithSession(u.ID, u.DisplayName, "user", scopes, sid, u.Status, s.ttl)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{Token: signed, UserID: u.ID, DisplayName: u.DisplayName, Type: "user", Scopes: scopes}, nil
}
