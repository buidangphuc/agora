package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"regexp"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

var labelerUsernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)

func (s *AuthService) CreateLabeler(ctx context.Context, actorID, username string) (string, string, error) {
	if !labelerUsernamePattern.MatchString(username) {
		return "", "", ErrInvalidInput
	}
	if _, err := s.repo.GetByUsername(ctx, username); err == nil {
		return "", "", store.ErrConflict
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	otp := base64.RawURLEncoding.EncodeToString(raw)
	hash, err := bcrypt.GenerateFromPassword([]byte(otp), bcrypt.DefaultCost)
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
			Username:           username,
			PasswordHash:       string(hash),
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
