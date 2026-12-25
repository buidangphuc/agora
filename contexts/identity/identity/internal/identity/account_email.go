package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	verifyMailTTL     = 24 * time.Hour
	maxEmailLen       = 254
	maxEmailLocalLen  = 64
	mailTokenLen      = 43
	mailTokenRawBytes = 32
)

var verifyMailCap = store.MailCap{MinInterval: time.Minute, Window: time.Hour, Max: 3}

var (
	ErrPasswordMismatch   = errors.New("password does not match")
	ErrTooManyMails       = store.ErrMailCapReached
	ErrNoPendingEmail     = store.ErrNoPendingEmail
	ErrMailNotDeliverable = store.ErrMailNotDeliverable
	ErrInvalidMailLink    = store.ErrMailTokenInvalid
	ErrEmailTaken         = store.ErrEmailTaken

	errAccountMailNotWired = errors.New("identity: account mail store is not wired")
)

type AccountMailRepository interface {
	CreateRegisteredWithMail(ctx context.Context, u store.User, referralCode string, consents []store.ConsentInput, enqueue store.RegisteredEnqueueFn, mail store.NewAccountMail) (store.User, error)
	SetPendingEmail(ctx context.Context, userID, passwordHash, email string, mail store.NewAccountMail, limit store.MailCap) error
	RenewPendingEmail(ctx context.Context, userID string, mail store.NewAccountMail, limit store.MailCap) error
	IssueAccountMail(ctx context.Context, mailID, tokenHash string, now time.Time) (store.IssuedAccountMail, error)
	ConfirmEmail(ctx context.Context, tokenHash string, now time.Time) error
}

type AccountMail struct {
	UserID    string
	Purpose   identityv1.AccountMailPurpose
	To        string
	Token     string
	ExpiresAt time.Time
}

func (s *AuthService) WithAccountMail(r AccountMailRepository) *AuthService {
	s.mails = r
	return s
}

var emailPattern = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+(\\.[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+)*" +
	`@[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)

func NormalizeEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	if len(email) > maxEmailLen || !emailPattern.MatchString(email) {
		return "", &FieldError{Field: "email"}
	}
	local, domain, _ := strings.Cut(email, "@")
	if len(local) > maxEmailLocalLen {
		return "", &FieldError{Field: "email"}
	}
	return local + "@" + strings.ToLower(domain), nil
}

func (s *AuthService) SetMyEmail(ctx context.Context, userID, email, currentPassword string) (string, error) {
	if s.mails == nil {
		return "", errAccountMailNotWired
	}
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	if currentPassword == "" {
		return "", &FieldError{Field: "current_password"}
	}
	u, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if s.comparePassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
		return "", ErrPasswordMismatch
	}
	err = s.mails.SetPendingEmail(ctx, u.ID, u.PasswordHash, email, s.newVerifyMail(ctx), verifyMailCap)
	if errors.Is(err, store.ErrPasswordChanged) {
		return "", ErrPasswordMismatch
	}
	if err != nil {
		return "", err
	}
	return email, nil
}

func (s *AuthService) ResendEmailVerification(ctx context.Context, userID string) error {
	if s.mails == nil {
		return errAccountMailNotWired
	}
	return s.mails.RenewPendingEmail(ctx, userID, s.newVerifyMail(ctx), verifyMailCap)
}

func (s *AuthService) IssueAccountMail(ctx context.Context, mailID string) (AccountMail, error) {
	if s.mails == nil {
		return AccountMail{}, errAccountMailNotWired
	}
	raw := make([]byte, mailTokenRawBytes)
	if _, err := rand.Read(raw); err != nil {
		return AccountMail{}, fmt.Errorf("mint mail token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	mail, err := s.mails.IssueAccountMail(ctx, mailID, hashToken(token), s.clock())
	if err != nil {
		return AccountMail{}, err
	}
	return AccountMail{UserID: mail.UserID, Purpose: mailPurpose(mail.Purpose), To: mail.Address, Token: token, ExpiresAt: mail.ExpiresAt}, nil
}

func (s *AuthService) ConfirmEmail(ctx context.Context, token string) error {
	if s.mails == nil {
		return errAccountMailNotWired
	}
	if len(token) != mailTokenLen {
		return ErrInvalidMailLink
	}
	return s.mails.ConfirmEmail(ctx, hashToken(token), s.clock())
}

func (s *AuthService) newVerifyMail(ctx context.Context) store.NewAccountMail {
	return newAccountMail(s.clock(), verifyMailTTL, requestIDFromCtx(ctx))
}

func newAccountMail(now time.Time, ttl time.Duration, requestID string) store.NewAccountMail {
	return store.NewAccountMail{
		ID:        uuid.NewString(),
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
		Enqueue: func(m store.AccountMailRequest) (store.OutboxRow, error) {
			eventID := uuid.NewString()
			principal := &commonv1.Principal{Id: m.UserID, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}
			payload, err := events.BuildAccountMailRequestedEnvelope(eventID, m.MailID, mailPurpose(m.Purpose), principal, requestID)
			if err != nil {
				return store.OutboxRow{}, err
			}
			return store.OutboxRow{
				EventID:       eventID,
				AggregateType: "User",
				AggregateID:   m.UserID,
				EventType:     events.AccountMailRequestedEventType,
				Payload:       payload,
				RequestID:     requestID,
			}, nil
		},
	}
}

func mailPurpose(p string) identityv1.AccountMailPurpose {
	return identityv1.AccountMailPurpose(identityv1.AccountMailPurpose_value["ACCOUNT_MAIL_PURPOSE_"+p])
}
