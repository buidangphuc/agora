package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	askAgainAfter       = 10 * time.Minute
	askAgainHourly      = time.Hour
	askAgainForTransfer = 24 * time.Hour
)

type UndoAnswer struct {
	UndoID, OrderID                      string
	Version                              int32
	Booking                              paymentv1.UndoBookingState
	Code                                 paymentv1.UndoRefusal
	Transfer                             paymentv1.UndoTransferState
	CommissionBack, SellerNet, LateMoney int64
	CashDone                             bool
}

var ErrUndoNotFound = errors.New("undo not found")

var transferMoneyStates = map[paymentv1.UndoTransferState]orderv1.UndoMoneyState{
	paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND: orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND,
	paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY:      orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY,
	paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID:            orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID,
	paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK:           orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK,
	paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND:    orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND,
}

func MoneyStateAfter(channel orderv1.UndoChannel, current orderv1.UndoMoneyState, transfer paymentv1.UndoTransferState) orderv1.UndoMoneyState {
	to, known := transferMoneyStates[transfer]
	switch {
	case !known:
		return current
	case channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		return to
	case channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE && to != orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND:
		return to
	}
	return current
}

type answeredUndo struct {
	Undo
	answerVersion  int32
	commissionBack int64
	nextAsk        *time.Time
}

func answerUndo(u answeredUndo, a UndoAnswer, now time.Time) answeredUndo {
	before, planned := u.Undo, u.nextAsk
	if u.Booking != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
		u.Booking, u.Refusal = a.Booking, a.Code
	}
	if u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
		u.Refusal = paymentv1.UndoRefusal_UNDO_REFUSAL_UNSPECIFIED
	}
	if u.Booking != before.Booking {
		u.BookingAt = now
	}
	u.answerVersion, u.commissionBack, u.SellerNet, u.LateMoney = a.Version, a.CommissionBack, a.SellerNet, a.LateMoney
	u.MoneyState = MoneyStateAfter(u.Channel, u.MoneyState, a.Transfer)
	if u.MoneyState != before.MoneyState {
		u.MoneyStateAt = now
	}
	u.nextAsk = nil
	var wait time.Duration
	switch {
	case u.Booking != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED:
	case u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY, u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK:
		wait = askAgainForTransfer
	case u.BorneBy == orderv1.UndoBearer_UNDO_BEARER_AGORA && before.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE && !a.CashDone:
		wait = askAgainAfter
	}
	if wait > 0 {
		next := now.Add(wait)
		u.nextAsk = &next
	}
	if u.awaitsRuling(a) {
		u.nextAsk = planned
	}
	return u
}

func (u answeredUndo) awaitsRuling(a UndoAnswer) bool {
	if u.Booking != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED || a.CashDone || u.RuledAt == nil {
		return false
	}
	switch u.MoneyState {
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
		return u.RuledAt.After(u.DecidedAt)
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED:
		return true
	}
	return false
}

func attachCashHolds(ctx context.Context, q rowQuerier, u *Undo) error {
	if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		return nil
	}
	holds, err := readHolds(ctx, q, []string{u.OrderID})
	if err != nil {
		return err
	}
	u.setHolds(holds[u.ReturnID])
	return nil
}

func (r *PostgresOrderRepository) ApplyUndoAnswer(ctx context.Context, a UndoAnswer, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u answeredUndo
	row := tx.QueryRow(ctx, `SELECT `+undoColumns+`, answer_version, next_ask_at FROM order_undos WHERE id = $1 AND order_id = $2 FOR UPDATE`, a.UndoID, a.OrderID)
	err = scanUndo(withColumns{row, []any{&u.answerVersion, &u.nextAsk}}, &u.Undo)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrUndoNotFound
	}
	if err != nil {
		return false, fmt.Errorf("lock undo %q: %w", a.UndoID, err)
	}
	if a.Version <= u.answerVersion {
		return false, nil
	}
	if err := attachCashHolds(ctx, tx, &u.Undo); err != nil {
		return false, err
	}
	after := answerUndo(u, a, now)
	if _, err := tx.Exec(ctx, `UPDATE order_undos SET booking_state = $2, booking_state_at = $3, answer_code = $4, answer_version = $5,
			commission_back = $6, seller_net = $7, late_money = $8, money_state = $9, money_state_at = $10, next_ask_at = $11, updated_at = $12
		WHERE id = $1`, a.UndoID, enumtext.Of(after.Booking), after.BookingAt, enumtext.Of(after.Refusal), after.answerVersion,
		after.commissionBack, after.SellerNet, after.LateMoney, enumtext.Of(after.MoneyState), after.MoneyStateAt, after.nextAsk, now); err != nil {
		return false, fmt.Errorf("keep the answer to undo %q: %w", a.UndoID, err)
	}
	o, err := stageOrder(ctx, tx, a.OrderID)
	if err != nil {
		return false, err
	}
	by := By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM}
	if err := (stageWriter{r.outbox, r.stageOutbox}).writeStageChange(ctx, tx, u.Undo, after.Undo, o, by, now); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit tx: %w", err)
	}
	return true, nil
}
