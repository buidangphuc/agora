package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const ReasonShopNotActive = "shop_not_active"

const shopStatusActive = "active"

var (
	ErrShopRequired   = errors.New("seller has no shop")
	ErrShopNotSelling = errors.New("seller may not sell")
)

func sellingBlock(ctx context.Context, q DBTX, sellerID string) (string, error) {
	var accountHeld, shopActive bool
	if err := q.QueryRow(ctx, `SELECT
		COALESCE((SELECT account_held FROM seller_status_applied WHERE user_id = $1), false),
		EXISTS (SELECT 1 FROM shops_copy WHERE owner_id = $1 AND status = $2)`, sellerID, shopStatusActive).
		Scan(&accountHeld, &shopActive); err != nil {
		return "", fmt.Errorf("decide whether the seller may sell: %w", err)
	}
	switch {
	case accountHeld:
		return ReasonSellerEnforcement, nil
	case !shopActive:
		return ReasonShopNotActive, nil
	}
	return "", nil
}

func (r *PostgresListingRepository) SellingBlock(ctx context.Context, sellerID string) (string, error) {
	return sellingBlock(ctx, r.pool, sellerID)
}

func IsLockedStatus(status, reason string) bool {
	status = strings.ToLower(status)
	return status == "banned" || (status == "held" && reason != ReasonShopNotActive)
}

type settleStep struct {
	set, where string
}

func holdStep(reason, statuses string) settleStep {
	return settleStep{
		set:   `held_prior_status = status, status = 'held', moderation_reason_code = '` + reason + `'`,
		where: `status IN (` + statuses + `)`,
	}
}

func rewriteStep(from, to, priors string) settleStep {
	return settleStep{
		set:   `moderation_reason_code = '` + to + `'`,
		where: `status = 'held' AND moderation_reason_code = '` + from + `' AND held_prior_status IN (` + priors + `)`,
	}
}

func releaseStep(where string) settleStep {
	return settleStep{
		set:   `status = held_prior_status, held_prior_status = NULL, moderation_reason_code = ''`,
		where: `status = 'held' AND ` + where,
	}
}

func settleSteps(block string) []settleStep {
	switch block {
	case ReasonSellerEnforcement:
		return []settleStep{
			holdStep(ReasonSellerEnforcement, `'published', 'pending_review'`),
			rewriteStep(ReasonShopNotActive, ReasonSellerEnforcement, `'published', 'pending_review'`),
		}
	case ReasonShopNotActive:
		return []settleStep{
			holdStep(ReasonShopNotActive, `'published'`),
			rewriteStep(ReasonSellerEnforcement, ReasonShopNotActive, `'published'`),
			releaseStep(`held_prior_status = 'pending_review'`),
		}
	}
	return []settleStep{releaseStep(`held_prior_status IS NOT NULL`)}
}

func (w *PgTxWriter) settleSeller(ctx context.Context, tx pgx.Tx, sellerID string, enqueue EnqueueFn) (int, error) {
	block, err := sellingBlock(ctx, tx, sellerID)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, step := range settleSteps(block) {
		sql := `UPDATE listings SET ` + step.set + `, updated_at = now()
			WHERE id IN (SELECT id FROM listings WHERE seller_id = $1 AND ` + step.where + `
				ORDER BY id LIMIT $2 FOR UPDATE)
			RETURNING ` + listingColumns
		for {
			batch, err := sellerBatch(ctx, tx, sql, sellerID)
			if err != nil {
				return 0, err
			}
			for _, l := range batch {
				row, err := enqueue(l)
				if err != nil {
					return 0, err
				}
				if err := w.outbox.EnqueueTx(ctx, tx, row); err != nil {
					return 0, err
				}
			}
			total += len(batch)
			if len(batch) < sellerHoldBatch {
				break
			}
		}
	}
	return total, nil
}

type ShopCopies struct {
	*PostgresListingRepository
	writer  *PgTxWriter
	enqueue EnqueueFn
}

func NewShopCopies(repo *PostgresListingRepository, writer *PgTxWriter, enqueue EnqueueFn) *ShopCopies {
	return &ShopCopies{PostgresListingRepository: repo, writer: writer, enqueue: enqueue}
}

func (c *ShopCopies) ApplyShop(ctx context.Context, s Shop) error {
	return c.writer.ApplyShop(ctx, s, c.enqueue)
}
