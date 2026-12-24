package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const MailPurposeVerifyEmail = "VERIFY_EMAIL"

var (
	ErrPasswordChanged    = errors.New("password changed since it was checked")
	ErrMailCapReached     = errors.New("too many account mails")
	ErrNoPendingEmail     = errors.New("no pending email address")
	ErrMailNotDeliverable = errors.New("account mail not deliverable")
	ErrMailTokenInvalid   = errors.New("account mail token not valid")
)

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
		var current string
		err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1 AND status <> 'deleted' FOR UPDATE`, userID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if current != passwordHash {
			return ErrPasswordChanged
		}
		if err := checkMailCap(ctx, tx, userID, mail.CreatedAt, limit); err != nil {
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
		pending, err := lockPendingEmail(ctx, tx, userID)
		if err != nil {
			return err
		}
		if pending == "" {
			return ErrNoPendingEmail
		}
		if err := checkMailCap(ctx, tx, userID, mail.CreatedAt, limit); err != nil {
			return err
		}
		return r.replaceVerifyMail(ctx, tx, userID, mail)
	})
}

func (r *PostgresUserRepository) IssueAccountMail(ctx context.Context, mailID, tokenHash string, now time.Time) (IssuedAccountMail, error) {
	var out IssuedAccountMail
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT user_id FROM account_mails WHERE id = $1`, mailID).Scan(&out.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMailNotDeliverable
		}
		if err != nil {
			return fmt.Errorf("read account mail: %w", err)
		}
		out.Address, err = lockPendingEmail(ctx, tx, out.UserID)
		if errors.Is(err, ErrNotFound) || (err == nil && out.Address == "") {
			return ErrMailNotDeliverable
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE account_mails SET token_hash = $2
			WHERE id = $1 AND purpose = $3 AND used_at IS NULL AND expires_at > $4 RETURNING purpose, expires_at`,
			mailID, tokenHash, MailPurposeVerifyEmail, now).Scan(&out.Purpose, &out.ExpiresAt)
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
		pending, err := lockPendingEmail(ctx, tx, userID)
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
			return fmt.Errorf("confirm email: %w", err)
		}
		if err := disableVerifyMails(ctx, tx, userID); err != nil {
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

func lockPendingEmail(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	var pending string
	err := tx.QueryRow(ctx, `SELECT COALESCE(pending_email, '') FROM users WHERE id = $1 AND status <> 'deleted' FOR UPDATE`, userID).Scan(&pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock user: %w", err)
	}
	return pending, nil
}

func checkMailCap(ctx context.Context, tx pgx.Tx, userID string, now time.Time, limit MailCap) error {
	if limit.Max <= 0 {
		return nil
	}
	var inWindow, tooSoon int
	err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at > $4) FROM account_mails
		WHERE user_id = $1 AND purpose = $2 AND created_at > $3`,
		userID, MailPurposeVerifyEmail, now.Add(-limit.Window), now.Add(-limit.MinInterval)).Scan(&inWindow, &tooSoon)
	if err != nil {
		return fmt.Errorf("count account mails: %w", err)
	}
	if tooSoon > 0 || inWindow >= limit.Max {
		return ErrMailCapReached
	}
	return nil
}

func (r *PostgresUserRepository) replaceVerifyMail(ctx context.Context, tx pgx.Tx, userID string, mail NewAccountMail) error {
	if err := disableVerifyMails(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		mail.ID, userID, MailPurposeVerifyEmail, mail.CreatedAt, mail.ExpiresAt); err != nil {
		return fmt.Errorf("insert account mail: %w", err)
	}
	row, err := mail.Enqueue(AccountMailRequest{MailID: mail.ID, UserID: userID, Purpose: MailPurposeVerifyEmail})
	if err != nil {
		return fmt.Errorf("build account mail event: %w", err)
	}
	return enqueueTx(ctx, r.ob, tx, row)
}

func disableVerifyMails(ctx context.Context, tx pgx.Tx, userID string) error {
	if _, err := tx.Exec(ctx, `UPDATE account_mails SET token_hash = NULL, expires_at = created_at
		WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > created_at`, userID, MailPurposeVerifyEmail); err != nil {
		return fmt.Errorf("disable account mails: %w", err)
	}
	return nil
}
