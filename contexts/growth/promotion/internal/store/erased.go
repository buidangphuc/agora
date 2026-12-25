package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrUserErased = errors.New("user is erased")

func userHMAC(secret, userID string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(userID))
	return hex.EncodeToString(m.Sum(nil))
}

func rememberErasedUser(ctx context.Context, tx pgx.Tx, secret, userID string, at time.Time) error {
	key := userHMAC(secret, userID)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock erased user: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO promotion_erased_users (user_hmac, erased_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`, key, at); err != nil {
		return fmt.Errorf("remember erased user: %w", err)
	}
	return nil
}

func LockLiveUsers(ctx context.Context, tx pgx.Tx, secret string, userIDs ...string) error {
	var keys []string
	for _, id := range userIDs {
		if id != "" {
			keys = append(keys, userHMAC(secret, id))
		}
	}
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, key); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		var erased bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM promotion_erased_users WHERE user_hmac = $1)`, key).Scan(&erased); err != nil {
			return fmt.Errorf("look up erased user: %w", err)
		}
		if erased {
			return ErrUserErased
		}
	}
	return nil
}
