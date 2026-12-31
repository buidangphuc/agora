package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type ReturnsClosedOutboxBuilder func(orderID, sellerID string, allGoodsUndone bool, closedAt time.Time) (outbox.Row, error)

func WithReturnsClosedOutbox(b ReturnsClosedOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.closedOutbox = b }
}

const noOpenReturnSQL = `NOT EXISTS (SELECT 1 FROM order_returns r WHERE r.order_id = o.id AND (
		   r.status IN (1, 2)
		OR (r.status = 3 AND r.status_changed_at > $2)))
	  AND NOT EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.money_state = ANY($4))`

var openCashStates = []string{
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES),
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID),
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED),
}

const closableOrdersSQL = `SELECT o.id FROM orders o
	WHERE o.status = 4 AND o.returns_closed_at IS NULL AND o.return_window_ends_at <= $1
	  AND ` + noOpenReturnSQL + `
	ORDER BY o.return_window_ends_at, o.id LIMIT $3`

const markReturnsClosedSQL = `UPDATE orders o SET returns_closed_at = $1
	WHERE o.id = $3 AND o.status = 4 AND o.returns_closed_at IS NULL AND o.return_window_ends_at <= $1
	  AND ` + noOpenReturnSQL + `
	RETURNING o.seller_id, EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.all_goods_undone)`

func (r *PostgresReturnRepository) ListClosableOrders(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, closableOrdersSQL, now, now.Add(-ReturnClaimWindow), limit, openCashStates)
	if err != nil {
		return nil, fmt.Errorf("list orders past their returns: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list orders past their returns: %w", err)
	}
	return ids, nil
}

func (r *PostgresReturnRepository) CloseReturns(ctx context.Context, orderID string, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locked string
	err = tx.QueryRow(ctx, `SELECT id FROM orders WHERE id = $1 FOR UPDATE SKIP LOCKED`, orderID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock order %q: %w", orderID, err)
	}
	var sellerID string
	var allGoodsUndone bool
	err = tx.QueryRow(ctx, markReturnsClosedSQL, now, now.Add(-ReturnClaimWindow), orderID, openCashStates).Scan(&sellerID, &allGoodsUndone)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("close returns of order %q: %w", orderID, err)
	}
	if r.closedOutbox != nil {
		row, err := r.closedOutbox(orderID, sellerID, allGoodsUndone, now)
		if err != nil {
			return false, fmt.Errorf("build returns closed outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit tx: %w", err)
	}
	return true, nil
}
