package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// WithTransfer is the row after its transfer moved; false when nothing changed.
func (r UndoRow) WithTransfer(status ProviderRefundStatus, byHand bool, now time.Time) (UndoRow, bool) {
	state := TransferStateOf(status, byHand)
	if state == r.Transfer {
		return r, false
	}
	r.Transfer, r.Version, r.ChangedAt = state, r.Version+1, now
	return r, true
}

// WithLateMoney is the row of an unpaid cancel after money arrived for it; false when it does not take that money.
func (r UndoRow) WithLateMoney(u Unmatched, now time.Time) (UndoRow, bool) {
	if !r.Booked() || r.Undo.Channel != orderv1.UndoChannel_UNDO_CHANNEL_NONE || r.TransferID != "" {
		return r, false
	}
	r.PaymentID, r.TransferID, r.LateMoney, r.Transfer = u.TransactionID, UnmatchedRefundID(u.ID), u.Amount, transferOnItsWay
	r.Version, r.ChangedAt = r.Version+1, now
	return r, true
}

func tellTransfer(ctx context.Context, tx pgx.Tx, ob *outbox.Store, answer AnswerFn, transferID string, status ProviderRefundStatus, byHand bool) error {
	p := &pgUndoTx{ctx: ctx, tx: tx, outbox: ob, answer: answer}
	rows, err := p.undos(`WHERE transfer_id = $1 FOR UPDATE`, transferID)
	if err != nil || len(rows) == 0 {
		return err
	}
	r, changed := rows[0].WithTransfer(status, byHand, time.Now().UTC())
	return p.saveAndAnswer(r, changed)
}

func tellLateMoney(ctx context.Context, tx pgx.Tx, ob *outbox.Store, answer AnswerFn, orderID string, u Unmatched) error {
	p := &pgUndoTx{ctx: ctx, tx: tx, outbox: ob, answer: answer}
	rows, err := p.undos(`WHERE undo_id = $1 FOR UPDATE`, "cancel:"+orderID)
	if err != nil || len(rows) == 0 {
		return err
	}
	r, changed := rows[0].WithLateMoney(u, time.Now().UTC())
	return p.saveAndAnswer(r, changed)
}

func tellLoose(ctx context.Context, tx pgx.Tx, money *SellerMoney, refundID string) error {
	var c UnmatchedChange
	var reason, status string
	var byHand bool
	err := tx.QueryRow(ctx, `SELECT u.id, a.buyer_id, a.method, u.amount, u.reason, p.status, p.paid_by_hand, p.version,
			COALESCE(t.order_id, (SELECT MIN(x.order_id) FROM payment_attempt_items i JOIN payment_transactions x ON x.id = i.transaction_id
				WHERE i.attempt_id = a.id HAVING COUNT(*) = 1), '')
		FROM provider_refunds p
		JOIN unmatched_money u ON u.id = p.unmatched_id
		JOIN provider_receipts r ON r.provider = u.provider AND r.provider_txn_id = u.provider_txn_id
		JOIN payment_attempts a ON a.id = r.attempt_id
		LEFT JOIN payment_transactions t ON t.id = u.transaction_id
		WHERE p.id = $1 AND (u.reason <> $2 OR EXISTS (SELECT 1 FROM unmatched_money e
			WHERE e.transaction_id = u.transaction_id AND e.reason = $2 AND (e.created_at, e.id) < (u.created_at, u.id)))`,
		refundID, wordOf(UnmatchedOrderCancelled)).Scan(&c.ID, &c.BuyerID, &c.Method, &c.Amount, &reason, &status, &byHand, &c.Version, &c.OrderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read loose money: %w", err)
	}
	c.Reason, c.State = parseWord[UnmatchedReason](reason), TransferStateOf(parseWord[ProviderRefundStatus](status), byHand)
	c.At = time.Now().UTC()
	return money.TellUnmatched(ctx, tx, c)
}

func (p *pgUndoTx) saveAndAnswer(r UndoRow, changed bool) error {
	if !changed {
		return nil
	}
	if err := p.SaveUndo(r); err != nil {
		return err
	}
	_, err := emit(p, r)
	return err
}
