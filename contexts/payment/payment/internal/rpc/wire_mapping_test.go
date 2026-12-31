package rpc_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type legacyRefunds struct{ store.SettlementLedger }

func (legacyRefunds) ListRefunds(context.Context, string) ([]store.Refund, error) {
	return []store.Refund{{ID: "legacy:1", Source: store.RefundSourceLegacy, SourceID: "1", RequestedAmount: 5, Amount: 5}}, nil
}

func TestEachAutomaticRefundNamesItsSourceOnTheWire(t *testing.T) {
	st := newStores()
	svc := st.service(t, nil)
	h := newHandler(t, svc, permissiveAudit)
	st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 500000, Status: store.PaymentStatusPaid})
	if err := storetest.Returned(t.Context(), svc, "order-1", "return-1", 200000); err != nil {
		t.Fatal(err)
	}
	if err := svc.RefundCancelledOrder(t.Context(), "order-1"); err != nil {
		t.Fatal(err)
	}
	if err := storetest.Returned(t.Context(), svc, "order-1", "return-2", 200000); err != nil {
		t.Fatal(err)
	}
	res, err := h.GetPayment(userCtx("buyer-1"), &paymentv1.GetPaymentRequest{OrderId: "order-1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		source             paymentv1.PaymentRefundSource
		sourceID           string
		requested, applied int64
	}{
		{paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN, "return-1", 200000, 200000},
		{paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_ORDER_CANCEL, "order-1", 300000, 300000},
		{paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN, "return-2", 200000, 0},
	}
	got := res.GetTransaction().GetRefunds()
	if len(got) != len(want) {
		t.Fatalf("refunds %v, want %d", got, len(want))
	}
	for i, w := range want {
		r := got[i]
		if r.GetSource() != w.source || r.GetSourceId() != w.sourceID || r.GetRequestedAmount() != w.requested || r.GetAmount() != w.applied {
			t.Errorf("refund %d is %v, want %+v", i, r, w)
		}
	}
}

func TestALegacyRefundNamesItsSourceOnTheWire(t *testing.T) {
	st := newStores()
	st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 5, Status: store.PaymentStatusRefunded})
	h := st.handlerWith(t, storeOverrides{settlement: legacyRefunds{st.settlement}})
	res, err := h.GetPayment(userCtx("buyer-1"), &paymentv1.GetPaymentRequest{OrderId: "order-1"})
	if err != nil {
		t.Fatal(err)
	}
	refunds := res.GetTransaction().GetRefunds()
	if len(refunds) != 1 || refunds[0].GetSource() != paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_LEGACY {
		t.Fatalf("refunds %v, want one LEGACY", refunds)
	}
}

func TestEveryStoredPaymentStatusKeepsItsNameOnTheWire(t *testing.T) {
	for stored, want := range map[store.PaymentStatus]paymentv1.PaymentStatus{
		store.PaymentStatusPending:           paymentv1.PaymentStatus_PAYMENT_STATUS_PENDING,
		store.PaymentStatusPaid:              paymentv1.PaymentStatus_PAYMENT_STATUS_PAID,
		store.PaymentStatusFailed:            paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED,
		store.PaymentStatusRefunded:          paymentv1.PaymentStatus_PAYMENT_STATUS_REFUNDED,
		store.PaymentStatusPartiallyRefunded: paymentv1.PaymentStatus_PAYMENT_STATUS_PARTIALLY_REFUNDED,
		store.PaymentStatusCancelled:         paymentv1.PaymentStatus_PAYMENT_STATUS_CANCELLED,
	} {
		t.Run(want.String(), func(t *testing.T) {
			st := newStores()
			tx := st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 5, Status: stored})
			res, err := st.handlerWith(t, storeOverrides{}).GetPayment(userCtx("buyer-1"), &paymentv1.GetPaymentRequest{Id: tx.ID})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.GetTransaction().GetStatus(); got != want {
				t.Fatalf("status %v, want %v", got, want)
			}
		})
	}
}
