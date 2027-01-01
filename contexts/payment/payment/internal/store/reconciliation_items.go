package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

type ItemFilter struct{ SellerID, OrderID string }

type OpenItem struct {
	ReconciliationSubject
	SellerID, OrderID            string
	Amount                       int64
	BookingMissing, CompareAgain bool
	AccountErased                bool
	OtherItemFirst               bool
	FirstSeen                    time.Time
}

const itemOrderSQL = `split_part(i.subject_id, '/', 1)`

// ofEachItem turns a check of one named item into a check of the item i and its amount a.
var ofEachItem = strings.NewReplacer(
	"@seller", "a.seller_id",
	"@since", "a.compared_at",
	"@orderRules", "@orderRules",
	"@order", itemOrderSQL,
	"@subject", "i.subject_id",
	"@batches", "ARRAY[@payoutBatch || i.subject_id, @payoutBatch || i.subject_id || @back]",
)

var compareAgainSQL = `a.rule IS NULL OR a.ours <> i.ours OR a.theirs <> i.theirs OR CASE WHEN i.rule = @payout THEN ` +
	ofEachItem.Replace(newerOnPayoutSQL) + ` ELSE ` + ofEachItem.Replace(newerOnOrderSQL) + ` END`

const openItemsFrom = ` FROM reconciliation_items i LEFT JOIN reconciliation_amounts a USING (rule, subject_id)
	WHERE i.resolved_at IS NULL AND i.rule = ANY(@rules) AND i.last_seen >= i.first_seen + @confirm::interval
		AND NOT EXISTS (SELECT 1 FROM wallet_adjustment_items s JOIN wallet_adjustments w ON w.id = s.adjustment_id
			WHERE s.rule = i.rule AND s.subject_id = i.subject_id AND s.ours = i.ours AND s.theirs = i.theirs
				AND (a.seller_id IS NULL OR w.seller_id = a.seller_id))`

func (c *PostgresCorrections) ListOpenItems(ctx context.Context, f ItemFilter, after ListPosition, limit int) ([]OpenItem, int64, error) {
	args := itemArgs()
	args["rules"] = []string{RuleSettlementEntry, RuleCodShare, RuleUndoBatch, RuleOrderZero, RulePayoutEntry}
	args["confirm"], args["payoutBatch"], args["back"] = reconcile.ConfirmAfter, "payout:", ":back"
	args["ofSeller"], args["ofOrder"] = f.SellerID, f.OrderID
	args["after"], args["afterID"], args["limit"] = after.At, after.ID, limit

	where := openItemsFrom
	if f.SellerID != "" {
		where += ` AND a.seller_id = @ofSeller`
	}
	if f.OrderID != "" {
		where += ` AND ` + itemOrderSQL + ` = @ofOrder AND i.rule <> @payout`
	}
	var total int64
	if err := c.pool.QueryRow(ctx, `SELECT COUNT(*)`+where, args).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count open items: %w", err)
	}
	rows, err := c.pool.Query(ctx, `SELECT i.rule, i.subject_id, COALESCE(a.seller_id, ''),
			COALESCE(a.order_id, CASE WHEN i.rule = @payout THEN '' ELSE `+itemOrderSQL+` END), COALESCE(a.amount, 0),
			`+bookingMissingSQL+`, `+compareAgainSQL+`,
			EXISTS (SELECT 1 FROM erased_accounts x WHERE x.user_id = a.seller_id),
			i.rule = @zero AND `+ofEachItem.Replace(otherItemOpenSQL)+`, i.first_seen`+where+`
			AND (i.first_seen, i.rule || '/' || i.subject_id) > (@after, @afterID)
		ORDER BY i.first_seen, i.rule || '/' || i.subject_id LIMIT @limit`, args)
	if err != nil {
		return nil, 0, fmt.Errorf("list open items: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OpenItem])
	if err != nil {
		return nil, 0, fmt.Errorf("list open items: %w", err)
	}
	return out, total, nil
}
