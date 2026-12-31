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

func IsLockedStatus(status ListingStatus, reason string) bool {
	return status == StatusBanned || (status == StatusHeld && reason != ReasonShopNotActive)
}

type settleStep struct {
	set, where string
}

func quoted(statuses ...ListingStatus) string {
	texts := make([]string, len(statuses))
	for i, s := range statuses {
		texts[i] = `'` + string(s) + `'`
	}
	return strings.Join(texts, ", ")
}

func holdStep(reason string, statuses ...ListingStatus) settleStep {
	return settleStep{
		set:   `held_prior_status = status, status = ` + quoted(StatusHeld) + `, moderation_reason_code = '` + reason + `'`,
		where: `status IN (` + quoted(statuses...) + `)`,
	}
}

func rewriteStep(from, to string, priors ...ListingStatus) settleStep {
	return settleStep{
		set:   `moderation_reason_code = '` + to + `'`,
		where: `status = ` + quoted(StatusHeld) + ` AND moderation_reason_code = '` + from + `' AND held_prior_status IN (` + quoted(priors...) + `)`,
	}
}

func releaseStep(where string) settleStep {
	return settleStep{
		set:   `status = held_prior_status, held_prior_status = NULL, moderation_reason_code = ''`,
		where: `status = ` + quoted(StatusHeld) + ` AND ` + where,
	}
}

func settleSteps(block string) []settleStep {
	switch block {
	case ReasonSellerEnforcement:
		return []settleStep{
			holdStep(ReasonSellerEnforcement, StatusPublished, StatusPendingReview),
			rewriteStep(ReasonShopNotActive, ReasonSellerEnforcement, StatusPublished, StatusPendingReview),
		}
	case ReasonShopNotActive:
		return []settleStep{
			holdStep(ReasonShopNotActive, StatusPublished),
			rewriteStep(ReasonSellerEnforcement, ReasonShopNotActive, StatusPublished),
			releaseStep(`held_prior_status = ` + quoted(StatusPendingReview)),
		}
	}
	return []settleStep{releaseStep(`held_prior_status IS NOT NULL`)}
}

func settleSQL(step settleStep) string {
	return `UPDATE listings SET ` + step.set + `, updated_at = now()
		WHERE id IN (SELECT id FROM listings WHERE seller_id = $1 AND ` + step.where + `
			ORDER BY id LIMIT $2 FOR UPDATE)
		RETURNING ` + listingColumns
}

func (w *PgTxWriter) settleSeller(ctx context.Context, tx pgx.Tx, sellerID string, enqueue EnqueueFn) (int, error) {
	block, err := sellingBlock(ctx, tx, sellerID)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, step := range settleSteps(block) {
		sql := settleSQL(step)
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
