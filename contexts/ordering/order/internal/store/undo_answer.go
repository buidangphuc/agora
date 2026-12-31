package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	askAgainAfter       = 10 * time.Minute
	askAgainHourly      = time.Hour
	askAgainForTransfer = 24 * time.Hour
)

// UndoAnswer is what payment says about an undo.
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

// MoneyStateAfter is the money state of an undo with channel and current once payment reports transfer.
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

const answeredMoneySQL = `(CASE channel WHEN 'provider' THEN COALESCE(NULLIF($9::text, ''), money_state)
	WHEN 'none' THEN COALESCE(NULLIF($10::text, ''), money_state) ELSE money_state END)`

const answeredBookingSQL = `(CASE WHEN booking_state = 'booked' THEN 'booked' ELSE $4::text END)`

const applyUndoAnswerSQL = `UPDATE order_undos SET
		booking_state = ` + answeredBookingSQL + `,
		answer_code = CASE WHEN ` + answeredBookingSQL + ` = 'booked' THEN '' ELSE $5::text END,
		answer_version = $3, commission_back = $6, seller_net = $7, late_money = $8,
		money_state = ` + answeredMoneySQL + `,
		money_state_at = CASE WHEN ` + answeredMoneySQL + ` <> money_state THEN $11::timestamptz ELSE money_state_at END,
		next_ask_at = CASE
			WHEN ` + answeredBookingSQL + ` <> 'booked' THEN NULL
			WHEN ` + answeredMoneySQL + ` IN ('on_the_way', 'stuck') THEN $12::timestamptz
			WHEN borne_by = 'agora' AND money_state = 'cash_done' AND NOT $14::boolean THEN $13::timestamptz
		END,
		updated_at = $11::timestamptz
	WHERE id = $1 AND order_id = $2 AND answer_version < $3`

// ApplyUndoAnswer keeps a when it is newer than the last one. false: it was not.
func (r *PostgresOrderRepository) ApplyUndoAnswer(ctx context.Context, a UndoAnswer, now time.Time) (bool, error) {
	provider := MoneyStateAfter(orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED, a.Transfer)
	none := MoneyStateAfter(orderv1.UndoChannel_UNDO_CHANNEL_NONE, orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED, a.Transfer)
	tag, err := r.pool.Exec(ctx, applyUndoAnswerSQL, a.UndoID, a.OrderID, a.Version, enumtext.Of(a.Booking), enumtext.Of(a.Code),
		a.CommissionBack, a.SellerNet, a.LateMoney, enumtext.Of(provider), enumtext.Of(none),
		now, now.Add(askAgainForTransfer), now.Add(askAgainAfter), a.CashDone)
	if err != nil {
		return false, fmt.Errorf("keep the answer to undo %q: %w", a.UndoID, err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	var known bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_undos WHERE id = $1 AND order_id = $2)`, a.UndoID, a.OrderID).Scan(&known); err != nil {
		return false, fmt.Errorf("read undo %q: %w", a.UndoID, err)
	}
	if !known {
		return false, ErrUndoNotFound
	}
	return false, nil
}
