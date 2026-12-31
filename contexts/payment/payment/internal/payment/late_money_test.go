package payment_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	onItsWay     = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	notCollected = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED
	paidOut      = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
	stuck        = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK
	byHand       = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND
)

func (r *attemptRig) wantLateRefund(orderID string, status store.ProviderRefundStatus) {
	r.t.Helper()
	ctx := context.Background()
	tx, err := r.svc.GetPayment(ctx, "", orderID)
	if err != nil || len(tx.Refunds) != 1 || tx.Refunds[0].Amount != 392000 || tx.Refunds[0].ProviderStatus != status {
		r.t.Fatalf("payment of %s: %+v, %v, want one refund of 392000 that is %v", orderID, tx.Refunds, err, status)
	}
	var refunds, amount, sellerLines int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*), COALESCE(sum(p.amount), 0) FROM provider_refunds p
		JOIN payment_undos u ON u.transfer_id = p.id WHERE u.order_id = $1`, orderID).Scan(&refunds, &amount); err != nil {
		r.t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ledger_entries WHERE owner_id = $1`, "seller-"+orderID).Scan(&sellerLines); err != nil {
		r.t.Fatal(err)
	}
	if refunds != 1 || amount != 392000 || sellerLines != 0 {
		r.t.Fatalf("%s: %d transfers of %d and %d entries of the seller, want one of 392000 and none", orderID, refunds, amount, sellerLines)
	}
}

func TestLateMoneyIsToldOnTheUndo(t *testing.T) {
	for name, c := range map[string]struct {
		order     string
		moneyIn   func(r *attemptRig, attemptID string)
		cancelled bool
		before    bool
		answers   []paymentv1.UndoTransferState
		state     store.PaymentStatus
	}{
		"after the undo was booked": {cancelled: true, answers: []paymentv1.UndoTransferState{notCollected, onItsWay, paidOut}},
		"before the undo was read":  {cancelled: true, before: true, answers: []paymentv1.UndoTransferState{onItsWay, paidOut}},
		"as a settlement that won":  {before: true, answers: []paymentv1.UndoTransferState{onItsWay, paidOut}},
	} {
		t.Run(name, func(t *testing.T) {
			r := postgresAttemptRig(t)
			r.order("o1", 392000, func(o *orderv1.Order) { o.XuAmount = 37000 })
			a := r.start("o1")
			if c.cancelled {
				r.orders.orders["o1"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
			}
			if c.before {
				r.complete(a.ID, payment.MockPaid)
				bookUnpaidCancel(t, r, "o1", 392000, 37000)
			} else {
				bookUnpaidCancel(t, r, "o1", 392000, 37000)
				r.complete(a.ID, payment.MockPaid)
			}
			r.wantLateRefund("o1", store.ProviderRefundRequested)
			r.sweep()
			r.wantLateRefund("o1", store.ProviderRefundSucceeded)
			r.wantAnswers("cancel:o1", c.answers...)
			for _, got := range r.answers("cancel:o1")[len(c.answers)-2:] {
				if got.GetLateMoney() != 392000 {
					t.Fatalf("answer %v, want late money of 392000", got)
				}
			}
			var named bool
			if err := r.pool.QueryRow(context.Background(), `SELECT payment_id = (SELECT id FROM payment_transactions WHERE order_id = 'o1')
				FROM payment_undos WHERE undo_id = 'cancel:o1'`).Scan(&named); err != nil || !named {
				t.Fatalf("the undo does not name its payment: %v", err)
			}

			r.complete(a.ID, payment.MockPaid)
			r.sweep()
			r.wantAnswers("cancel:o1", c.answers...)
			var loose int64
			if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM provider_refunds p
				WHERE NOT EXISTS (SELECT 1 FROM payment_undos u WHERE u.transfer_id = p.id)`).Scan(&loose); err != nil || loose != 1 {
				t.Fatalf("%d transfers without an undo, %v, want the second payment", loose, err)
			}
		})
	}
}

func TestLateMoneyAndTheCancelAtOnce(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	for i := range 50 {
		id := fmt.Sprintf("o%d", i)
		r.order(id, 392000)
		a := r.start(id)
		if i%2 == 0 {
			r.orders.orders[id].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, _, err := r.svc.CompleteMockPayment(ctx, a.ID, payment.MockPaid); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() { bookUnpaidCancel(t, r, id, 392000, 0) })
		wg.Wait()
		r.clock.add(2 * time.Minute)
		if err := r.svc.SweepPayments(ctx); err != nil {
			t.Fatal(err)
		}
		var transfers, named int
		if err := r.pool.QueryRow(ctx, `SELECT count(*), count(u.undo_id) FROM provider_refunds p
			JOIN provider_receipts c ON c.provider = p.provider AND c.provider_txn_id = p.provider_txn_id
			LEFT JOIN payment_undos u ON u.transfer_id = p.id AND u.late_money = 392000
			WHERE c.attempt_id = $1`, a.ID).Scan(&transfers, &named); err != nil {
			t.Fatal(err)
		}
		if transfers != 1 || named != 1 {
			t.Fatalf("run %d: %d transfers, %d named by the undo, want 1 and 1", i, transfers, named)
		}
	}
}
