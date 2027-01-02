package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type CashMove struct {
	From []orderv1.UndoMoneyState
	To   orderv1.UndoMoneyState
}

var CashMoves = map[orderv1.UndoAction]CashMove{
	orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID: {
		From: []orderv1.UndoMoneyState{
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
		},
		To: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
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
func (r *PostgresReturnRepository) CloseCash(ctx context.Context, returnID string, reason orderv1.CaseCloseReason, note string, by By) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, by, cashMove{CashMove: CashMoves[orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH], reason: reason, note: note})
}

// FinishReportedCash ends a report that the buyer did not answer.
func (r *PostgresReturnRepository) FinishReportedCash(ctx context.Context, returnID string) (OrderReturn, error) {
	return r.moveCash(ctx, returnID, By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM}, cashMove{CashMove: CashMove{
		From: []orderv1.UndoMoneyState{orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID},
		To:   orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
	}, sweep: true})
}

var reportedCashSQL = fmt.Sprintf(`SELECT u.return_id FROM order_undos u
	WHERE u.money_state = '%s' AND u.money_state_at <= $1::timestamptz - interval '%d seconds'
	  AND NOT EXISTS (SELECT 1 FROM order_dispute_holds h
	      WHERE h.order_id = u.order_id AND h.return_id = u.return_id AND (h.closed_at IS NULL OR h.dispute_until > $1))
	ORDER BY u.money_state_at, u.id LIMIT $2`,
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID), int64(CashAnswerWindow.Seconds()))

func (r *PostgresReturnRepository) ListReportedCash(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, reportedCashSQL, now, limit)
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
	reason   orderv1.CaseCloseReason
	note     string
	reported bool
	sweep    bool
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
	byOrder, err := readHolds(ctx, tx, []string{o.ID})
	if err != nil {
		return OrderReturn{}, err
	}
	holds := byOrder[returnID]
	if err := move.refusedBy(holds, time.Now()); err != nil {
		return OrderReturn{}, err
	}
	u.setHolds(holds)
	before := u
	if holds, err = endHolds(ctx, tx, o.ID, returnID, holds, move.To, time.Now()); err != nil {
		return OrderReturn{}, err
	}
	u.MoneyState = move.To
	u.setHolds(holds)
	ret.setHolds(holds)
	if ret, err = r.writeCash(ctx, tx, o, ret, before, u, by, move); err != nil {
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

func (m cashMove) refusedBy(h Holds, now time.Time) error {
	closes := m.To == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED && h.Open() != nil
	until := h.Until()
	sweeps := m.sweep && (h.Open() != nil || until != nil && until.After(now))
	if closes || sweeps {
		return ErrReturnStatusConflict
	}
	return nil
}

func CashHeld(h Holds, to orderv1.UndoMoneyState, sweep bool, now time.Time) error {
	return cashMove{CashMove: CashMove{To: to}, sweep: sweep}.refusedBy(h, now)
}

func CashEndedHolds(h Holds, to orderv1.UndoMoneyState, now time.Time) Holds {
	out := slices.Clone(h)
	for i := range out {
		out[i].Until = nil
		if out[i].ClosedAt == nil && to == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE {
			out[i].ClosedAt, out[i].End = &now, HoldCashConfirmed
		}
	}
	return out
}

const EndCashHoldsSQL = `UPDATE order_dispute_holds SET dispute_until = NULL,
			closed_at = CASE WHEN closed_at IS NULL AND $3 THEN $2::timestamptz ELSE closed_at END,
			close_reason = CASE WHEN closed_at IS NULL AND $3 THEN $4 ELSE close_reason END
		WHERE order_id = $5 AND return_id = $1`

func endHolds(ctx context.Context, tx pgx.Tx, orderID, returnID string, h Holds, to orderv1.UndoMoneyState, now time.Time) (Holds, error) {
	if len(h) == 0 {
		return h, nil
	}
	if _, err := tx.Exec(ctx, EndCashHoldsSQL, returnID, now, to == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, string(HoldCashConfirmed), orderID); err != nil {
		return nil, fmt.Errorf("end the holds of return %q: %w", returnID, err)
	}
	return CashEndedHolds(h, to, now), nil
}

func (r *PostgresReturnRepository) writeCash(ctx context.Context, tx pgx.Tx, o Order, ret OrderReturn, before, u Undo, by By, move cashMove) (OrderReturn, error) {
	if err := tx.QueryRow(ctx, `UPDATE order_undos SET money_state = $2, money_state_at = t.at,
			cash_reported_at = CASE WHEN $3 THEN t.at ELSE cash_reported_at END,
			cash_close_note = CASE WHEN $4 = '' THEN cash_close_note ELSE $4 END,
			close_reason = CASE WHEN $11 = '' THEN close_reason ELSE $11 END,
			ruled_at = CASE WHEN $2::text = $9 THEN t.at ELSE ruled_at END,
			next_ask_at = CASE WHEN $2::text = $6 AND booking_state = $7 AND borne_by = $8
				OR ($2::text = $9 OR ruled_at IS NOT NULL) AND booking_state <> $10 THEN $5::timestamptz ELSE next_ask_at END
		FROM (SELECT clock_timestamp() AS at) t
		WHERE id = $1 RETURNING money_state_at, cash_reported_at, ruled_at`,
		u.ID, enumtext.Of(u.MoneyState), move.reported, move.note, time.Now().Add(askAgainAfter),
		cashDoneState, bookedState, bornByAgora, enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED),
		enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED), enumtext.Of(move.reason)).Scan(&u.MoneyStateAt, &u.CashReportedAt, &u.RuledAt); err != nil {
		return OrderReturn{}, fmt.Errorf("move the cash of return %q: %w", ret.ID, err)
	}
	if err := tx.QueryRow(ctx, `UPDATE order_returns SET updated_at = now() WHERE id = $1 RETURNING updated_at`, ret.ID).Scan(&ret.UpdatedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("touch return %q: %w", ret.ID, err)
	}
	if err := (stageWriter{r.outbox, r.progressedOutbox}).writeStageChange(ctx, tx, before, u, o, by, u.MoneyStateAt); err != nil {
		return OrderReturn{}, err
	}
	if move.reason != 0 {
		u.CloseReason, u.CloseNote = move.reason, move.note
	}
	ret.Undo = &u
	return ret, nil
}
