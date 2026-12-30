package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const resendBatch = 100

func (w *PgTxWriter) Resend(ctx context.Context, enqueue EnqueueFn) (int, error) {
	total, after := 0, ""
	for {
		batch, err := w.resendBatch(ctx, after, enqueue)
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

func (w *PgTxWriter) resendBatch(ctx context.Context, after string, enqueue EnqueueFn) ([]Listing, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT `+listingColumns+` FROM listings WHERE id > $1 ORDER BY id LIMIT $2 FOR SHARE`, after, resendBatch)
	if err != nil {
		return nil, fmt.Errorf("read listings: %w", err)
	}
	batch, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) {
		var l Listing
		return l, scanListing(row, &l)
	})
	if err != nil {
		return nil, fmt.Errorf("read listings: %w", err)
	}
	ids := make([]string, len(batch))
	for i, l := range batch {
		ids[i] = l.ID
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM listing_variants WHERE listing_id = ANY($1) ORDER BY listing_id, id FOR SHARE`, ids); err != nil {
		return nil, fmt.Errorf("lock variants: %w", err)
	}
	for _, l := range batch {
		if l.Variants, err = loadVariants(ctx, tx, l.ID); err != nil {
			return nil, err
		}
		row, err := enqueue(l)
		if err != nil {
			return nil, err
		}
		if err := w.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return batch, nil
}
