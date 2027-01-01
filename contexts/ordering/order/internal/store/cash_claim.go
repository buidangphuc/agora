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

// CashMove is the states from which a call moves a cash, and where to.
type CashMove struct {
	From []orderv1.UndoMoneyState
	To   orderv1.UndoMoneyState
}

// CashMoves is the table of the calls that move the cash of an undo.
var CashMoves = map[orderv1.UndoAction]CashMove{
	orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID: {
		From: []orderv1.UndoMoneyState{orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES},
		To:   orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
	},
	orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH: {
		From: []orderv1.UndoMoneyState{
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
		},
		To: orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
	},
	orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH: {
		From: []orderv1.UndoMoneyState{
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
		},
		To: orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED,
	},
}

// ReportCashPaid records that the seller says he gave the buyer the cash of a decided return.
func (r *PostgresReturnRepository) ReportCashPaid(ctx context.Context, returnID string, by By) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, by, cashMove{CashMove: CashMoves[orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID], reported: true})
}

// ConfirmCash records that the buyer has the cash of a decided return.
func (r *PostgresReturnRepository) ConfirmCash(ctx context.Context, returnID string, by By) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, by, cashMove{CashMove: CashMoves[orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH]})
}

// CloseCash ends a cash that the seller still owes without a payment.
func (r *PostgresReturnRepository) CloseCash(ctx context.Context, returnID, note string, by By) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, by, cashMove{CashMove: CashMoves[orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH], note: note})
}

// FinishReportedCash ends a report that the buyer did not answer.
func (r *PostgresReturnRepository) FinishReportedCash(ctx context.Context, returnID string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM}, cashMove{CashMove: CashMove{
		From: []orderv1.UndoMoneyState{orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID},
		To:   orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
	}})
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
	CashMove
	note     string
	reported bool
}

func (r *PostgresReturnRepository) moveCash(ctx context.Context, returnID string, by By, move cashMove) (OrderReturn, error) {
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
	if u.MoneyState == move.To {
		return ret, nil
	}
	if !slices.Contains(move.From, u.MoneyState) {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	before := u
	u.MoneyState = move.To
	if err := tx.QueryRow(ctx, `UPDATE order_undos SET money_state = $2, money_state_at = now(),
			cash_reported_at = CASE WHEN $3 THEN now() ELSE cash_reported_at END,
			cash_close_note = CASE WHEN $4 = '' THEN cash_close_note ELSE $4 END,
			next_ask_at = CASE WHEN $2 = 'cash_done' AND booking_state = 'booked' AND borne_by = 'agora' THEN $5::timestamptz ELSE next_ask_at END
		WHERE id = $1 RETURNING money_state_at, cash_reported_at`,
		u.ID, enumtext.Of(u.MoneyState), move.reported, move.note, time.Now().Add(askAgainAfter)).Scan(&u.MoneyStateAt, &u.CashReportedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("move the cash of return %q: %w", returnID, err)
	}
	if err := tx.QueryRow(ctx, `UPDATE order_returns SET updated_at = now() WHERE id = $1 RETURNING updated_at`, returnID).Scan(&ret.UpdatedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("touch return %q: %w", returnID, err)
	}
	if err := (stageWriter{r.outbox, r.progressedOutbox}).writeStageChange(ctx, tx, before, u, o, by, u.MoneyStateAt); err != nil {
		return OrderReturn{}, err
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
