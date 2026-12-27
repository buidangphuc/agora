package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

const (
	NeutralChatTitle      = "Tin nhắn mới"
	NeutralChatBody       = "Nội dung đã bị xoá"
	ErasedSenderRetention = 14 * 24 * time.Hour
)

func senderHash(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return hex.EncodeToString(sum[:])
}

func lockSender(ctx context.Context, q Querier, userID string) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "notification-sender:"+userID); err != nil {
		return fmt.Errorf("lock sender: %w", err)
	}
	return nil
}

func LockSenderAndCheckErased(ctx context.Context, q Querier, userID string) (bool, error) {
	if err := lockSender(ctx, q, userID); err != nil {
		return false, err
	}
	var erased bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notification_erased_users WHERE user_hash = $1)`, senderHash(userID)).Scan(&erased); err != nil {
		return false, fmt.Errorf("look up erased sender: %w", err)
	}
	return erased, nil
}

func PurgeErasedSenders(ctx context.Context, q Querier, before time.Time) (int, error) {
	tag, err := q.Exec(ctx, `DELETE FROM notification_erased_users WHERE erased_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("purge notification_erased_users: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
