package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// PostgresUserRepository is the production store (identity_db, Rule 3).
type PostgresUserRepository struct {
	pool *pgxpool.Pool
	ob   *outbox.Store
}

func NewPostgresUserRepository(pool *pgxpool.Pool) *PostgresUserRepository {
	ob, _ := Outbox(pool)
	return &PostgresUserRepository{pool: pool, ob: ob}
}

const userColumns = `id, username, password_hash, roles, status, COALESCE(status_reason, ''), status_until, status_changed_at, created_at, must_change_password, COALESCE(email, ''), email_verified_at, COALESCE(pending_email, '')`

func scanUser(row pgx.Row, u *User) error {
	var until, changed, verified *time.Time
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Roles, &u.Status, &u.StatusReason, &until, &changed, &u.CreatedAt, &u.MustChangePassword,
		&u.Email, &verified, &u.PendingEmail); err != nil {
		return err
	}
	u.StatusUntil, u.StatusChangedAt, u.EmailVerifiedAt = time.Time{}, time.Time{}, time.Time{}
	if until != nil {
		u.StatusUntil = *until
	}
	if changed != nil {
		u.StatusChangedAt = *changed
	}
	if verified != nil {
		u.EmailVerifiedAt = *verified
	}
	return nil
}

// Create inserts a user, mapping a unique-violation to ErrConflict.
func (r *PostgresUserRepository) Create(ctx context.Context, u User) (User, error) {
	const q = `INSERT INTO users (id, username, password_hash, roles, must_change_password)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ` + userColumns
	var out User
	err := scanUser(r.pool.QueryRow(ctx, q, u.ID, u.Username, u.PasswordHash, u.Roles, u.MustChangePassword), &out)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return User{}, ErrConflict
		}
		return User{}, fmt.Errorf("create user %q: %w", u.Username, err)
	}
	return out, nil
}

// CreateRegistered inserts a user and its UserRegistered outbox row in one
// transaction; a unique violation maps to ErrConflict and writes no row.
func (r *PostgresUserRepository) CreateRegistered(ctx context.Context, u User, referralCode string, enqueue RegisteredEnqueueFn) (User, error) {
	return r.CreateRegisteredWithConsents(ctx, u, referralCode, nil, enqueue)
}

// CreateRegisteredWithConsents inserts a user, its consent rows and its UserRegistered outbox row in one
// transaction; a unique violation maps to ErrConflict and writes no row.
func (r *PostgresUserRepository) CreateRegisteredWithConsents(ctx context.Context, u User, referralCode string, consents []ConsentInput, enqueue RegisteredEnqueueFn) (User, error) {
	return r.createRegistered(ctx, u, referralCode, consents, enqueue, nil)
}

func (r *PostgresUserRepository) CreateRegisteredWithMail(ctx context.Context, u User, referralCode string, consents []ConsentInput, enqueue RegisteredEnqueueFn, mail NewAccountMail) (User, error) {
	return r.createRegistered(ctx, u, referralCode, consents, enqueue, &mail)
}

func (r *PostgresUserRepository) createRegistered(ctx context.Context, u User, referralCode string, consents []ConsentInput, enqueue RegisteredEnqueueFn, mail *NewAccountMail) (User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const q = `INSERT INTO users (id, username, password_hash, roles, pending_email)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		RETURNING ` + userColumns
	var out User
	if err := scanUser(tx.QueryRow(ctx, q, u.ID, u.Username, u.PasswordHash, u.Roles, u.PendingEmail), &out); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrConflict
		}
		return User{}, fmt.Errorf("create user %q: %w", u.Username, err)
	}
	row, err := enqueue(Registration{UserID: out.ID, ReferralCode: referralCode, RegisteredAt: out.CreatedAt})
	if err != nil {
		return User{}, fmt.Errorf("build registered event: %w", err)
	}
	if err := enqueueTx(ctx, r.ob, tx, row); err != nil {
		return User{}, err
	}
	if err := insertConsents(ctx, tx, out.ID, consents); err != nil {
		return User{}, err
	}
	if mail != nil {
		if err := r.replaceVerifyMail(ctx, tx, out.ID, *mail); err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit tx: %w", err)
	}
	return out, nil
}

// GetByUsername loads a user by username, mapping a miss to ErrNotFound.
func (r *PostgresUserRepository) GetByUsername(ctx context.Context, username string) (User, error) {
	const q = `SELECT ` + userColumns + ` FROM users WHERE username = $1`
	var out User
	err := scanUser(r.pool.QueryRow(ctx, q, username), &out)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("get user %q: %w", username, err)
	}
	return out, nil
}

// GetByID loads a user by id, mapping a miss to ErrNotFound.
func (r *PostgresUserRepository) GetByID(ctx context.Context, id string) (User, error) {
	const q = `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	var out User
	err := scanUser(r.pool.QueryRow(ctx, q, id), &out)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("get user by id %q: %w", id, err)
	}
	return out, nil
}

// GetByIDs loads the users with the given ids in one query. Unknown ids are
// omitted. Only id and username are selected: this backs the public-profile
// lookup and must not read credentials.
func (r *PostgresUserRepository) GetByIDs(ctx context.Context, ids []string) ([]User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const q = `SELECT id, username FROM users WHERE id = ANY($1)`
	rows, err := r.pool.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("get users by ids: %w", err)
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdatePassword updates user password hash.
func (r *PostgresUserRepository) UpdatePassword(ctx context.Context, userID, checkedHash, newPasswordHash, keepSessionID string, revoke EnqueueFn) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockUserWithPassword(ctx, tx, userID, checkedHash); err != nil {
		return err
	}
	if err := r.applyPassword(ctx, tx, userID, newPasswordHash, keepSessionID, revoke); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func lockUser(ctx context.Context, tx pgx.Tx, userID string) error {
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND status <> 'deleted' FOR UPDATE`, userID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lock user: %w", err)
	}
	return nil
}

func lockUserWithPassword(ctx context.Context, tx pgx.Tx, userID, checkedHash string) error {
	var current string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1 AND status <> 'deleted' FOR UPDATE`, userID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lock user: %w", err)
	}
	if current != checkedHash {
		return ErrPasswordChanged
	}
	return nil
}

func shareUser(ctx context.Context, tx pgx.Tx, userID string) error {
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND status <> 'deleted' FOR KEY SHARE`, userID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("share user: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) applyPassword(ctx context.Context, tx pgx.Tx, userID, newPasswordHash, keepSessionID string, revoke EnqueueFn) error {
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, must_change_password = false, pending_email = NULL WHERE id = $1`, userID, newPasswordHash); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if err := disableMails(ctx, tx, userID, MailPurposeVerifyEmail); err != nil {
		return err
	}
	_, err := r.revokeSessions(ctx, tx, userID, keepSessionID, revoke)
	return err
}

func (r *PostgresUserRepository) revokeSessions(ctx context.Context, tx pgx.Tx, userID, keepSessionID string, revoke EnqueueFn) (int, error) {
	const rev = `UPDATE sessions SET revoked = true, revoked_at = now(), refresh_hash = NULL, prev_refresh_hash = NULL
		WHERE user_id = $1 AND id <> $2 AND NOT revoked RETURNING ` + sessionColumns
	rows, err := tx.Query(ctx, rev, userID, keepSessionID)
	if err != nil {
		return 0, fmt.Errorf("revoke sessions: %w", err)
	}
	var sessions []Session
	for rows.Next() {
		var s Session
		if err := scanSession(rows, &s); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("revoke sessions: %w", err)
	}
	return len(sessions), r.enqueueRevoked(ctx, tx, sessions, revoke)
}

func (r *PostgresUserRepository) enqueueRevoked(ctx context.Context, tx pgx.Tx, sessions []Session, revoke EnqueueFn) error {
	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].CreatedAt.Equal(sessions[j].CreatedAt) {
			return sessions[i].CreatedAt.Before(sessions[j].CreatedAt)
		}
		return sessions[i].ID < sessions[j].ID
	})
	for _, s := range sessions {
		row, err := revoke(s)
		if err != nil {
			return fmt.Errorf("build revoke event: %w", err)
		}
		if err := enqueueTx(ctx, r.ob, tx, row); err != nil {
			return err
		}
	}
	return nil
}

func (r *PostgresUserRepository) ResetPassword(ctx context.Context, tokenHash, newPasswordHash string, now time.Time, revoke EnqueueFn) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM password_reset_tokens WHERE token_hash = $1`, tokenHash).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTokenNotFound
		}
		return fmt.Errorf("read reset token: %w", err)
	}
	if err := lockUser(ctx, tx, userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrTokenNotFound
		}
		return err
	}
	var claimed string
	err = tx.QueryRow(ctx, `UPDATE password_reset_tokens SET used = true
		WHERE token_hash = $1 AND NOT used AND expires_at >= $2 RETURNING user_id`, tokenHash, now).Scan(&claimed)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("claim reset token: %w", err)
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT used FROM password_reset_tokens WHERE token_hash = $1`, tokenHash).Scan(&used); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrTokenNotFound
			}
			return fmt.Errorf("read reset token: %w", err)
		}
		if used {
			return ErrTokenAlreadyUsed
		}
		return ErrTokenExpired
	}
	if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used = true WHERE user_id = $1 AND NOT used`, userID); err != nil {
		return fmt.Errorf("invalidate other reset tokens: %w", err)
	}
	if err := disableMails(ctx, tx, userID, MailPurposeResetPassword); err != nil {
		return err
	}
	if err := r.applyPassword(ctx, tx, userID, newPasswordHash, "", revoke); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// CreateResetToken inserts a password reset token.
func (r *PostgresUserRepository) CreateResetToken(ctx context.Context, token PasswordResetToken) error {
	const q = `INSERT INTO password_reset_tokens (token_hash, user_id, expires_at, used, created_at)
		VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5, '0001-01-01 00:00:00+00'::timestamptz), now()))`
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := shareUser(ctx, tx, token.UserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, q, token.TokenHash, token.UserID, token.ExpiresAt, token.Used, token.CreatedAt); err != nil {
			return fmt.Errorf("create reset token: %w", err)
		}
		return nil
	})
}

// GetResetToken retrieves a password reset token by its hash.
func (r *PostgresUserRepository) GetResetToken(ctx context.Context, tokenHash string) (PasswordResetToken, error) {
	const q = `SELECT token_hash, user_id, expires_at, used, created_at FROM password_reset_tokens WHERE token_hash = $1`
	var out PasswordResetToken
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&out.TokenHash, &out.UserID, &out.ExpiresAt, &out.Used, &out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PasswordResetToken{}, ErrTokenNotFound
		}
		return PasswordResetToken{}, fmt.Errorf("get reset token: %w", err)
	}
	return out, nil
}

// ListUsers matches id exactly or username by literal prefix (starts_with, so LIKE
// wildcards in the query are inert), ordered by username in byte order. The
// cursor is the last username of the previous page.
func (r *PostgresUserRepository) ListUsers(ctx context.Context, query, status, cursor string, limit int) ([]User, string, error) {
	limit = clampListLimit(limit)
	const q = `SELECT ` + userColumns + ` FROM users
		WHERE ($1 = '' OR id = $1 OR starts_with(username, $1))
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR username COLLATE "C" > $3 COLLATE "C")
		ORDER BY username COLLATE "C"
		LIMIT $4`
	rows, err := r.pool.Query(ctx, q, query, status, cursor, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := scanUser(rows, &u); err != nil {
			return nil, "", fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(out) > limit {
		return out[:limit], out[limit-1].Username, nil
	}
	return out, "", nil
}

// SetStatus changes the user's status in one transaction: lock the user row, revoke
// every live session (non-active targets) with one revoke event each, update the
// user, then enqueue the status event last.
func (r *PostgresUserRepository) SetStatus(ctx context.Context, userID, status, reason string, until, now time.Time, revoke EnqueueFn, changed StatusEnqueueFn) (StatusResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StatusResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	prev, err := lockUserStatus(ctx, tx, userID)
	if err != nil {
		return StatusResult{}, err
	}
	if prev == StatusDeleted {
		return StatusResult{}, ErrUserErased
	}
	revoked := 0
	if status != StatusActive {
		if revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke); err != nil {
			return StatusResult{}, err
		}
	}
	u, err := updateUserStatus(ctx, tx, userID, status, reason, until, now)
	if err != nil {
		return StatusResult{}, err
	}
	change := StatusChange{UserID: userID, PreviousStatus: prev, Status: status, Reason: reason, Until: until, ChangedAt: now}
	if err := r.enqueueStatusChanged(ctx, tx, change, changed); err != nil {
		return StatusResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StatusResult{}, fmt.Errorf("commit tx: %w", err)
	}
	return StatusResult{User: u, SessionsRevoked: revoked}, nil
}

func lockUserStatus(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("lock user %q: %w", userID, err)
	}
	return status, nil
}

func updateUserStatus(ctx context.Context, tx pgx.Tx, userID, status, reason string, until, now time.Time) (User, error) {
	const upd = `UPDATE users SET status = $2, status_reason = NULLIF($3, ''), status_until = $4, status_changed_at = $5
		WHERE id = $1 RETURNING ` + userColumns
	var u User
	if err := scanUser(tx.QueryRow(ctx, upd, userID, status, reason, nullTime(until), now), &u); err != nil {
		return User{}, fmt.Errorf("update user status: %w", err)
	}
	return u, nil
}

func (r *PostgresUserRepository) enqueueStatusChanged(ctx context.Context, tx pgx.Tx, change StatusChange, changed StatusEnqueueFn) error {
	row, err := changed(change)
	if err != nil {
		return fmt.Errorf("build status event: %w", err)
	}
	return enqueueTx(ctx, r.ob, tx, row)
}

// LiftExpiredSuspension atomically returns an expired suspension to active. The
// conditional UPDATE serialises concurrent callers: only one sees the row.
func (r *PostgresUserRepository) LiftExpiredSuspension(ctx context.Context, userID string, now time.Time, changed StatusEnqueueFn) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const upd = `UPDATE users SET status = 'active', status_reason = NULL, status_until = NULL, status_changed_at = $2
		WHERE id = $1 AND status = 'suspended' AND status_until IS NOT NULL AND status_until <= $2
		RETURNING id`
	var id string
	if err := tx.QueryRow(ctx, upd, userID, now).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("lift suspension: %w", err)
	}
	row, err := changed(StatusChange{UserID: userID, PreviousStatus: StatusSuspended, Status: StatusActive, ChangedAt: now})
	if err != nil {
		return false, fmt.Errorf("build status event: %w", err)
	}
	if err := enqueueTx(ctx, r.ob, tx, row); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit tx: %w", err)
	}
	return true, nil
}

var _ UserRepository = (*PostgresUserRepository)(nil)
