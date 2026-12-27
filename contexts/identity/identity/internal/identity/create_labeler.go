package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func (s *AuthService) CreateLabeler(ctx context.Context, actorID, identifier string) (string, string, error) {
	login, _ := ParseLoginID(identifier)
	if login == (store.LoginID{}) {
		return "", "", ErrInvalidInput
	}
	var confirmedAt time.Time
	if login.Email != "" {
		confirmedAt = s.clock()
	}
	if _, err := s.repo.GetByLogin(ctx, login); err == nil {
		return "", "", store.ErrConflict
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", "", err
	}
	otp, hash, err := NewOneTimePassword()
	if err != nil {
		return "", "", err
	}
	id := uuid.NewString()
	ev := auditx.Event{
		ActorID:    actorID,
		Action:     auditx.ActionLabelerCreate,
		TargetType: auditx.TargetUser,
		TargetID:   id,
		Metadata:   map[string]string{"role": authz.RoleLabeler},
	}
	err = s.gate.Do(ctx, ev, func(ctx context.Context) error {
		_, err := s.repo.Create(ctx, store.User{
			ID:                 id,
			Phone:              login.Phone,
			Email:              login.Email,
			EmailVerifiedAt:    confirmedAt,
			PasswordHash:       hash,
			Roles:              []string{authz.RoleLabeler},
			MustChangePassword: true,
		})
		return err
	})
	if err != nil {
		return "", "", err
	}
	return id, otp, nil
}
