package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

const resendBatch = 100

func (p *Postgres) Resend(ctx context.Context) (int, error) {
	total, after := 0, ""
	for {
		var batch []shop.Shop
		err := p.inTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT `+columns+` FROM shops WHERE shop_id > $1 ORDER BY shop_id LIMIT $2 FOR SHARE`, after, resendBatch)
			if err != nil {
				return fmt.Errorf("read shops: %w", err)
			}
			batch, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (shop.Shop, error) { return scan(row) })
			if err != nil {
				return fmt.Errorf("read shops: %w", err)
			}
			for _, s := range batch {
				row, err := events.Resent(s)
				if err != nil {
					return err
				}
				if err := p.outbox.EnqueueTx(ctx, tx, row); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		if len(batch) == 0 {
			return total, nil
		}
		total += len(batch)
		after = batch[len(batch)-1].ID
	}
}
