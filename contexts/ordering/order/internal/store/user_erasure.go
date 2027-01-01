package store

import (
	"context"
	"fmt"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type UserObligations struct {
	OpenBuyerOrders  int32
	OpenSellerOrders int32
	OpenReturns      int32
	OpenRefunds      int32
}

func (r *PostgresOrderRepository) UserObligations(ctx context.Context, userID string) (UserObligations, error) {
	const q = `SELECT
		(SELECT count(*) FROM orders WHERE buyer_id = $1 AND status = ANY($2)),
		(SELECT count(*) FROM orders WHERE seller_id = $1 AND status = ANY($2)),
		(SELECT count(*) FROM order_returns r JOIN orders o ON o.id = r.order_id
			WHERE (r.buyer_id = $1 OR r.seller_id = $1)
			  AND (o.status <> $8 AND (r.status = $3 OR (r.status = $4 AND (r.seller_id = $1 OR o.paid_at IS NOT NULL))
				OR (r.seller_id = $1 AND EXISTS (SELECT 1 FROM order_undos u WHERE u.return_id = r.id AND u.money_state = ANY($5))))
				OR EXISTS (SELECT 1 FROM order_dispute_holds h WHERE h.return_id = r.id AND h.closed_at IS NULL))),
		(SELECT count(*) FROM order_undos u JOIN orders o ON o.id = u.order_id
			WHERE (o.buyer_id = $1 OR o.seller_id = $1) AND (u.booking_state <> $6 OR (o.buyer_id = $1 AND u.money_state = ANY($7))))`
	var out UserObligations
	if err := r.pool.QueryRow(ctx, q, userID, codeInts(openOrderStatuses), int32(ReturnStatusPending), int32(ReturnStatusApproved),
		openCashStates, bookedState, openTransferStates, int32(OrderStatusCancelled)).Scan(&out.OpenBuyerOrders, &out.OpenSellerOrders, &out.OpenReturns, &out.OpenRefunds); err != nil {
		return UserObligations{}, fmt.Errorf("user obligations: %w", err)
	}
	return out, nil
}

var openTransferStates = []string{
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY),
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK),
}

const erasedMask = "Đã xóa"

func (r *PostgresOrderRepository) EraseUser(ctx context.Context, userID string) (err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erase user: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const maskAddress = `UPDATE orders SET shipping_address = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
		shipping_address - 'province_code' - 'ward_code',
		'{recipient_name}', to_jsonb($2::text), false),
		'{phone}', to_jsonb($2::text), false),
		'{street}', to_jsonb($2::text), false),
		'{ward_name}', to_jsonb($2::text), false),
		'{province_name}', to_jsonb($2::text), false),
		buyer_erased = true
		WHERE buyer_id = $1`
	if _, err := tx.Exec(ctx, maskAddress, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask addresses: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET seller_erased = true WHERE seller_id = $1`, userID); err != nil {
		return fmt.Errorf("erase user: mark seller orders: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_returns SET reason = $2 WHERE buyer_id = $1`, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask return reasons: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_undos u SET cash_close_note = $2 FROM orders o
		WHERE o.id = u.order_id AND (o.buyer_id = $1 OR o.seller_id = $1) AND u.cash_close_note <> ''`, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask cash notes: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_undos u SET note = $2 FROM orders o
		WHERE o.id = u.order_id AND (o.buyer_id = $1 OR o.seller_id = $1) AND u.note <> ''`, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask refund notes: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_dispute_holds h SET close_note = $2 FROM orders o
		WHERE o.id = h.order_id AND (o.buyer_id = $1 OR o.seller_id = $1) AND h.close_note <> ''`, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask dispute notes: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("erase user: delete cart: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM seller_enforcement WHERE seller_id = $1`, userID); err != nil {
		return fmt.Errorf("erase user: delete enforcement status: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM seller_cod_flags WHERE seller_id = $1`, userID); err != nil {
		return fmt.Errorf("erase user: delete seller flags: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erase user: commit: %w", err)
	}
	return nil
}
