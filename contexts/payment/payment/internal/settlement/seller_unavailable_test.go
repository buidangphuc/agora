package settlement_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func unavailableRecord(t *testing.T, orderID string, from orderv1.OrderStatus) rec {
	t.Helper()
	return rec{Key: orderID + "-cancel", Value: envelope(t, settlement.OrderCancelledEventType, "cancel-"+orderID, &orderv1.OrderCancelled{
		OrderId: orderID, BuyerId: "buyer", SellerId: "s1", PreviousStatus: from, TotalAmount: 500000, Currency: "VND",
		ReasonCode: orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE,
	})}
}

func TestSellerUnavailableRefundsAPaidOrderOnce(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "O-1", 500000)
		c := unavailableRecord(t, "O-1", stPaid)
		dlq := feed(t, f, paidRecord(t, "O-1", 500000, "s1"), c, c)
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantRefund(t, tx.ID, "cancel:O-1", 500000)
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"cancel:O-1": -500000})
		wantNoDLQ(t, dlq)
	})
}

func TestSellerUnavailableRefundsAPaymentSettledJustBeforeAPendingCancel(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "O-2", 500000)
		c := unavailableRecord(t, "O-2", stPending)
		dlq := feed(t, f, c, c)
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantRefund(t, tx.ID, "cancel:O-2", 500000)
		if e := f.entries(t, "s1"); len(e) != 0 {
			t.Fatalf("ledger entries %+v, want no seller credit", e)
		}
		wantNoDLQ(t, dlq)
	})
}

func TestSellerUnavailableMovesNoMoneyForAnUnpaidOrder(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.open(t, "O-3", 500000, store.PaymentStatusPending)
		dlq := feed(t, f, unavailableRecord(t, "O-3", stPending), unavailableRecord(t, "O-cod", stPending))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusCancelled || got.RefundedAmount != 0 {
			t.Fatalf("payment: %+v", got)
		}
		if n := len(f.refundRows(t, tx.ID)); n != 0 {
			t.Fatalf("%d refund rows, want 0", n)
		}
		wantNoDLQ(t, dlq)
	})
}
