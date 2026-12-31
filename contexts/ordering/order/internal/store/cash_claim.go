package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// ReportCashPaid records that the seller says he gave the buyer the cash of a decided return.
func (r *PostgresReturnRepository) ReportCashPaid(ctx context.Context, returnID string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, cashMove{
		from: []orderv1.UndoMoneyState{orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES},
		to:   orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID, reported: true,
	})
}

// ConfirmCash records that the buyer has the cash of a decided return.
func (r *PostgresReturnRepository) ConfirmCash(ctx context.Context, returnID string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, cashMove{from: []orderv1.UndoMoneyState{
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
	}, to: orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE})
}

// CloseCash ends a cash that the seller still owes without a payment.
func (r *PostgresReturnRepository) CloseCash(ctx context.Context, returnID, note string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, cashMove{from: []orderv1.UndoMoneyState{
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
	}, to: orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED, note: note})
}

// FinishReportedCash ends a report that the buyer did not answer.
func (r *PostgresReturnRepository) FinishReportedCash(ctx context.Context, returnID string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, cashMove{
		from: []orderv1.UndoMoneyState{orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID},
		to:   orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
	})
}

func (r *PostgresReturnRepository) ListReportedCash(ctx context.Context, before time.Time, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT return_id FROM order_undos WHERE money_state = $1 AND money_state_at <= $2
		ORDER BY money_state_at, id LIMIT $3`, enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID), before, limit)
	if err != nil {
		return nil, fmt.Errorf("list reported cash: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list reported cash: %w", err)
	}
	return ids, nil
}

type cashMove struct {
	from     []orderv1.UndoMoneyState
	to       orderv1.UndoMoneyState
	note     string
	reported bool
}

func (r *PostgresReturnRepository) moveCash(ctx context.Context, returnID string, move cashMove) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	raisesFlag := move.reported && r.codFlagRule.enabled()
	if raisesFlag {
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
	if u.MoneyState == move.to {
		return ret, nil
	}
	if !slices.Contains(move.from, u.MoneyState) {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	previous := u.MoneyState
	u.MoneyState = move.to
	if err := tx.QueryRow(ctx, `UPDATE order_undos SET money_state = $2, money_state_at = now(),
			cash_reported_at = CASE WHEN $3 THEN now() ELSE cash_reported_at END,
			cash_close_note = CASE WHEN $4 = '' THEN cash_close_note ELSE $4 END
		WHERE id = $1 RETURNING money_state_at, cash_reported_at`,
		u.ID, enumtext.Of(u.MoneyState), move.reported, move.note).Scan(&u.MoneyStateAt, &u.CashReportedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("move the cash of return %q: %w", returnID, err)
	}
	if err := tx.QueryRow(ctx, `UPDATE order_returns SET updated_at = now() WHERE id = $1 RETURNING updated_at`, returnID).Scan(&ret.UpdatedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("touch return %q: %w", returnID, err)
	}
	if move.reported && r.settledOutbox != nil {
		row, err := r.settledOutbox(ret, o.Currency)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build return settled outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	if r.progressedOutbox != nil {
		row, err := r.progressedOutbox(u, ret, previous)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build undo progressed outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	if raisesFlag {
		if err := r.codFlagRule.raise(ctx, tx, ret.SellerID); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}
