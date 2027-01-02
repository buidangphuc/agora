// Package identity holds the identity service's business logic: registration, login,
// and token issuance. It is transport-agnostic; the handler maps its results to
// the proto AuthService.
package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/token"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

var (
	// ErrInvalidInput is a bad register/login/password request.
	ErrInvalidInput   = errors.New("invalid input")
	ErrPasswordLength = fmt.Errorf("%w: password length", ErrInvalidInput)
	// ErrInvalidCredentials is a wrong login or password.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidToken is an invalid reset token.
	ErrInvalidToken = errors.New("invalid reset token")
	// ErrTokenExpired is an expired reset token.
	ErrTokenExpired = errors.New("reset token expired")
	// ErrTokenAlreadyUsed is an already used reset token.
	ErrTokenAlreadyUsed = errors.New("reset token already used")
	// ErrAccountLocked is the login/refresh refusal for suspended and banned users.
	ErrAccountLocked = store.ErrAccountLocked
)

const (
	MinPasswordBytes = 4
	MaxPasswordBytes = 72
)

// AuthResult is the domain outcome of register/login: a signed token + the
// resolved identity the handler turns into a Principal.
type AuthResult struct {
	Token       string
	UserID      string
	DisplayName string
	Type        string // always "user" here
	Scopes      []string

	MustChangePassword bool

	// RefreshToken is the raw opaque refresh token (only on issue/rotation; never stored raw).
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// ClientInfo is the caller's device/IP as forwarded by the gateway
// (x-client-user-agent / x-client-ip): recorded for audit, and a known IP skips the
// login back-off. It never grants access.
type ClientInfo struct {
	IP        string
	UserAgent string
}

type clientCtxKey struct{}

// WithClient attaches ClientInfo to ctx for Register/Login to record on the session.
func WithClient(ctx context.Context, c ClientInfo) context.Context {
	return context.WithValue(ctx, clientCtxKey{}, c)
}

type AuthService struct {
	repo     store.UserRepository
	sessions store.SessionRepository
	gate     *auditx.Gate
	signer   *token.Signer
	ttl      time.Duration

	refreshKey []byte

	now     func() time.Time
	compare func(hash, password []byte) error
	hash    func(password []byte) ([]byte, error)

	handoff    HandoffRepository
	handoffTTL time.Duration

	mails AccountMailRepository

	sellerTerms     []string
	termsVersions   []string
	privacyVersions []string
}

// WithClock injects the time source (default time.Now).
func (s *AuthService) WithClock(now func() time.Time) *AuthService {
	s.now = now
	return s
}

func (s *AuthService) WithPasswordComparer(compare func(hash, password []byte) error) *AuthService {
	s.compare = compare
	return s
}

func (s *AuthService) WithPasswordHasher(hash func(password []byte) ([]byte, error)) *AuthService {
	s.hash = hash
	return s
}

func (s *AuthService) hashPassword(password []byte) ([]byte, error) {
	if s.hash != nil {
		return s.hash(password)
	}
	return bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
}

var dummyPasswordHash = sync.OnceValue(func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-password-for-unknown-users"), bcrypt.DefaultCost)
	if err != nil {
		return nil
	}
	return h
})

func (s *AuthService) comparePassword(hash, password []byte) error {
	if s.compare != nil {
		return s.compare(hash, password)
	}
	return bcrypt.CompareHashAndPassword(hash, password)
}

func (s *AuthService) Now() time.Time { return s.clock() }

func (s *AuthService) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

// NewAuthService wires the service; the session store, the audit gate and the refresh key are required.
func NewAuthService(repo store.UserRepository, sessions store.SessionRepository, signer *token.Signer, ttl time.Duration, refreshKey []byte, gate *auditx.Gate) (*AuthService, error) {
	if sessions == nil {
		return nil, errors.New("identity: session store is required")
	}
	if gate == nil {
		return nil, errors.New("identity: audit gate is required")
	}
	if len(refreshKey) == 0 {
		return nil, errors.New("identity: refresh token key is required")
	}
	return &AuthService{repo: repo, sessions: sessions, gate: gate, signer: signer, ttl: ttl, refreshKey: refreshKey}, nil
}

// Register creates a user (role buyer/seller; admin is seeded only) and issues a
// token. ErrConflict from the repo bubbles up (phone number taken).
func (s *AuthService) Register(ctx context.Context, phone, password, role string) (AuthResult, error) {
	return s.RegisterWithReferral(ctx, phone, password, role, "")
}

var referralCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

func normalizeReferralCode(code string) string {
	code = strings.TrimSpace(code)
	if !referralCodePattern.MatchString(code) {
		return ""
	}
	return code
}

func (s *AuthService) registeredEvent(ctx context.Context) store.RegisteredEnqueueFn {
	requestID := requestIDFromCtx(ctx)
	return func(r store.Registration) (store.OutboxRow, error) {
		eventID := uuid.NewString()
		principal := &commonv1.Principal{Id: r.UserID, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}
		payload, err := events.BuildUserRegisteredEnvelope(eventID, r.UserID, r.ReferralCode, r.RegisteredAt, principal, requestID)
		if err != nil {
			return store.OutboxRow{}, err
		}
		return store.OutboxRow{
			EventID:       eventID,
			AggregateType: "User",
			AggregateID:   r.UserID,
			EventType:     events.UserRegisteredEventType,
			Payload:       payload,
			RequestID:     requestID,
		}, nil
	}
}

func (s *AuthService) UpdateMyProfile(ctx context.Context, userID, displayName string) (string, error) {
	name, err := NormalizeDisplayName(displayName)
	if err != nil {
		return "", err
	}
	return name, s.repo.SetDisplayName(ctx, userID, name)
}

func (s *AuthService) GetMyAccount(ctx context.Context, userID string) (store.User, error) {
	return s.repo.GetByID(ctx, userID)
}

type consentRegistrar interface {
	CreateRegisteredWithConsents(ctx context.Context, u store.User, referralCode string, consents []store.ConsentInput, enqueue store.RegisteredEnqueueFn) (store.User, error)
}

// FieldError is an invalid-input error that names the offending request field.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return "invalid " + e.Field }

func (e *FieldError) Unwrap() error { return ErrInvalidInput }

func (e *FieldError) Is(target error) bool {
	t, ok := target.(*FieldError)
	return ok && t.Field == e.Field
}

// WithLegalVersions sets the accepted legal versions; the first entry of each list is the current version.
func (s *AuthService) WithLegalVersions(terms, privacy []string) *AuthService {
	s.termsVersions = append([]string(nil), terms...)
	s.privacyVersions = append([]string(nil), privacy...)
	return s
}

func (s *AuthService) RegisterWithReferral(ctx context.Context, phone, password, role, referralCode string) (AuthResult, error) {
	return s.RegisterAccount(ctx, NewAccount{Phone: phone, Password: password, Role: role, ReferralCode: referralCode})
}

type NewAccount struct {
	Phone          string
	Password       string
	Role           string
	DisplayName    string
	Email          string
	ReferralCode   string
	TermsVersion   string
	PrivacyVersion string
}

func validPassword(password string) bool {
	return len(password) >= MinPasswordBytes && len(password) <= MaxPasswordBytes
}

func (s *AuthService) RegisterAccount(ctx context.Context, a NewAccount) (AuthResult, error) {
	if !validPassword(a.Password) {
		return AuthResult{}, ErrPasswordLength
	}
	phone, err := NormalizePhone(a.Phone)
	if err != nil {
		return AuthResult{}, err
	}
	displayName, err := NormalizeDisplayName(a.DisplayName)
	if err != nil {
		return AuthResult{}, err
	}
	if len(s.termsVersions) > 0 && a.TermsVersion != s.termsVersions[0] {
		return AuthResult{}, &FieldError{Field: "terms_version"}
	}
	if len(s.privacyVersions) > 0 && a.PrivacyVersion != s.privacyVersions[0] {
		return AuthResult{}, &FieldError{Field: "privacy_version"}
	}
	email := a.Email
	if email != "" {
		if s.mails == nil {
			return AuthResult{}, errAccountMailNotWired
		}
		normalized, err := NormalizeEmail(email)
		if err != nil {
			return AuthResult{}, err
		}
		email = normalized
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.Password), bcrypt.DefaultCost)
	if err != nil {
		return AuthResult{}, err
	}
	u := store.User{
		ID:           uuid.NewString(),
		Phone:        phone,
		DisplayName:  displayName,
		PasswordHash: string(hash),
		Roles:        []string{authz.NormalizeRole(a.Role)},
		PendingEmail: email,
	}
	var consents []store.ConsentInput
	if len(s.termsVersions) > 0 && len(s.privacyVersions) > 0 {
		consents = []store.ConsentInput{
			{Purpose: "TERMS", Granted: true, Version: a.TermsVersion, Source: "register"},
			{Purpose: "PRIVACY_POLICY", Granted: true, Version: a.PrivacyVersion, Source: "register"},
		}
	}
	var created store.User
	cr, hasConsents := s.repo.(consentRegistrar)
	switch {
	case email != "":
		created, err = s.mails.CreateRegisteredWithMail(ctx, u, normalizeReferralCode(a.ReferralCode), consents, s.registeredEvent(ctx), s.newVerifyMail(ctx))
	case hasConsents && consents != nil:
		created, err = cr.CreateRegisteredWithConsents(ctx, u, normalizeReferralCode(a.ReferralCode), consents, s.registeredEvent(ctx))
	default:
		created, err = s.repo.CreateRegistered(ctx, u, normalizeReferralCode(a.ReferralCode), s.registeredEvent(ctx))
	}
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(ctx, created)
}

// recordTimeout bounds each best-effort login-history write.
const recordTimeout = 2 * time.Second

// recordLogin appends a login event (with the forwarded client IP/UA). It is
// best-effort: a failure is logged server-side and never fails or alters the login.
func (s *AuthService) recordLogin(ctx context.Context, userID string, success bool) {
	c, _ := ctx.Value(clientCtxKey{}).(ClientInfo)
	ctx, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()
	if _, err := s.sessions.RecordLogin(ctx, store.LoginEvent{
		UserID: userID, IP: clip(c.IP, 64), UserAgent: clip(c.UserAgent, 256), Success: success,
	}); err != nil {
		slog.ErrorContext(ctx, "login recording failed", "op", "record login", "error", err)
	}
}

// Login verifies credentials and issues a token. A wrong password for an existing
// user records a failure event and a success records a success event (best-effort);
// an unknown identifier records nothing (login_history.user_id is an FK) and returns
// the identical error. Failures of one identifier, known or not, start a back-off.
func (s *AuthService) Login(ctx context.Context, identifier, password string) (AuthResult, error) {
	login, normalized := ParseLoginID(identifier)
	key := s.throttleKey(normalized)
	if err := s.checkBackoff(ctx, login, key); err != nil {
		return AuthResult{}, err
	}
	res, err := s.login(ctx, login, password)
	if errors.Is(err, ErrInvalidCredentials) {
		if ferr := s.repo.RecordLoginFailure(ctx, key, s.clock()); ferr != nil {
			return AuthResult{}, ferr
		}
	}
	if err != nil {
		return AuthResult{}, err
	}
	s.clearBackoff(ctx, key)
	return res, nil
}

func (s *AuthService) login(ctx context.Context, login store.LoginID, password string) (AuthResult, error) {
	u, err := s.repo.GetByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = s.comparePassword(dummyPasswordHash(), []byte(password))
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, err
	}
	if u.PasswordHash == "" {
		_ = s.comparePassword(dummyPasswordHash(), []byte(password))
		return AuthResult{}, ErrInvalidCredentials
	}
	if s.comparePassword([]byte(u.PasswordHash), []byte(password)) != nil {
		s.recordLogin(ctx, u.ID, false)
		return AuthResult{}, ErrInvalidCredentials
	}
	checkedHash := u.PasswordHash
	u, err = s.liftIfExpired(ctx, u)
	if err != nil {
		return AuthResult{}, err
	}
	u.PasswordHash = checkedHash
	if u.Status == store.StatusDeleted {
		return AuthResult{}, ErrInvalidCredentials
	}
	if u.Status == store.StatusSuspended || u.Status == store.StatusBanned {
		s.recordLogin(ctx, u.ID, false)
		return AuthResult{}, ErrAccountLocked
	}
	res, err := s.issue(ctx, u)
	if err != nil {
		if errors.Is(err, store.ErrUserErased) {
			return AuthResult{}, ErrInvalidCredentials
		}
		if errors.Is(err, store.ErrPasswordChanged) {
			s.recordLogin(ctx, u.ID, false)
			return AuthResult{}, ErrInvalidCredentials
		}
		if errors.Is(err, store.ErrAccountLocked) {
			s.recordLogin(ctx, u.ID, false)
		}
		return AuthResult{}, err
	}
	s.recordLogin(ctx, u.ID, true)
	return res, nil
}

func (s *AuthService) issue(ctx context.Context, u store.User) (AuthResult, error) {
	c, _ := ctx.Value(clientCtxKey{}).(ClientInfo)
	refreshToken, err := newRefreshToken()
	if err != nil {
		return AuthResult{}, err
	}
	now := s.clock()
	refreshExp := now.Add(store.RefreshTTL)
	sess, err := s.sessions.CreateSessionForPassword(ctx, store.Session{
		UserID: u.ID, Device: clip(c.UserAgent, 256), IP: clip(c.IP, 64),
		CreatedAt: now, RefreshHash: hashToken(refreshToken), RefreshExpiresAt: refreshExp,
	}, u.PasswordHash)
	if err != nil {
		return AuthResult{}, err
	}
	rights := store.UserRights{Roles: u.Roles}
	if sess.Rights != nil {
		rights = *sess.Rights
	}
	scopes := authz.ScopesForUser(rights.Roles, sess.UserStatus, rights.Permissions)
	if u.MustChangePassword {
		scopes = nil
	}
	signed, err := s.signer.SignWithSession(u.ID, u.DisplayName, "user", scopes, sess.ID, sess.UserStatus, s.tokenTTL(rights.Roles))
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		Token: signed, UserID: u.ID, DisplayName: u.DisplayName, Type: "user", Scopes: scopes, MustChangePassword: u.MustChangePassword,
		RefreshToken: refreshToken, RefreshExpiresAt: refreshExp,
	}, nil
}

const staffTokenTTL = 15 * time.Minute

// tokenTTL is the life of an access token; staff and the owner get at most 15 minutes.
func (s *AuthService) tokenTTL(roles []string) time.Duration {
	if slices.Contains(roles, authz.RoleStaff) || slices.Contains(roles, authz.RoleAdmin) {
		return min(s.ttl, staffTokenTTL)
	}
	return s.ttl
}

// ChangePassword verifies old password and updates user's password with new hash.
func (s *AuthService) ChangePassword(ctx context.Context, userID, keepSessionID, oldPassword, newPassword string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" || oldPassword == "" {
		return ErrInvalidInput
	}
	if !validPassword(newPassword) {
		return ErrPasswordLength
	}
	u, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPassword)) != nil {
		return ErrPasswordMismatch
	}
	if u.MustChangePassword && newPassword == oldPassword {
		return &FieldError{Field: "new_password"}
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	err = s.repo.UpdatePassword(ctx, userID, u.PasswordHash, string(newHash), keepSessionID, s.revokedEvent(ctx, s.clock()))
	if errors.Is(err, store.ErrPasswordChanged) {
		return ErrPasswordMismatch
	}
	return err
}

// ResetPassword checks the reset token before it hashes, then claims it and updates the user's password.
func (s *AuthService) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return ErrInvalidInput
	}
	if !validPassword(newPassword) {
		return ErrPasswordLength
	}
	now, tokenHash := s.clock(), hashToken(rawToken)
	token, err := s.repo.GetResetToken(ctx, tokenHash)
	switch {
	case err != nil:
		return resetTokenErr(err)
	case token.Used:
		return ErrTokenAlreadyUsed
	case now.After(token.ExpiresAt):
		return ErrTokenExpired
	}
	newHash, err := s.hashPassword([]byte(newPassword))
	if err != nil {
		return err
	}
	if err := s.repo.ResetPassword(ctx, tokenHash, string(newHash), now, s.revokedEvent(ctx, now)); err != nil {
		return resetTokenErr(err)
	}
	s.clearBackoffOf(ctx, token.UserID)
	return nil
}

func resetTokenErr(err error) error {
	switch {
	case errors.Is(err, store.ErrTokenNotFound):
		return ErrInvalidToken
	case errors.Is(err, store.ErrTokenAlreadyUsed):
		return ErrTokenAlreadyUsed
	case errors.Is(err, store.ErrTokenExpired):
		return ErrTokenExpired
	}
	return err
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// EnsureAdmin creates the named admin account if it does not exist. Callers
// supply the credentials (SEED_ADMIN_*); an existing account is left untouched.
func (s *AuthService) EnsureAdmin(ctx context.Context, email, password string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if _, err := s.repo.GetByLogin(ctx, store.LoginID{Email: strings.ToLower(email)}); err == nil {
		return nil // already exists
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.repo.Create(ctx, store.User{
		ID:              uuid.NewString(),
		Email:           email,
		EmailVerifiedAt: s.clock(),
		PasswordHash:    string(hash),
		Roles:           []string{authz.RoleAdmin},
	})
	if errors.Is(err, store.ErrConflict) {
		return nil
	}
	return err
}

func clip(v string, n int) string {
	if len(v) > n {
		return v[:n]
	}
	return v
}
