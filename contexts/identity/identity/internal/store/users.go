// Package repository is the identity service's persistence boundary: users +
// credentials. Passwords are stored as bcrypt hashes; the port is swappable
// (Postgres in prod, in-memory for tests).
package store

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrNotFound is returned when a user lookup misses.
	ErrNotFound = errors.New("user not found")
	// ErrConflict is returned when a phone number or a confirmed address has an account.
	ErrConflict = errors.New("account already exists")
	// ErrTokenNotFound is returned when a reset token lookup misses.
	ErrTokenNotFound    = errors.New("reset token not found")
	ErrTokenAlreadyUsed = errors.New("reset token already used")
	ErrTokenExpired     = errors.New("reset token expired")
)

// User is the persistence-layer account.
type User struct {
	ID                 string
	Phone              string
	DisplayName        string
	PasswordHash       string
	Roles              []string
	MustChangePassword bool

	// Enforcement state. Zero times map to NULL.
	Status          string
	StatusReason    string
	StatusUntil     time.Time
	StatusChangedAt time.Time
	CreatedAt       time.Time

	Email           string
	EmailVerifiedAt time.Time
	PendingEmail    string
}

// Account enforcement statuses.
const (
	StatusActive     = "active"
	StatusRestricted = "restricted"
	StatusSuspended  = "suspended"
	StatusBanned     = "banned"
)

// ErrAccountLocked is returned by CreateSession for a suspended or banned user.
var ErrAccountLocked = errors.New("account locked")

// StatusChange describes one committed status transition.
type StatusChange struct {
	UserID         string
	PreviousStatus string
	Status         string
	Reason         string
	Until          time.Time
	ChangedAt      time.Time
}

// StatusEnqueueFn builds the UserStatusChanged outbox row inside the write transaction.
type StatusEnqueueFn func(StatusChange) (OutboxRow, error)

// StatusResult is the outcome of SetStatus.
type StatusResult struct {
	User            User
	SessionsRevoked int
}

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

func clampListLimit(n int) int {
	if n <= 0 {
		return defaultListLimit
	}
	if n > maxListLimit {
		return maxListLimit
	}
	return n
}

// PasswordResetToken represents a temporary token used for password reset.
type PasswordResetToken struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
	Used      bool
	CreatedAt time.Time
}

// UserRepository is the port the service depends on.
type UserRepository interface {
	Create(ctx context.Context, u User) (User, error)
	CreateRegistered(ctx context.Context, u User, referralCode string, enqueue RegisteredEnqueueFn) (User, error)
	GetByLogin(ctx context.Context, login LoginID) (User, error)
	GetByID(ctx context.Context, id string) (User, error)
	StaffPermissions(ctx context.Context, userID string) ([]string, error)
	UpdatePassword(ctx context.Context, userID, checkedHash, newPasswordHash, keepSessionID string, revoke EnqueueFn) error
	ResetPassword(ctx context.Context, tokenHash, newPasswordHash string, now time.Time, revoke EnqueueFn) error
	GetResetToken(ctx context.Context, tokenHash string) (PasswordResetToken, error)
	SetDisplayName(ctx context.Context, userID, name string) error
	LoginBlockedUntil(ctx context.Context, key []byte) (time.Time, error)
	RecordLoginFailure(ctx context.Context, key []byte, now time.Time) error
	ClearLoginFailures(ctx context.Context, keys ...[]byte) error
	KnownLoginIP(ctx context.Context, login LoginID, ip string, since time.Time) (bool, error)
}

// ProfileReader is the narrow read port behind GetPublicProfiles. Unknown ids
// are simply absent from the result.
type ProfileReader interface {
	GetByIDs(ctx context.Context, ids []string) ([]User, error)
}
