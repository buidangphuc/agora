package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

var openPayoutStatuses = []int32{int32(PayoutStatusPending), int32(PayoutStatusProcessing)}

type itemText struct {
	ReconciliationSubject
	Ours, Theirs string
}

type correctionTarget struct {
	orderID string
	settles []itemText
}

type itemRow struct {
	itemText
	lastSeen   time.Time
	comparedAt *time.Time
}

func readItem(ctx context.Context, q DBTX, s ReconciliationSubject, confirmed time.Duration) (itemRow, bool, error) {
	row := itemRow{itemText: itemText{ReconciliationSubject: s}}
	err := q.QueryRow(ctx, `SELECT i.ours, i.theirs, i.last_seen, a.compared_at
		FROM reconciliation_items i LEFT JOIN reconciliation_amounts a USING (rule, subject_id)
		WHERE i.rule = $1 AND i.subject_id = $2 AND i.resolved_at IS NULL AND i.last_seen >= i.first_seen + $3::interval`,
		s.Rule, s.ID, confirmed).Scan(&row.Ours, &row.Theirs, &row.lastSeen, &row.comparedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return itemRow{}, false, nil
	}
	if err != nil {
		return itemRow{}, false, fmt.Errorf("read an item: %w", err)
	}
	return row, true, nil
}

func exists(ctx context.Context, q DBTX, sql string, args pgx.NamedArgs) (bool, error) {
	var found bool
	if err := q.QueryRow(ctx, `SELECT `+sql, args).Scan(&found); err != nil {
		return false, fmt.Errorf("check a correction: %w", err)
	}
	return found, nil
}

func subjectArgs(sellerID string, s ReconciliationSubject) pgx.NamedArgs {
	args := itemArgs()
	args["seller"], args["rule"], args["subject"], args["order"] = sellerID, s.Rule, s.ID, OrderOfSubject(s)
	return args
}

func itemArgs() pgx.NamedArgs {
	return pgx.NamedArgs{
		"settlement": RuleSettlementEntry, "share": RuleCodShare, "undo": RuleUndoBatch, "payout": RulePayoutEntry, "zero": RuleOrderZero,
		"orderRules": []string{RuleSettlementEntry, RuleCodShare, RuleUndoBatch},
		"sale":       "sale:", "booked": enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED),
	}
}

const ownsPayoutSQL = `EXISTS (SELECT 1 FROM payout_requests WHERE id = @subject AND seller_id = @seller)`

const ownsOrderSQL = `EXISTS (SELECT 1 FROM ledger_batches WHERE order_id = @order AND seller_id = @seller
	UNION ALL SELECT 1 FROM cod_sales WHERE order_id = @order AND seller_id = @seller
	UNION ALL SELECT 1 FROM released_orders WHERE order_id = @order AND seller_id = @seller
	UNION ALL SELECT 1 FROM payment_undos WHERE order_id = @order AND seller_id = @seller)`

const newerOnOrderSQL = `EXISTS (SELECT 1 FROM wallet_adjustments WHERE seller_id = @seller AND created_at > @since AND order_id = @order)`

const newerOnPayoutSQL = `EXISTS (WITH RECURSIVE of_payout AS (
	SELECT w.id, w.created_at FROM wallet_adjustments w WHERE w.seller_id = @seller AND (
		w.corrects_batch_id = ANY(@batches)
		OR (w.reconciliation_rule = @payout AND w.reconciliation_subject = @subject)
		OR EXISTS (SELECT 1 FROM wallet_adjustment_items s WHERE s.adjustment_id = w.id AND s.rule = @payout AND s.subject_id = @subject))
	UNION
	SELECT w.id, w.created_at FROM wallet_adjustments w JOIN of_payout p ON w.seller_id = @seller AND w.corrects_batch_id = 'adjustment:' || p.id)
	SELECT 1 FROM of_payout WHERE created_at > @since)`

// bookingMissingSQL says of the item i that its event would still write the booking.
const bookingMissingSQL = `CASE i.rule
	WHEN @settlement THEN NOT EXISTS (SELECT 1 FROM ledger_batches WHERE batch_id = @sale || split_part(i.subject_id, '/', 1))
	WHEN @share THEN NOT EXISTS (SELECT 1 FROM cod_sales WHERE order_id = split_part(i.subject_id, '/', 1))
	WHEN @undo THEN NOT EXISTS (SELECT 1 FROM payment_undos u WHERE u.order_id = split_part(i.subject_id, '/', 1)
		AND u.undo_id = substr(i.subject_id, strpos(i.subject_id, '/') + 1) AND u.state = @booked)
	ELSE false END`

// otherItemOpenSQL says that an order item of @order is open and not known to lack nothing.
const otherItemOpenSQL = `EXISTS (SELECT 1 FROM reconciliation_items o LEFT JOIN reconciliation_amounts oa USING (rule, subject_id)
	WHERE o.resolved_at IS NULL AND o.rule = ANY(@orderRules) AND split_part(o.subject_id, '/', 1) = @order
		AND NOT EXISTS (SELECT 1 FROM wallet_adjustment_items s WHERE s.rule = o.rule AND s.subject_id = o.subject_id
			AND s.ours = o.ours AND s.theirs = o.theirs OFFSET 0)
		AND NOT COALESCE(oa.ours = o.ours AND oa.theirs = o.theirs AND oa.amount = 0, false))`

func bookingMissing(ctx context.Context, q DBTX, s ReconciliationSubject) (bool, error) {
	return exists(ctx, q, bookingMissingSQL+` FROM (SELECT @rule::text AS rule, @subject::text AS subject_id) i`, subjectArgs("", s))
}

// checkItem runs the checks of an item in their order.
func checkItem(ctx context.Context, q DBTX, sellerID string, s ReconciliationSubject, orderID string, target bool) (itemText, error) {
	item, found, err := readItem(ctx, q, s, reconcile.ConfirmAfter)
	if err != nil {
		return itemText{}, err
	}
	if !found || OrderOfSubject(s) != orderID {
		return itemText{}, ErrAdjustmentTarget
	}
	args := subjectArgs(sellerID, s)
	args["ours"], args["theirs"] = item.Ours, item.Theirs
	owns, newer := ownsOrderSQL, newerOnOrderSQL
	if s.Rule == RulePayoutEntry {
		owns, newer = ownsPayoutSQL, newerOnPayoutSQL
		args["batches"] = []string{books.PayoutBatch(s.ID, sellerID, 0).ID, books.PayoutBackBatch(s.ID, sellerID, 0).ID}
	}
	args["since"] = item.lastSeen
	if item.comparedAt != nil {
		args["since"] = *item.comparedAt
	}
	for _, check := range []struct {
		applies bool
		sql     string
		want    bool
		refusal error
	}{
		{true, owns, true, ErrAdjustmentTarget},
		{
			true, `EXISTS (SELECT 1 FROM wallet_adjustment_items s JOIN wallet_adjustments w ON w.id = s.adjustment_id
			WHERE w.seller_id = @seller AND s.rule = @rule AND s.subject_id = @subject AND s.ours = @ours AND s.theirs = @theirs)`,
			false, ErrAdjustmentAlreadyMade,
		},
		{target, newer, false, ErrAdjustmentAlreadyMade},
		{target && s.Rule == RuleOrderZero, otherItemOpenSQL, false, ErrAdjustmentOtherItemOpen},
	} {
		if !check.applies {
			continue
		}
		got, err := exists(ctx, q, check.sql, args)
		if err != nil {
			return itemText{}, err
		}
		if got != check.want {
			return itemText{}, check.refusal
		}
	}
	missing, err := bookingMissing(ctx, q, s)
	if err != nil {
		return itemText{}, err
	}
	if missing {
		return itemText{}, ErrAdjustmentBookingMissing
	}
	return item.itemText, nil
}

func rightDebitOfOpenPayout(ctx context.Context, q DBTX, b books.Batch) (bool, error) {
	var sellerID string
	var amount int64
	err := q.QueryRow(ctx, `SELECT seller_id, amount FROM payout_requests WHERE id = $1 AND status = ANY($2)`,
		b.ReferenceID, openPayoutStatuses).Scan(&sellerID, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the payout of a batch: %w", err)
	}
	return b.SameContent(books.PayoutBatch(b.ReferenceID, sellerID, amount)), nil
}

func targetOf(ctx context.Context, q DBTX, in AdjustmentAsked) (correctionTarget, error) {
	var out correctionTarget
	var explained ReconciliationSubject
	var explains bool
	if in.CorrectsBatchID == "" {
		out.orderID = OrderOfSubject(in.Item)
		item, err := checkItem(ctx, q, in.SellerID, in.Item, out.orderID, true)
		if err != nil {
			return out, err
		}
		if in.Item.Rule != RuleOrderZero {
			out.settles = append(out.settles, item)
		}
	} else {
		b, found, err := batchByID(ctx, q, in.CorrectsBatchID)
		if err != nil {
			return out, err
		}
		if !found || b.SellerID != in.SellerID || !slices.ContainsFunc(b.Lines, func(l books.Line) bool { return l.Account == books.Seller }) {
			return out, ErrAdjustmentTarget
		}
		if in.Amount > 0 && b.Kind == books.KindPayout {
			right, err := rightDebitOfOpenPayout(ctx, q, b)
			if err != nil {
				return out, err
			}
			if right {
				return out, ErrAdjustmentPayoutOpen
			}
		}
		out.orderID = b.OrderID
		explained, explains = ExplainedBy(b)
		args := subjectArgs(in.SellerID, explained)
		args["batch"] = b.ID
		made, err := exists(ctx, q, `EXISTS (SELECT 1 FROM wallet_adjustments
				WHERE corrects_batch_id = @batch AND corrects_batch_id IS NOT NULL AND seller_id = @seller)
			OR EXISTS (SELECT 1 FROM wallet_adjustment_items s JOIN wallet_adjustments w ON w.id = s.adjustment_id
				WHERE w.seller_id = @seller AND s.rule = @rule AND s.subject_id = @subject)`, args)
		if err != nil {
			return out, err
		}
		if made {
			return out, ErrAdjustmentAlreadyMade
		}
	}
	for _, s := range in.AlsoSettles {
		item, err := checkItem(ctx, q, in.SellerID, s, out.orderID, false)
		if err != nil {
			return out, err
		}
		out.settles = append(out.settles, item)
	}
	if explains && !slices.Contains(in.AlsoSettles, explained) {
		item, found, err := readItem(ctx, q, explained, 0)
		if err != nil || !found {
			return out, err
		}
		missing, err := bookingMissing(ctx, q, explained)
		if err != nil || missing {
			return out, err
		}
		out.settles = append(out.settles, item.itemText)
	}
	return out, nil
}
