package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

const (
	StatusDeleted = "deleted"
	LiveUserSQL   = "status <> '" + StatusDeleted + "'"
)

var (
	ErrNoPendingDeletion = errors.New("no pending account deletion")
	ErrUserErased        = errors.New("account erased")
)

type DeletionSchedule struct {
	RequestedAt     time.Time
	EraseAfter      time.Time
	Created         bool
	SessionsRevoked int
}

type Erasure struct {
	UserID   string
	Roles    []string
	ErasedAt time.Time
}

type ErasedEnqueueFn func(Erasure) (OutboxRow, error)

type ErasureResult struct {
	Erased  int
	Failed  int
	Skipped int
	Blocked int
}

type DueCursor struct {
	EraseAfter time.Time
	ID         string
}

type DueErasure struct {
	ID         string
	EraseAfter time.Time
}

func (r *PostgresUserRepository) ScheduleDeletion(ctx context.Context, userID, checkedHash, keepSessionID string, now time.Time, window time.Duration, revoke EnqueueFn) (DeletionSchedule, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return DeletionSchedule{}, fmt.Errorf("begin schedule deletion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockUserWithPassword(ctx, tx, userID, checkedHash); err != nil {
		return DeletionSchedule{}, err
	}
	if err := refuseWorkAccount(ctx, tx, userID); err != nil {
		return DeletionSchedule{}, err
	}
	var requested, erase *time.Time
	if err := tx.QueryRow(ctx, `SELECT deletion_requested_at, erase_after FROM users WHERE id = $1`, userID).Scan(&requested, &erase); err != nil {
		return DeletionSchedule{}, fmt.Errorf("read pending deletion: %w", err)
	}
	if requested != nil && erase != nil {
		return DeletionSchedule{RequestedAt: *requested, EraseAfter: *erase}, nil
	}

	eraseAfter := now.Add(window)
	if _, err := tx.Exec(ctx, `UPDATE users SET deletion_requested_at = $2, erase_after = $3 WHERE id = $1`, userID, now, eraseAfter); err != nil {
		return DeletionSchedule{}, fmt.Errorf("schedule deletion: %w", err)
	}
	revoked, err := r.revokeSessions(ctx, tx, userID, keepSessionID, revoke)
	if err != nil {
		return DeletionSchedule{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeletionSchedule{}, fmt.Errorf("commit schedule deletion: %w", err)
	}
	return DeletionSchedule{RequestedAt: now, EraseAfter: eraseAfter, Created: true, SessionsRevoked: revoked}, nil
}

func (r *PostgresUserRepository) CancelDeletion(ctx context.Context, userID string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET deletion_requested_at = NULL, erase_after = NULL
		WHERE id = $1 AND erase_after IS NOT NULL AND `+LiveUserSQL+``, userID)
	if err != nil {
		return fmt.Errorf("cancel deletion: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoPendingDeletion
	}
	return nil
}

func (r *PostgresUserRepository) ListDueErasures(ctx context.Context, now time.Time, after DueCursor, limit int) ([]DueErasure, error) {
	var afterAt *time.Time
	if !after.EraseAfter.IsZero() {
		afterAt = &after.EraseAfter
	}
	rows, err := r.pool.Query(ctx, `SELECT id, erase_after FROM users
		WHERE erase_after IS NOT NULL AND erase_after <= $1 AND `+LiveUserSQL+`
		  AND ($2::timestamptz IS NULL OR (erase_after, id) > ($2::timestamptz, $3::text))
		ORDER BY erase_after, id LIMIT $4`, now, afterAt, after.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("list due erasures: %w", err)
	}
	defer rows.Close()
	var out []DueErasure
	for rows.Next() {
		var d DueErasure
		if err := rows.Scan(&d.ID, &d.EraseAfter); err != nil {
			return nil, fmt.Errorf("scan due erasure: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list due erasures: %w", err)
	}
	return out, nil
}

func (r *PostgresUserRepository) EraseOne(ctx context.Context, id string, now time.Time, revoke EnqueueFn, enqueue ErasedEnqueueFn) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var roles []string
	err = tx.QueryRow(ctx, `SELECT roles FROM users u
		WHERE id = $1 AND erase_after IS NOT NULL AND erase_after <= $2 AND `+LiveUserSQL+`
		  AND (NOT ($3 = ANY(u.roles)) OR EXISTS (SELECT 1 FROM users o
		    WHERE o.id <> u.id AND $3 = ANY(o.roles) AND o.status = $4 AND o.erase_after IS NULL))
		FOR UPDATE SKIP LOCKED`, id, now, authz.RoleAdmin, StatusActive).Scan(&roles)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}

	if _, err := r.revokeSessions(ctx, tx, id, "", revoke); err != nil {
		return false, err
	}

	for _, tbl := range []string{"user_addresses", "sessions", "login_history", "handoff_codes", "password_reset_tokens", "account_mails", "staff_group_members"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+tbl+` WHERE user_id = $1`, id); err != nil {
			return false, fmt.Errorf("erase %s: %w", tbl, err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET
			phone = NULL, display_name = NULL,
			password_hash = '', status = $2, roles = '{}',
			status_reason = NULL, status_until = NULL,
			deletion_requested_at = NULL, erase_after = NULL,
			email = NULL, email_verified_at = NULL, pending_email = NULL
		WHERE id = $1`, id, StatusDeleted); err != nil {
		return false, fmt.Errorf("anonymise user: %w", err)
	}
	row, err := enqueue(Erasure{UserID: id, Roles: roles, ErasedAt: now})
	if err != nil {
		return false, err
	}
	if err := enqueueTx(ctx, r.ob, tx, row); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
