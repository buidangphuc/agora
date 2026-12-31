package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Eraser struct{ db TxBeginner }

func NewEraser(db TxBeginner) *Eraser { return &Eraser{db: db} }

func (e *Eraser) Erase(ctx context.Context, userID string) (int64, error) {
	if userID == "" {
		return 0, errors.New("erase: empty user id")
	}
	tx, err := e.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("erase notification data: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if err := lockSender(ctx, tx, userID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notification_erased_users (user_hash) VALUES ($1) ON CONFLICT DO NOTHING`, senderHash(userID)); err != nil {
		return 0, fmt.Errorf("mark erased sender: %w", err)
	}
	erased, err := marshalParams(&notificationv1.NotificationParams{SenderErased: proto.Bool(true)})
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE notifications SET title = $2, body = $3, code = $4, params = $5, actor_id = NULL WHERE actor_id = $1`,
		userID, "", "", int(notificationv1.NotificationCode_NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT), erased); err != nil {
		return 0, fmt.Errorf("neutralise chat notices: %w", err)
	}
	var total int64
	err = tx.QueryRow(ctx, `WITH n AS (DELETE FROM notifications WHERE user_id = $1 RETURNING 1),
		a AS (DELETE FROM alert_subscriptions WHERE user_id = $1 RETURNING 1),
		p AS (DELETE FROM notification_prefs WHERE user_id = $1 RETURNING 1),
		m AS (DELETE FROM mock_mails WHERE user_id = $1 RETURNING 1)
		SELECT (SELECT count(*) FROM n) + (SELECT count(*) FROM a) + (SELECT count(*) FROM p) + (SELECT count(*) FROM m)`, userID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("erase notification data: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("erase notification data: commit: %w", err)
	}
	return total, nil
}
