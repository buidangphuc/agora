package settlement_test

import (
	"context"
	"maps"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheEventsThatOrderProducesMoveTheRightMoney(t *testing.T) {
	p, l := fake.NewInMemoryPaymentRepository(), fake.NewInMemoryLedgerRepository()
	svc, err := payment.NewService(p, fake.NewInMemoryWalletRepository(l), noOrders{}, quiet,
		fake.NewInMemoryTxWriter(p), fake.NewInMemoryAttemptStore(p, fake.NewInMemoryTxWriter(p)), l, fake.NewInMemorySettlementLedger(p, l), payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{svc: svc, payments: p, ledger: l}
	h := settlement.NewHandler(svc, quiet)
	handle := func(name string, payload proto.Message) {
		t.Helper()
		value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/"+name+".golden.json", &eventsv1.EventEnvelope{}, payload)
		if err := h.Handle(context.Background(), toRecord(rec{Value: value})); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	ledger := func(want map[string]int64) {
		t.Helper()
		got := map[string]int64{}
		for typ, entries := range f.entries(t, "seller-1") {
			for _, e := range entries {
				got[typ] += e.Amount
			}
		}
		if !maps.Equal(got, want) {
			t.Fatalf("ledger of the seller %v, want %v", got, want)
		}
	}
	wantPayment := func(id string, status store.PaymentStatus, refunded int64) {
		t.Helper()
		tx, err := p.GetTransaction(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if tx.Status != status || tx.RefundedAmount != refunded {
			t.Fatalf("payment status %d refunded %d, want %d and %d", tx.Status, tx.RefundedAmount, status, refunded)
		}
	}

	sold := f.paid(t, "order-1", 300000)
	handle("order_paid", &orderv1.OrderPaidEvent{})
	ledger(map[string]int64{store.LedgerTypeOrderSettlement: 310000, store.LedgerTypeCommission: -14000})

	voided, err := p.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: "order-2", BuyerID: "buyer-1", Amount: 300000})
	if err != nil {
		t.Fatal(err)
	}
	handle("undo_decided_cancel_none", &orderv1.UndoDecided{})
	wantPayment(voided.ID, store.PaymentStatusCancelled, 0)

	returned := f.paid(t, "order-3", 300000)
	before := map[string]int64{store.LedgerTypeOrderSettlement: 310000, store.LedgerTypeCommission: -14000}
	handle("undo_decided_return_provider", &orderv1.UndoDecided{})
	wantPayment(returned.ID, store.PaymentStatusPartiallyRefunded, 120000)
	ledger(before)

	handle("undo_decided_cancel_provider", &orderv1.UndoDecided{})
	wantPayment(sold.ID, store.PaymentStatusRefunded, 300000)
	ledger(map[string]int64{
		store.LedgerTypeOrderSettlement: 310000, store.LedgerTypeCommission: -14000, store.LedgerTypeRefundDeduction: -300000,
		store.LedgerTypeCommissionReversal: 14000, store.LedgerTypePlatformVoucherClawback: -10000,
	})
}

func TestAParcelThatNeverArrivedMovesTheRightMoney(t *testing.T) {
	for name, c := range map[string]struct {
		paid bool
		left int64
	}{
		"undo_decided_cancel_lost_provider":     {true, 296000},
		"undo_decided_cancel_lost_none":         {false, 280000},
		"undo_decided_cancel_returned_provider": {true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			p, l := fake.NewInMemoryPaymentRepository(), fake.NewInMemoryLedgerRepository()
			svc, err := payment.NewService(p, fake.NewInMemoryWalletRepository(l), noOrders{}, quiet,
				fake.NewInMemoryTxWriter(p), fake.NewInMemoryAttemptStore(p, fake.NewInMemoryTxWriter(p)), l, fake.NewInMemorySettlementLedger(p, l), payment.WithCommissionRate(500))
			if err != nil {
				t.Fatal(err)
			}
			f := fixture{svc: svc, payments: p, ledger: l}
			h := settlement.NewHandler(svc, quiet)
			handle := func(golden string, payload proto.Message) {
				t.Helper()
				value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/"+golden+".golden.json", &eventsv1.EventEnvelope{}, payload)
				if err := h.Handle(context.Background(), toRecord(rec{Value: value})); err != nil {
					t.Fatalf("%s: %v", golden, err)
				}
			}
			if c.paid {
				f.paid(t, "order-1", 300000)
				handle("order_paid", &orderv1.OrderPaidEvent{})
			}
			handle(name, &orderv1.UndoDecided{})
			var left int64
			for _, entries := range f.entries(t, "seller-1") {
				for _, e := range entries {
					left += e.Amount
				}
			}
			if left != c.left {
				t.Fatalf("the seller keeps %d, want %d", left, c.left)
			}
		})
	}
}
