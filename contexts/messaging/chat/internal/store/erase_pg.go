package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

func (r *PostgresChatRepository) Erase(ctx context.Context, userID string) (int64, error) {
	if userID == "" {
		return 0, errors.New("erase: empty user id")
	}
	var total int64
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE chat_messages SET content = '', sender_name = '', payload = '', erased = TRUE
			WHERE sender_id = $1 AND erased = FALSE`, userID)
		if err != nil {
			return fmt.Errorf("erase messages: %w", err)
		}
		total = tag.RowsAffected()
		if _, err := tx.Exec(ctx, `UPDATE chat_threads t SET last_message_text = '', last_message_erased = TRUE
			WHERE (t.buyer_id = $1 OR t.seller_id = $1)
			AND t.last_message_erased = FALSE
			AND (SELECT m.sender_id FROM chat_messages m WHERE m.thread_id = t.id
			     ORDER BY m.created_at DESC, m.id DESC LIMIT 1) = $1`, userID); err != nil {
			return fmt.Errorf("erase thread previews: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE chat_threads SET listing_title = '', listing_image_url = ''
			WHERE seller_id = $1 AND (listing_title <> '' OR listing_image_url <> '')`, userID); err != nil {
			return fmt.Errorf("erase thread listings: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}
