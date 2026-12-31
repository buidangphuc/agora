package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// ReportCashPaid records that the seller says he gave the buyer the cash of a decided return.
func (r *PostgresReturnRepository) ReportCashPaid(ctx context.Context, returnID string) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if r.codFlagRule.enabled() {
		if err := lockSellerOfReturn(ctx, tx, returnID); err != nil {
			return OrderReturn{}, err
		}
	}
	o, err := lockReturnOrder(ctx, tx, returnID)
	if err != nil {
		return OrderReturn{}, err
	}
	ret, err := lockReturn(ctx, tx, returnID)
	if err != nil {
		return OrderReturn{}, err
	}
	var u Undo
	err = scanUndo(tx.QueryRow(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE return_id = $1 FOR UPDATE`, returnID), &u)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	if err != nil {
		return OrderReturn{}, fmt.Errorf("lock the undo of return %q: %w", returnID, err)
	}
	ret.Undo = &u
	switch u.MoneyState {
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
		return ret, nil
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:
	default:
		return OrderReturn{}, ErrReturnStatusConflict
	}
	u.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	if err := tx.QueryRow(ctx, `UPDATE order_undos SET money_state = $2, money_state_at = now(), cash_reported_at = now()
		WHERE id = $1 RETURNING money_state_at, cash_reported_at`, u.ID, enumtext.Of(u.MoneyState)).Scan(&u.MoneyStateAt, &u.CashReportedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("report the cash of return %q: %w", returnID, err)
	}
	if err := tx.QueryRow(ctx, `UPDATE order_returns SET updated_at = now() WHERE id = $1 RETURNING updated_at`, returnID).Scan(&ret.UpdatedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("touch return %q: %w", returnID, err)
	}
	if r.settledOutbox != nil {
		row, err := r.settledOutbox(ret, o.Currency)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build return settled outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	if r.codFlagRule.enabled() {
		if err := r.codFlagRule.raise(ctx, tx, ret.SellerID); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}
