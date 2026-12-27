package identity

import (
	"context"
	"errors"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type sellerGranter interface {
	GrantSeller(ctx context.Context, userID, version string, now time.Time, inTx func(context.Context) error) (store.SellerGrantResult, error)
}

func (s *AuthService) WithSellerTerms(versions []string) *AuthService {
	s.sellerTerms = append([]string(nil), versions...)
	return s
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
	res, err := granter.GrantSeller(ctx, p.ID, termsVersion, s.clock(), audit)
	if err != nil {
		return AuthResult{}, err
	}
	u := res.User
	permissions, err := s.repo.StaffPermissions(ctx, u.ID)
	if err != nil {
		return AuthResult{}, err
	}
	scopes := authz.ScopesForUser(u.Roles, u.Status, permissions)
	signed, err := s.signer.SignWithSession(u.ID, u.DisplayName, "user", scopes, sid, u.Status, s.tokenTTL(u.Roles))
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{Token: signed, UserID: u.ID, DisplayName: u.DisplayName, Type: "user", Scopes: scopes}, nil
}
