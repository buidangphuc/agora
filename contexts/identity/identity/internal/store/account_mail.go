package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	MailPurposeVerifyEmail   = "VERIFY_EMAIL"
	MailPurposeResetPassword = "RESET_PASSWORD"
)

var (
	ErrPasswordChanged    = errors.New("password changed since it was checked")
	ErrMailCapReached     = errors.New("too many account mails")
	ErrNoPendingEmail     = errors.New("no pending email address")
	ErrMailNotDeliverable = errors.New("account mail not deliverable")
	ErrMailTokenInvalid   = errors.New("account mail token not valid")
)

type MailCapError struct{ Until time.Time }

func (e *MailCapError) Error() string { return ErrMailCapReached.Error() }

func (e *MailCapError) Unwrap() error { return ErrMailCapReached }

type AccountMailRequest struct {
	MailID  string
	UserID  string
	Purpose string
}

type AccountMailEnqueueFn func(AccountMailRequest) (OutboxRow, error)

type NewAccountMail struct {
	ID        string
	CreatedAt time.Time
	ExpiresAt time.Time
	Enqueue   AccountMailEnqueueFn
}

type MailCap struct {
	MinInterval time.Duration
	Window      time.Duration
	Max         int
}

type IssuedAccountMail struct {
	UserID    string
	Purpose   string
	Address   string
	ExpiresAt time.Time
}

func (r *PostgresUserRepository) SetPendingEmail(ctx context.Context, userID, passwordHash, email string, mail NewAccountMail, limit MailCap) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockUserWithPassword(ctx, tx, userID, passwordHash); err != nil {
			return err
		}
		if err := checkMailCap(ctx, tx, userID, MailPurposeVerifyEmail, mail.CreatedAt, limit); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET pending_email = $2 WHERE id = $1`, userID, email); err != nil {
			return fmt.Errorf("store pending email: %w", err)
		}
		return r.replaceVerifyMail(ctx, tx, userID, mail)
	})
}

func (r *PostgresUserRepository) RenewPendingEmail(ctx context.Context, userID string, mail NewAccountMail, limit MailCap) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		pending, err := lockAddress(ctx, tx, userID, "pending_email")
		if err != nil {
			return err
		}
		if pending == "" {
			return ErrNoPendingEmail
		}
		if err := checkMailCap(ctx, tx, userID, MailPurposeVerifyEmail, mail.CreatedAt, limit); err != nil {
			return err
		}
		return r.replaceVerifyMail(ctx, tx, userID, mail)
	})
}

func (r *PostgresUserRepository) CreateResetMail(ctx context.Context, login LoginID, mail NewAccountMail, limit MailCap) error {
	where, value, ok := login.where()
	if !ok {
		return ErrNotFound
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx, `SELECT id FROM users
			WHERE `+where+` AND `+LiveUserSQL+` AND email IS NOT NULL FOR UPDATE`, value).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if err := checkMailCap(ctx, tx, userID, MailPurposeResetPassword, mail.CreatedAt, limit); err != nil {
			return err
		}
		return r.insertMail(ctx, tx, userID, MailPurposeResetPassword, mail)
	})
}

func (r *PostgresUserRepository) IssueAccountMail(ctx context.Context, mailID, tokenHash string, now time.Time) (IssuedAccountMail, error) {
	var out IssuedAccountMail
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT user_id, purpose FROM account_mails WHERE id = $1`, mailID).Scan(&out.UserID, &out.Purpose)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMailNotDeliverable
		}
		if err != nil {
			return fmt.Errorf("read account mail: %w", err)
		}
		addressColumn, storeToken := "pending_email", storeVerifyToken
		if out.Purpose == MailPurposeResetPassword {
			addressColumn, storeToken = "email", storeResetToken
		}
		out.Address, err = lockAddress(ctx, tx, out.UserID, addressColumn)
		if errors.Is(err, ErrNotFound) || (err == nil && out.Address == "") {
			return ErrMailNotDeliverable
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, storeToken, mailID, tokenHash, now).Scan(&out.ExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMailNotDeliverable
		}
		if err != nil {
			return fmt.Errorf("store mail token: %w", err)
		}
		return nil
	})
	if err != nil {
		return IssuedAccountMail{}, err
	}
	return out, nil
}

const (
	storeVerifyToken = `UPDATE account_mails SET token_hash = $2
		WHERE id = $1 AND used_at IS NULL AND expires_at > $3 RETURNING expires_at`
	storeResetToken = `INSERT INTO password_reset_tokens (token_hash, user_id, expires_at, created_at, mail_id)
		SELECT $2, user_id, expires_at, $3, id FROM account_mails WHERE id = $1 AND expires_at > $3
		ON CONFLICT (mail_id) DO UPDATE SET token_hash = EXCLUDED.token_hash WHERE NOT password_reset_tokens.used
		RETURNING expires_at`
)

func (r *PostgresUserRepository) ConfirmEmail(ctx context.Context, tokenHash string, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx, `SELECT user_id FROM account_mails WHERE token_hash = $1`, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMailTokenInvalid
		}
		if err != nil {
			return fmt.Errorf("read mail token: %w", err)
		}
		pending, err := lockAddress(ctx, tx, userID, "pending_email")
		if errors.Is(err, ErrNotFound) || (err == nil && pending == "") {
			return ErrMailTokenInvalid
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE account_mails SET used_at = $2
			WHERE token_hash = $1 AND purpose = $3 AND used_at IS NULL AND expires_at > $2`, tokenHash, now, MailPurposeVerifyEmail)
		if err != nil {
			return fmt.Errorf("claim mail token: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrMailTokenInvalid
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET email = pending_email, email_verified_at = $2, pending_email = NULL WHERE id = $1`, userID, now); err != nil {
			if isUniqueViolation(err, emailIndex) {
				return ErrEmailTaken
			}
			return fmt.Errorf("confirm email: %w", err)
		}
		if err := disableMails(ctx, tx, userID, MailPurposeVerifyEmail); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used = true WHERE user_id = $1 AND NOT used`, userID); err != nil {
			return fmt.Errorf("invalidate reset tokens: %w", err)
		}
		return nil
	})
}

func (r *PostgresUserRepository) PurgeAccountMails(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM account_mails WHERE id IN (
		SELECT id FROM account_mails WHERE expires_at < $1 ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("purge account mails: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *PostgresUserRepository) PurgeResetTokens(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM password_reset_tokens WHERE token_hash IN (
		SELECT token_hash FROM password_reset_tokens WHERE expires_at < $1 ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("purge reset tokens: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *PostgresUserRepository) inTx(ctx context.Context, run func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := run(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func lockAddress(ctx context.Context, tx pgx.Tx, userID, column string) (string, error) {
	var address string
	err := tx.QueryRow(ctx, `SELECT COALESCE(`+column+`, '') FROM users WHERE id = $1 AND `+LiveUserSQL+` FOR UPDATE`, userID).Scan(&address)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock user: %w", err)
	}
	return address, nil
}

func checkMailCap(ctx context.Context, tx pgx.Tx, userID, purpose string, now time.Time, limit MailCap) error {
	if limit.Max <= 0 {
		return nil
	}
	var sent []time.Time
	err := tx.QueryRow(ctx, `SELECT array_agg(created_at ORDER BY created_at DESC) FROM account_mails
		WHERE user_id = $1 AND purpose = $2 AND created_at > $3`,
		userID, purpose, now.Add(-limit.Window)).Scan(&sent)
	if err != nil {
		return fmt.Errorf("read account mails: %w", err)
	}
	var until time.Time
	if limit.MinInterval > 0 && len(sent) > 0 && sent[0].After(now.Add(-limit.MinInterval)) {
		until = sent[0].Add(limit.MinInterval)
	}
	if len(sent) >= limit.Max {
		if free := sent[limit.Max-1].Add(limit.Window); free.After(until) {
			until = free
		}
	}
	if !until.IsZero() {
		return &MailCapError{Until: until}
	}
	return nil
}

func (r *PostgresUserRepository) replaceVerifyMail(ctx context.Context, tx pgx.Tx, userID string, mail NewAccountMail) error {
	if err := disableMails(ctx, tx, userID, MailPurposeVerifyEmail); err != nil {
		return err
	}
	return r.insertMail(ctx, tx, userID, MailPurposeVerifyEmail, mail)
}

func (r *PostgresUserRepository) insertMail(ctx context.Context, tx pgx.Tx, userID, purpose string, mail NewAccountMail) error {
	if _, err := tx.Exec(ctx, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		mail.ID, userID, purpose, mail.CreatedAt, mail.ExpiresAt); err != nil {
		return fmt.Errorf("insert account mail: %w", err)
	}
	row, err := mail.Enqueue(AccountMailRequest{MailID: mail.ID, UserID: userID, Purpose: purpose})
	if err != nil {
		return fmt.Errorf("build account mail event: %w", err)
	}
	return enqueueTx(ctx, r.ob, tx, row)
}

func disableMails(ctx context.Context, tx pgx.Tx, userID, purpose string) error {
	if _, err := tx.Exec(ctx, `UPDATE account_mails SET token_hash = NULL, expires_at = created_at
		WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > created_at`, userID, purpose); err != nil {
		return fmt.Errorf("disable account mails: %w", err)
	}
	return nil
}
