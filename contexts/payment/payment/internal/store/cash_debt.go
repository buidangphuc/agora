package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// CashDebt is one row of cash_debts.
type CashDebt struct {
	UndoID, OrderID, SellerID string
	Amount                    int64
	Closed                    bool
}

func owesCash(u Undo) bool {
	return u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && u.Money > 0
}

// SetCashDebt opens or closes the debt of the cash of r, as its stored state and the state of the message say.
func SetCashDebt(tx UndoTx, r UndoRow, state orderv1.UndoMoneyState, now time.Time) error {
	u := r.Undo.Undo
	switch {
	case finalCash(r.CashState):
		if err := tx.LockSeller(u.SellerID); err != nil {
			return err
		}
		return tx.CloseCashDebt(u.ID, now)
	case r.CashState == 0 && state == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED && u.SellerID != "" && u.Money > 0:
		if err := tx.LockSeller(u.SellerID); err != nil {
			return err
		}
		return tx.OpenCashDebt(r, now)
	}
	return nil
}

func (p *pgUndoTx) OpenCashDebt(r UndoRow, now time.Time) error {
	u := r.Undo.Undo
	if _, err := p.tx.Exec(p.ctx, `INSERT INTO cash_debts (undo_id, order_id, seller_id, amount, opened_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (undo_id) DO UPDATE SET seller_id = EXCLUDED.seller_id, amount = EXCLUDED.amount
		WHERE cash_debts.closed_at IS NULL AND (cash_debts.seller_id, cash_debts.amount) IS DISTINCT FROM (EXCLUDED.seller_id, EXCLUDED.amount)`,
		u.ID, u.OrderID, u.SellerID, u.Money, now); err != nil {
		return fmt.Errorf("open cash debt: %w", err)
	}
	return nil
}

func (p *pgUndoTx) CloseCashDebt(undoID string, now time.Time) error {
	if _, err := p.tx.Exec(p.ctx, `UPDATE cash_debts SET closed_at = $2 WHERE undo_id = $1 AND closed_at IS NULL`, undoID, now); err != nil {
		return fmt.Errorf("close cash debt: %w", err)
	}
	return nil
}

func (p *pgUndoTx) DropCashDebt(undoID string) error {
	if _, err := p.tx.Exec(p.ctx, `DELETE FROM cash_debts WHERE undo_id = $1 AND closed_at IS NULL`, undoID); err != nil {
		return fmt.Errorf("drop cash debt: %w", err)
	}
	return nil
}

// OrdersWithOpenDebt returns the ids, after the given one, of the orders with an open cash debt.
func (b *ReconcileBooks) OrdersWithOpenDebt(ctx context.Context, after string, limit int) ([]string, error) {
	rows, err := b.pool.Query(ctx, `SELECT DISTINCT order_id FROM cash_debts
		WHERE closed_at IS NULL AND order_id > $1 ORDER BY order_id LIMIT $2`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("read orders with an open debt: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read orders with an open debt: %w", err)
	}
	return ids, nil
}
