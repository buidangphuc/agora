package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

var (
	ErrGroupNameTaken = errors.New("group name taken")
	ErrUnknownGroup   = errors.New("unknown or archived group")
	errGroupsMoved    = errors.New("memberships changed while locking")
)

const (
	groupNameIndex      = "staff_groups_name_idx"
	setGroupsAttempts   = 5
	membershipsOfUserID = `SELECT ARRAY(SELECT group_id FROM staff_group_members WHERE user_id = $1 ORDER BY group_id)`
)

type StaffGroup struct {
	ID          string
	Name        string
	Description string
	Permissions []string
	MemberCount int
	CreatedBy   string
	CreatedAt   time.Time
}

type StaffGroupRef struct {
	ID   string
	Name string
}

type StaffMember struct {
	User        User
	Groups      []StaffGroupRef
	LastLoginAt time.Time
}

func (r *PostgresUserRepository) CreateStaffGroup(ctx context.Context, g StaffGroup, inTx func(context.Context) error) (StaffGroup, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StaffGroup{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `INSERT INTO staff_groups (id, name, description, created_by, created_at) VALUES ($1, $2, $3, $4, $5)`,
		g.ID, g.Name, g.Description, g.CreatedBy, g.CreatedAt); err != nil {
		if isUniqueViolation(err, groupNameIndex) {
			return StaffGroup{}, ErrGroupNameTaken
		}
		return StaffGroup{}, fmt.Errorf("create group: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO staff_group_permissions (group_id, permission) SELECT $1, unnest($2::text[])`, g.ID, g.Permissions); err != nil {
		return StaffGroup{}, fmt.Errorf("create group permissions: %w", err)
	}
	if err := requireActiveOwner(ctx, tx, g.CreatedBy); err != nil {
		return StaffGroup{}, err
	}
	if err := inTx(ctx); err != nil {
		return StaffGroup{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StaffGroup{}, fmt.Errorf("commit tx: %w", err)
	}
	return g, nil
}

func (r *PostgresUserRepository) ListStaffGroups(ctx context.Context) ([]StaffGroup, error) {
	rows, err := r.pool.Query(ctx, `SELECT g.id, g.name, g.description, g.created_by, g.created_at,
		ARRAY(SELECT permission FROM staff_group_permissions p WHERE p.group_id = g.id ORDER BY permission),
		(SELECT count(*) FROM staff_group_members m WHERE m.group_id = g.id)
		FROM staff_groups g WHERE g.archived_at IS NULL ORDER BY lower(g.name), g.id`)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (StaffGroup, error) {
		var g StaffGroup
		err := row.Scan(&g.ID, &g.Name, &g.Description, &g.CreatedBy, &g.CreatedAt, &g.Permissions, &g.MemberCount)
		return g, err
	})
}

func lockGroups(ctx context.Context, tx pgx.Tx, all, mustBeInUse []string) error {
	rows, err := tx.Query(ctx, `SELECT id, archived_at IS NULL FROM staff_groups WHERE id = ANY($1) ORDER BY id FOR SHARE`, all)
	if err != nil {
		return fmt.Errorf("lock groups: %w", err)
	}
	inUse := map[string]bool{}
	var id string
	var live bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &live}, func() error { inUse[id] = live; return nil }); err != nil {
		return fmt.Errorf("lock groups: %w", err)
	}
	for _, id := range mustBeInUse {
		if !inUse[id] {
			return ErrUnknownGroup
		}
	}
	return nil
}

func addMemberships(ctx context.Context, tx pgx.Tx, userID string, groupIDs []string, actor string, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO staff_group_members (group_id, user_id, added_by, added_at) SELECT unnest($1::text[]), $2, $3, $4`,
		groupIDs, userID, actor, now); err != nil {
		return fmt.Errorf("add memberships: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) CreateStaff(ctx context.Context, u User, groupIDs []string, actor string, now time.Time, inTx func(context.Context) error) (StaffMember, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StaffMember{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockGroups(ctx, tx, groupIDs, groupIDs); err != nil {
		return StaffMember{}, err
	}
	const q = `INSERT INTO users (id, phone, display_name, password_hash, roles, must_change_password, email, email_verified_at)
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), $4, $5, $6, NULLIF($7, ''), $8)
		RETURNING ` + userColumns
	var out User
	if err := scanUser(tx.QueryRow(ctx, q, u.ID, u.Phone, u.DisplayName, u.PasswordHash, u.Roles, u.MustChangePassword, u.Email, nullTime(u.EmailVerifiedAt)), &out); err != nil {
		if isUniqueViolation(err, "") {
			return StaffMember{}, ErrConflict
		}
		return StaffMember{}, fmt.Errorf("create staff: %w", err)
	}
	if err := addMemberships(ctx, tx, out.ID, groupIDs, actor, now); err != nil {
		return StaffMember{}, err
	}
	members, err := staffDetails(ctx, tx, []User{out})
	if err != nil {
		return StaffMember{}, err
	}
	if err := requireActiveOwner(ctx, tx, actor); err != nil {
		return StaffMember{}, err
	}
	if err := inTx(ctx); err != nil {
		return StaffMember{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StaffMember{}, fmt.Errorf("commit tx: %w", err)
	}
	return members[0], nil
}

// SetStaffGroups locks the groups by id and then the user row; the old groups are read before
// the locks, so a change in between restarts the transaction.
func (r *PostgresUserRepository) SetStaffGroups(ctx context.Context, userID string, groupIDs []string, actor string, now time.Time,
	revoke EnqueueFn, inTx func(ctx context.Context, added, removed []string) error,
) (StaffMember, int, error) {
	var (
		member  StaffMember
		revoked int
		err     error
	)
	for range setGroupsAttempts {
		member, revoked, err = r.setStaffGroupsOnce(ctx, userID, groupIDs, actor, now, revoke, inTx)
		if !errors.Is(err, errGroupsMoved) {
			break
		}
	}
	return member, revoked, err
}

func (r *PostgresUserRepository) setStaffGroupsOnce(ctx context.Context, userID string, groupIDs []string, actor string, now time.Time,
	revoke EnqueueFn, inTx func(ctx context.Context, added, removed []string) error,
) (StaffMember, int, error) {
	var before []string
	if err := r.pool.QueryRow(ctx, membershipsOfUserID, userID).Scan(&before); err != nil {
		return StaffMember{}, 0, fmt.Errorf("read memberships: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StaffMember{}, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockGroups(ctx, tx, append(slices.Clone(before), groupIDs...), groupIDs); err != nil {
		return StaffMember{}, 0, err
	}
	var u User
	if err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR UPDATE`, userID), &u); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StaffMember{}, 0, ErrNotFound
		}
		return StaffMember{}, 0, fmt.Errorf("lock user: %w", err)
	}
	if !slices.Contains(u.Roles, authz.RoleStaff) {
		return StaffMember{}, 0, ErrNotFound
	}
	if u.EmploymentEnded() {
		return StaffMember{}, 0, fmt.Errorf("%w: the employment has ended", ErrStaffState)
	}
	var current []string
	if err := tx.QueryRow(ctx, membershipsOfUserID, userID).Scan(&current); err != nil {
		return StaffMember{}, 0, fmt.Errorf("read memberships: %w", err)
	}
	if !slices.Equal(current, before) {
		return StaffMember{}, 0, errGroupsMoved
	}
	added := without(groupIDs, current)
	removed := without(current, groupIDs)
	if _, err := tx.Exec(ctx, `DELETE FROM staff_group_members WHERE user_id = $1 AND group_id = ANY($2)`, userID, removed); err != nil {
		return StaffMember{}, 0, fmt.Errorf("remove memberships: %w", err)
	}
	if err := addMemberships(ctx, tx, userID, added, actor, now); err != nil {
		return StaffMember{}, 0, err
	}
	revoked := 0
	if len(removed) > 0 {
		if revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke); err != nil {
			return StaffMember{}, 0, err
		}
	}
	members, err := staffDetails(ctx, tx, []User{u})
	if err != nil {
		return StaffMember{}, 0, err
	}
	if err := requireActiveOwner(ctx, tx, actor); err != nil {
		return StaffMember{}, 0, err
	}
	if err := inTx(ctx, added, removed); err != nil {
		return StaffMember{}, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StaffMember{}, 0, fmt.Errorf("commit tx: %w", err)
	}
	return members[0], revoked, nil
}

func without(ids, drop []string) []string {
	out := []string{}
	for _, id := range ids {
		if !slices.Contains(drop, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func (r *PostgresUserRepository) ListStaff(ctx context.Context, cursor string, limit int) ([]StaffMember, string, error) {
	limit = clampListLimit(limit)
	createdAt, id, err := ParseUserCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+userColumns+` FROM users
		WHERE roles && $1::text[] AND ($2::timestamptz IS NULL OR (created_at, id) < ($2::timestamptz, $3::text))
		ORDER BY created_at DESC, id DESC LIMIT $4`, []string{authz.RoleStaff, authz.RoleAdmin}, nullTime(createdAt), id, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list staff: %w", err)
	}
	users, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := scanUser(row, &u)
		return u, err
	})
	if err != nil {
		return nil, "", fmt.Errorf("list staff: %w", err)
	}
	next := ""
	if len(users) > limit {
		users = users[:limit]
		next = UserCursor(users[limit-1])
	}
	members, err := staffDetails(ctx, r.pool, users)
	if err != nil {
		return nil, "", err
	}
	return members, next, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func staffDetails(ctx context.Context, q querier, users []User) ([]StaffMember, error) {
	ids := make([]string, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	rows, err := q.Query(ctx, `SELECT m.user_id, g.id, g.name FROM staff_group_members m
		JOIN staff_groups g ON g.id = m.group_id AND g.archived_at IS NULL
		WHERE m.user_id = ANY($1) ORDER BY lower(g.name), g.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read staff groups: %w", err)
	}
	groups := map[string][]StaffGroupRef{}
	var userID string
	var ref StaffGroupRef
	if _, err := pgx.ForEachRow(rows, []any{&userID, &ref.ID, &ref.Name}, func() error {
		groups[userID] = append(groups[userID], ref)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read staff groups: %w", err)
	}
	rows, err = q.Query(ctx, `SELECT user_id, max(created_at) FROM login_history WHERE user_id = ANY($1) AND success GROUP BY user_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read last logins: %w", err)
	}
	logins := map[string]time.Time{}
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&userID, &at}, func() error { logins[userID] = at; return nil }); err != nil {
		return nil, fmt.Errorf("read last logins: %w", err)
	}
	out := make([]StaffMember, len(users))
	for i, u := range users {
		out[i] = StaffMember{User: u, Groups: groups[u.ID], LastLoginAt: logins[u.ID]}
	}
	return out, nil
}
