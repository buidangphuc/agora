package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	backoffThreshold = 5
	backoffWindow    = 15 * time.Minute
	backoffMax       = 30 * time.Second

	cursorSeparator = "|"
	emailIndex      = "users_email_uidx"
)

var (
	ErrEmailTaken    = errors.New("email address confirmed by another account")
	ErrInvalidCursor = errors.New("invalid page cursor")
)

type LoginID struct {
	Phone string
	Email string
}

func (l LoginID) where() (condition, value string, ok bool) {
	switch {
	case l.Phone != "":
		return "phone = $1", l.Phone, true
	case l.Email != "":
		return "lower(email) = $1", l.Email, true
	}
	return "", "", false
}

type LoginThrottle struct {
	Failures     int
	LastFailedAt time.Time
	BlockedUntil time.Time
}

func (t LoginThrottle) Failed(now time.Time) LoginThrottle {
	if t.LastFailedAt.Before(now.Add(-backoffWindow)) {
		t.Failures = 0
	}
	next := LoginThrottle{Failures: t.Failures + 1, LastFailedAt: now}
	if next.Failures >= backoffThreshold {
		next.BlockedUntil = now.Add(min(time.Second<<min(next.Failures-backoffThreshold, 5), backoffMax))
	}
	return next
}

type UserFilter struct {
	Query  string
	Login  LoginID
	Status string
}

type DueSuspension struct {
	ID    string
	Until time.Time
}

func UserCursor(u User) string {
	return u.CreatedAt.UTC().Format(time.RFC3339Nano) + cursorSeparator + u.ID
}

func ParseUserCursor(cursor string) (time.Time, string, error) {
	if cursor == "" {
		return time.Time{}, "", nil
	}
	created, id, ok := strings.Cut(cursor, cursorSeparator)
	at, err := time.Parse(time.RFC3339Nano, created)
	if !ok || err != nil || id == "" {
		return time.Time{}, "", ErrInvalidCursor
	}
	return at, id, nil
}

func (r *PostgresUserRepository) GetByLogin(ctx context.Context, login LoginID) (User, error) {
	where, value, ok := login.where()
	if !ok {
		return User{}, ErrNotFound
	}
	var out User
	err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE `+where, value), &out)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user by login: %w", err)
	}
	return out, nil
}

func (r *PostgresUserRepository) SetDisplayName(ctx context.Context, userID, name string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET display_name = NULLIF($2, '') WHERE id = $1 AND `+LiveUserSQL+``, userID, name)
	if err != nil {
		return fmt.Errorf("set display name: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresUserRepository) LoginBlockedUntil(ctx context.Context, key []byte) (time.Time, error) {
	var until *time.Time
	err := r.pool.QueryRow(ctx, `SELECT blocked_until FROM login_throttle WHERE identifier_hmac = $1`, key).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && until == nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("read login throttle: %w", err)
	}
	return *until, nil
}

func (r *PostgresUserRepository) RecordLoginFailure(ctx context.Context, key []byte, now time.Time) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO login_throttle AS t (identifier_hmac, failures, last_failed_at) VALUES ($1, 1, $2)
		ON CONFLICT (identifier_hmac) DO UPDATE SET
			failures = CASE WHEN t.last_failed_at < $3 THEN 1 ELSE t.failures + 1 END,
			last_failed_at = GREATEST(t.last_failed_at, $2),
			blocked_until = CASE WHEN t.last_failed_at < $3 OR t.failures + 1 < $4 THEN NULL
				ELSE $2 + LEAST(power(2, LEAST(t.failures + 1 - $4, 5)), $5) * interval '1 second' END`,
		key, now, now.Add(-backoffWindow), backoffThreshold, backoffMax.Seconds())
	if err != nil {
		return fmt.Errorf("record login failure: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) ClearLoginFailures(ctx context.Context, keys ...[]byte) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM login_throttle WHERE identifier_hmac = ANY($1)`, keys); err != nil {
		return fmt.Errorf("clear login failures: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) KnownLoginIP(ctx context.Context, login LoginID, ip string, since time.Time) (bool, error) {
	where, value, ok := login.where()
	if !ok || ip == "" {
		return false, nil
	}
	var known bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM login_history
		WHERE user_id = (SELECT id FROM users WHERE `+where+`) AND success AND ip = $2 AND created_at >= $3)`, value, ip, since).Scan(&known)
	if err != nil {
		return false, fmt.Errorf("look up login address: %w", err)
	}
	return known, nil
}

func (r *PostgresUserRepository) PurgeLoginThrottle(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM login_throttle WHERE identifier_hmac IN (
		SELECT identifier_hmac FROM login_throttle WHERE last_failed_at < $1 ORDER BY last_failed_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("purge login throttle: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

const expiredSuspensionsSQL = `SELECT id, status_until FROM users
		WHERE status = '` + StatusSuspended + `' AND status_until <= $1
		  AND ($2::timestamptz IS NULL OR (status_until, id) > ($2::timestamptz, $3::text))
		ORDER BY status_until, id LIMIT $4`

func ExpiredSuspensionsSQL() string { return expiredSuspensionsSQL }

func (r *PostgresUserRepository) ListExpiredSuspensions(ctx context.Context, now time.Time, after DueSuspension, limit int) ([]DueSuspension, error) {
	rows, err := r.pool.Query(ctx, expiredSuspensionsSQL, now, nullTime(after.Until), after.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("list expired suspensions: %w", err)
	}
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[DueSuspension])
	if err != nil {
		return nil, fmt.Errorf("list expired suspensions: %w", err)
	}
	return due, nil
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && (constraint == "" || pgErr.ConstraintName == constraint)
}
