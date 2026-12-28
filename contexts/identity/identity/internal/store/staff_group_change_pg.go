package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type GroupAuditFn func(ctx context.Context, added, removed []string, members int) error

type lockedGroup struct {
	group       StaffGroup
	permissions []string
	members     []string
}

func lockGroupAndMembers(ctx context.Context, tx pgx.Tx, id string) (lockedGroup, error) {
	var out lockedGroup
	err := tx.QueryRow(ctx, `SELECT id, created_by, created_at FROM staff_groups WHERE id = $1 AND archived_at IS NULL FOR UPDATE`, id).
		Scan(&out.group.ID, &out.group.CreatedBy, &out.group.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedGroup{}, ErrNotFound
	}
	if err != nil {
		return lockedGroup{}, fmt.Errorf("lock group: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM staff_group_permissions WHERE group_id = $1 ORDER BY permission)`, id).
		Scan(&out.permissions); err != nil {
		return lockedGroup{}, fmt.Errorf("read group permissions: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT id FROM users WHERE id IN (SELECT user_id FROM staff_group_members WHERE group_id = $1) ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return lockedGroup{}, fmt.Errorf("lock members: %w", err)
	}
	if out.members, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return lockedGroup{}, fmt.Errorf("lock members: %w", err)
	}
	return out, nil
}

func (r *PostgresUserRepository) revokeMembers(ctx context.Context, tx pgx.Tx, members []string, revoke EnqueueFn) (int, error) {
	total := 0
	for _, userID := range members {
		n, err := r.revokeSessions(ctx, tx, userID, "", revoke)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func (r *PostgresUserRepository) UpdateStaffGroup(ctx context.Context, g StaffGroup, actorID string, revoke EnqueueFn, inTx GroupAuditFn) (StaffGroup, int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StaffGroup{}, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	locked, err := lockGroupAndMembers(ctx, tx, g.ID)
	if err != nil {
		return StaffGroup{}, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE staff_groups SET name = $2, description = $3 WHERE id = $1`, g.ID, g.Name, g.Description); err != nil {
		if isUniqueViolation(err, groupNameIndex) {
			return StaffGroup{}, 0, ErrGroupNameTaken
		}
		return StaffGroup{}, 0, fmt.Errorf("update group: %w", err)
	}
	added := without(g.Permissions, locked.permissions)
	removed := without(locked.permissions, g.Permissions)
	if _, err := tx.Exec(ctx, `DELETE FROM staff_group_permissions WHERE group_id = $1 AND permission = ANY($2)`, g.ID, removed); err != nil {
		return StaffGroup{}, 0, fmt.Errorf("remove group permissions: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO staff_group_permissions (group_id, permission) SELECT $1, unnest($2::text[])`, g.ID, added); err != nil {
		return StaffGroup{}, 0, fmt.Errorf("add group permissions: %w", err)
	}
	revoked := 0
	if len(removed) > 0 {
		if revoked, err = r.revokeMembers(ctx, tx, locked.members, revoke); err != nil {
			return StaffGroup{}, 0, err
		}
	}
	if err := requireActiveOwner(ctx, tx, actorID); err != nil {
		return StaffGroup{}, 0, err
	}
	if err := inTx(ctx, added, removed, len(locked.members)); err != nil {
		return StaffGroup{}, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StaffGroup{}, 0, fmt.Errorf("commit tx: %w", err)
	}
	out := locked.group
	out.Name, out.Description, out.MemberCount = g.Name, g.Description, len(locked.members)
	out.Permissions = slices.Sorted(slices.Values(g.Permissions))
	return out, revoked, nil
}

func (r *PostgresUserRepository) ArchiveStaffGroup(ctx context.Context, id, actorID string, now time.Time, revoke EnqueueFn, inTx GroupAuditFn) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	locked, err := lockGroupAndMembers(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE staff_groups SET archived_at = $2 WHERE id = $1`, id, now); err != nil {
		return 0, fmt.Errorf("archive group: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM staff_group_members WHERE group_id = $1`, id); err != nil {
		return 0, fmt.Errorf("remove memberships: %w", err)
	}
	revoked, err := r.revokeMembers(ctx, tx, locked.members, revoke)
	if err != nil {
		return 0, err
	}
	if err := requireActiveOwner(ctx, tx, actorID); err != nil {
		return 0, err
	}
	if err := inTx(ctx, nil, locked.permissions, len(locked.members)); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit tx: %w", err)
	}
	return revoked, nil
}
