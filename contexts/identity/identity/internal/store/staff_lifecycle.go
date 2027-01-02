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

const (
	ReasonEmploymentEnded    = "employment_ended"
	ReasonEmploymentRestored = "employment_restored"
)

var (
	ErrStaffState  = errors.New("staff account does not allow this")
	ErrWorkAccount = errors.New("a staff or owner account")

	ErrNotActiveOwner     = errors.New("only an active owner can do this")
	ErrStaffErased        = fmt.Errorf("%w: the account is erased", ErrStaffState)
	ErrStillOwner         = fmt.Errorf("%w: an owner must stop being one first", ErrStaffState)
	ErrEmploymentEnded    = fmt.Errorf("%w: the employment has ended", ErrStaffState)
	ErrEmploymentNotEnded = fmt.Errorf("%w: the employment has not ended", ErrStaffState)
	ErrLastOwner          = fmt.Errorf("%w: no other active owner would be left", ErrStaffState)
	ErrOwnerShops         = fmt.Errorf("%w: a staff account never shops or sells", ErrStaffState)
	ErrOwnerNotEligible   = fmt.Errorf("%w: only an active staff account can become an owner", ErrStaffState)
	ErrOwnPassword        = fmt.Errorf("%w: change your own password instead", ErrStaffState)
)

func (u User) IsOwner() bool { return slices.Contains(u.Roles, authz.RoleAdmin) }

func (u User) IsWorkAccount() bool { return u.IsOwner() || slices.Contains(u.Roles, authz.RoleStaff) }

func (u User) EmploymentEnded() bool {
	return u.Status == StatusBanned && u.StatusReason == ReasonEmploymentEnded
}

func (r *PostgresUserRepository) GetStaff(ctx context.Context, userID string) (StaffMember, error) {
	u, err := r.GetByID(ctx, userID)
	if err != nil {
		return StaffMember{}, err
	}
	if !u.IsWorkAccount() {
		return StaffMember{}, ErrNotFound
	}
	members, err := staffDetails(ctx, r.pool, []User{u})
	if err != nil {
		return StaffMember{}, err
	}
	return members[0], nil
}

func requireActiveOwner(ctx context.Context, tx pgx.Tx, actorID string) error {
	var active bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND $2 = ANY(roles) AND status = $3)`,
		actorID, authz.RoleAdmin, StatusActive).Scan(&active); err != nil {
		return fmt.Errorf("read actor: %w", err)
	}
	if !active {
		return ErrNotActiveOwner
	}
	return nil
}

func lockStaff(ctx context.Context, tx pgx.Tx, userID string) (User, error) {
	var u User
	if err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR UPDATE`, userID), &u); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("lock user: %w", err)
	}
	if !u.IsWorkAccount() {
		return User{}, ErrNotFound
	}
	if u.Status == StatusDeleted {
		return User{}, ErrStaffErased
	}
	return u, nil
}

func refuseWorkAccount(ctx context.Context, tx pgx.Tx, userID string) error {
	var u User
	if err := tx.QueryRow(ctx, `SELECT roles FROM users WHERE id = $1`, userID).Scan(&u.Roles); err != nil {
		return fmt.Errorf("read roles: %w", err)
	}
	if u.IsWorkAccount() {
		return ErrWorkAccount
	}
	return nil
}

func voidAccountMails(ctx context.Context, tx pgx.Tx, userID string) error {
	if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used = true WHERE user_id = $1 AND NOT used`, userID); err != nil {
		return fmt.Errorf("invalidate reset tokens: %w", err)
	}
	for _, purpose := range []string{MailPurposeVerifyEmail, MailPurposeResetPassword} {
		if err := disableMails(ctx, tx, userID, purpose); err != nil {
			return err
		}
	}
	return nil
}

func setOneTimePassword(ctx context.Context, tx pgx.Tx, userID, hash string) (User, error) {
	var u User
	if err := scanUser(tx.QueryRow(ctx, `UPDATE users SET password_hash = $2, must_change_password = true, pending_email = NULL
		WHERE id = $1 RETURNING `+userColumns, userID, hash), &u); err != nil {
		return User{}, fmt.Errorf("set one-time password: %w", err)
	}
	return u, voidAccountMails(ctx, tx, userID)
}

func (r *PostgresUserRepository) EndStaff(ctx context.Context, userID, actorID string, now time.Time, revoke EnqueueFn, changed StatusEnqueueFn,
	inTx func(ctx context.Context, removed []string) error,
) (StaffMember, int, error) {
	var (
		member  StaffMember
		revoked int
		err     error
	)
	for range setGroupsAttempts {
		member, revoked, err = r.endStaffOnce(ctx, userID, actorID, now, revoke, changed, inTx)
		if !errors.Is(err, errGroupsMoved) {
			break
		}
	}
	return member, revoked, err
}

func (r *PostgresUserRepository) endStaffOnce(ctx context.Context, userID, actorID string, now time.Time, revoke EnqueueFn, changed StatusEnqueueFn,
	inTx func(ctx context.Context, removed []string) error,
) (StaffMember, int, error) {
	var before []string
	if err := r.pool.QueryRow(ctx, membershipsOfUserID, userID).Scan(&before); err != nil {
		return StaffMember{}, 0, fmt.Errorf("read memberships: %w", err)
	}
	var (
		member  StaffMember
		revoked int
	)
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockGroups(ctx, tx, before, nil); err != nil {
			return err
		}
		u, err := lockStaff(ctx, tx, userID)
		if err != nil {
			return err
		}
		if u.IsOwner() {
			return ErrStillOwner
		}
		if u.EmploymentEnded() {
			return ErrEmploymentEnded
		}
		var current []string
		if err := tx.QueryRow(ctx, membershipsOfUserID, userID).Scan(&current); err != nil {
			return fmt.Errorf("read memberships: %w", err)
		}
		if !slices.Equal(current, before) {
			return errGroupsMoved
		}
		if _, err := tx.Exec(ctx, `DELETE FROM staff_group_members WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("remove memberships: %w", err)
		}
		after, err := updateUserStatus(ctx, tx, userID, StatusBanned, ReasonEmploymentEnded, time.Time{}, now)
		if err != nil {
			return err
		}
		if err := voidAccountMails(ctx, tx, userID); err != nil {
			return err
		}
		if revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke); err != nil {
			return err
		}
		change := StatusChange{UserID: userID, PreviousStatus: u.Status, Status: StatusBanned, Reason: ReasonEmploymentEnded, ChangedAt: after.StatusChangedAt}
		if err := r.enqueueStatusChanged(ctx, tx, change, changed); err != nil {
			return err
		}
		members, err := staffDetails(ctx, tx, []User{after})
		if err != nil {
			return err
		}
		member = members[0]
		if err := requireActiveOwner(ctx, tx, actorID); err != nil {
			return err
		}
		return inTx(ctx, current)
	})
	if err != nil {
		return StaffMember{}, 0, err
	}
	return member, revoked, nil
}

func (r *PostgresUserRepository) RestoreStaff(ctx context.Context, userID, actorID, passwordHash string, now time.Time, changed StatusEnqueueFn,
	inTx func(context.Context) error,
) (StaffMember, error) {
	var member StaffMember
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		u, err := lockStaff(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !u.EmploymentEnded() {
			return ErrEmploymentNotEnded
		}
		restored, err := updateUserStatus(ctx, tx, userID, StatusActive, ReasonEmploymentRestored, time.Time{}, now)
		if err != nil {
			return err
		}
		after, err := setOneTimePassword(ctx, tx, userID, passwordHash)
		if err != nil {
			return err
		}
		change := StatusChange{UserID: userID, PreviousStatus: u.Status, Status: StatusActive, Reason: ReasonEmploymentRestored, ChangedAt: restored.StatusChangedAt}
		if err := r.enqueueStatusChanged(ctx, tx, change, changed); err != nil {
			return err
		}
		members, err := staffDetails(ctx, tx, []User{after})
		if err != nil {
			return err
		}
		member = members[0]
		if err := requireActiveOwner(ctx, tx, actorID); err != nil {
			return err
		}
		return inTx(ctx)
	})
	if err != nil {
		return StaffMember{}, err
	}
	return member, nil
}

func (r *PostgresUserRepository) ResetStaffPassword(ctx context.Context, userID, actorID, passwordHash string, revoke EnqueueFn,
	inTx func(context.Context) error,
) (int, error) {
	revoked := 0
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		u, err := lockStaff(ctx, tx, userID)
		if err != nil {
			return err
		}
		if u.EmploymentEnded() {
			return ErrEmploymentEnded
		}
		if _, err := setOneTimePassword(ctx, tx, userID, passwordHash); err != nil {
			return err
		}
		if revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke); err != nil {
			return err
		}
		if err := requireActiveOwner(ctx, tx, actorID); err != nil {
			return err
		}
		return inTx(ctx)
	})
	if err != nil {
		return 0, err
	}
	return revoked, nil
}

func (r *PostgresUserRepository) SetOwner(ctx context.Context, userID, actorID string, owner bool, revoke EnqueueFn,
	inTx func(context.Context) error,
) (StaffMember, int, error) {
	var (
		member  StaffMember
		revoked int
	)
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		target, others, err := lockOwnersAnd(ctx, tx, userID, actorID)
		if err != nil {
			return err
		}
		after := target
		switch {
		case owner:
			if err := mayBecomeOwner(ctx, tx, target); err != nil {
				return err
			}
			if !target.IsOwner() {
				after, err = setRoles(ctx, tx, userID, append(slices.Clone(target.Roles), authz.RoleAdmin))
			}
		case target.IsOwner():
			if others == 0 {
				return ErrLastOwner
			}
			if slices.Contains(target.Roles, roleSeller) || slices.Contains(target.Roles, authz.RoleBuyer) {
				return ErrOwnerShops
			}
			if after, err = setRoles(ctx, tx, userID, []string{authz.RoleStaff}); err != nil {
				return err
			}
			revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke)
		}
		if err != nil {
			return err
		}
		members, err := staffDetails(ctx, tx, []User{after})
		if err != nil {
			return err
		}
		member = members[0]
		return inTx(ctx)
	})
	if err != nil {
		return StaffMember{}, 0, err
	}
	return member, revoked, nil
}

func lockOwnersAnd(ctx context.Context, tx pgx.Tx, userID, actorID string) (User, int, error) {
	rows, err := tx.Query(ctx, `SELECT `+userColumns+` FROM users
		WHERE id = $1 OR id = $4 OR ($2 = ANY(roles) AND status = $3 AND erase_after IS NULL)
		ORDER BY id FOR UPDATE`, userID, authz.RoleAdmin, StatusActive, actorID)
	if err != nil {
		return User{}, 0, fmt.Errorf("lock owners: %w", err)
	}
	locked, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := scanUser(row, &u)
		return u, err
	})
	if err != nil {
		return User{}, 0, fmt.Errorf("lock owners: %w", err)
	}
	if err := requireActiveOwner(ctx, tx, actorID); err != nil {
		return User{}, 0, err
	}
	i := slices.IndexFunc(locked, func(u User) bool { return u.ID == userID })
	if i < 0 || !locked[i].IsWorkAccount() {
		return User{}, 0, ErrNotFound
	}
	ids := make([]string, len(locked))
	for j, u := range locked {
		ids[j] = u.ID
	}
	var others int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = ANY($1) AND id <> $2 AND $3 = ANY(roles) AND status = $4 AND erase_after IS NULL`,
		ids, userID, authz.RoleAdmin, StatusActive).Scan(&others); err != nil {
		return User{}, 0, fmt.Errorf("count owners: %w", err)
	}
	return locked[i], others, nil
}

func mayBecomeOwner(ctx context.Context, tx pgx.Tx, u User) error {
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT erase_after IS NOT NULL FROM users WHERE id = $1`, u.ID).Scan(&pending); err != nil {
		return fmt.Errorf("read pending deletion: %w", err)
	}
	if !slices.Contains(u.Roles, authz.RoleStaff) || u.Status != StatusActive || pending ||
		slices.Contains(u.Roles, roleSeller) || slices.Contains(u.Roles, authz.RoleBuyer) {
		return ErrOwnerNotEligible
	}
	return nil
}

func setRoles(ctx context.Context, tx pgx.Tx, userID string, roles []string) (User, error) {
	var u User
	if err := scanUser(tx.QueryRow(ctx, `UPDATE users SET roles = $2 WHERE id = $1 RETURNING `+userColumns, userID, roles), &u); err != nil {
		return User{}, fmt.Errorf("set roles: %w", err)
	}
	return u, nil
}
