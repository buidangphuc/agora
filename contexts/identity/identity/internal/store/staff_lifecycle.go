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
		return User{}, fmt.Errorf("%w: the account is erased", ErrStaffState)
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

func (r *PostgresUserRepository) EndStaff(ctx context.Context, userID string, now time.Time, revoke EnqueueFn, changed StatusEnqueueFn,
	inTx func(ctx context.Context, removed []string) error,
) (StaffMember, int, error) {
	var (
		member  StaffMember
		revoked int
		err     error
	)
	for range setGroupsAttempts {
		member, revoked, err = r.endStaffOnce(ctx, userID, now, revoke, changed, inTx)
		if !errors.Is(err, errGroupsMoved) {
			break
		}
	}
	return member, revoked, err
}

func (r *PostgresUserRepository) endStaffOnce(ctx context.Context, userID string, now time.Time, revoke EnqueueFn, changed StatusEnqueueFn,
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
			return fmt.Errorf("%w: an owner must stop being one first", ErrStaffState)
		}
		if u.EmploymentEnded() {
			return fmt.Errorf("%w: the employment has ended", ErrStaffState)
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
		change := StatusChange{UserID: userID, PreviousStatus: u.Status, Status: StatusBanned, Reason: ReasonEmploymentEnded, ChangedAt: now}
		if err := r.enqueueStatusChanged(ctx, tx, change, changed); err != nil {
			return err
		}
		members, err := staffDetails(ctx, tx, []User{after})
		if err != nil {
			return err
		}
		member = members[0]
		return inTx(ctx, current)
	})
	if err != nil {
		return StaffMember{}, 0, err
	}
	return member, revoked, nil
}

func (r *PostgresUserRepository) RestoreStaff(ctx context.Context, userID, passwordHash string, now time.Time, changed StatusEnqueueFn,
	inTx func(context.Context) error,
) (StaffMember, error) {
	var member StaffMember
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		u, err := lockStaff(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !u.EmploymentEnded() {
			return fmt.Errorf("%w: the employment has not ended", ErrStaffState)
		}
		if _, err := updateUserStatus(ctx, tx, userID, StatusActive, ReasonEmploymentRestored, time.Time{}, now); err != nil {
			return err
		}
		after, err := setOneTimePassword(ctx, tx, userID, passwordHash)
		if err != nil {
			return err
		}
		change := StatusChange{UserID: userID, PreviousStatus: u.Status, Status: StatusActive, Reason: ReasonEmploymentRestored, ChangedAt: now}
		if err := r.enqueueStatusChanged(ctx, tx, change, changed); err != nil {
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
		return StaffMember{}, err
	}
	return member, nil
}

func (r *PostgresUserRepository) ResetStaffPassword(ctx context.Context, userID, passwordHash string, revoke EnqueueFn,
	inTx func(context.Context) error,
) (int, error) {
	revoked := 0
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		u, err := lockStaff(ctx, tx, userID)
		if err != nil {
			return err
		}
		if u.EmploymentEnded() {
			return fmt.Errorf("%w: the employment has ended", ErrStaffState)
		}
		if _, err := setOneTimePassword(ctx, tx, userID, passwordHash); err != nil {
			return err
		}
		if revoked, err = r.revokeSessions(ctx, tx, userID, "", revoke); err != nil {
			return err
		}
		return inTx(ctx)
	})
	if err != nil {
		return 0, err
	}
	return revoked, nil
}

func (r *PostgresUserRepository) SetOwner(ctx context.Context, userID string, owner bool, revoke EnqueueFn,
	inTx func(context.Context) error,
) (StaffMember, int, error) {
	var (
		member  StaffMember
		revoked int
	)
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		target, others, err := lockOwnersAnd(ctx, tx, userID)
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
				return fmt.Errorf("%w: no other active owner would be left", ErrStaffState)
			}
			if slices.Contains(target.Roles, roleSeller) || slices.Contains(target.Roles, authz.RoleBuyer) {
				return fmt.Errorf("%w: a staff account never shops or sells", ErrStaffState)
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

func lockOwnersAnd(ctx context.Context, tx pgx.Tx, userID string) (User, int, error) {
	rows, err := tx.Query(ctx, `SELECT `+userColumns+` FROM users
		WHERE id = $1 OR ($2 = ANY(roles) AND status = $3 AND erase_after IS NULL)
		ORDER BY id FOR UPDATE`, userID, authz.RoleAdmin, StatusActive)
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
	i := slices.IndexFunc(locked, func(u User) bool { return u.ID == userID })
	if i < 0 || !locked[i].IsWorkAccount() {
		return User{}, 0, ErrNotFound
	}
	return locked[i], len(locked) - 1, nil
}

func mayBecomeOwner(ctx context.Context, tx pgx.Tx, u User) error {
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT erase_after IS NOT NULL FROM users WHERE id = $1`, u.ID).Scan(&pending); err != nil {
		return fmt.Errorf("read pending deletion: %w", err)
	}
	if !slices.Contains(u.Roles, authz.RoleStaff) || u.Status != StatusActive || pending ||
		slices.Contains(u.Roles, roleSeller) || slices.Contains(u.Roles, authz.RoleBuyer) {
		return fmt.Errorf("%w: only an active staff account can become an owner", ErrStaffState)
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
