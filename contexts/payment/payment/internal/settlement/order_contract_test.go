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

	handle("return_refunded", &orderv1.ReturnRefunded{})
	wantPayment(sold.ID, store.PaymentStatusPartiallyRefunded, 120000)
	afterReturn := map[string]int64{
		store.LedgerTypeOrderSettlement: 310000, store.LedgerTypeCommission: -14000, store.LedgerTypeRefundDeduction: -120000,
		store.LedgerTypeCommissionReversal: 5600, store.LedgerTypePlatformVoucherClawback: -4000,
	}
	ledger(afterReturn)

	open, err := p.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: "order-2", BuyerID: "buyer-1", Amount: 300000})
	if err != nil {
		t.Fatal(err)
	}
	handle("order_cancelled_unpaid", &orderv1.OrderCancelled{})
	wantPayment(open.ID, store.PaymentStatusCancelled, 0)

	cancelled := f.paid(t, "order-3", 300000)
	handle("order_cancelled_paid", &orderv1.OrderCancelled{})
	wantPayment(cancelled.ID, store.PaymentStatusRefunded, 300000)
	ledger(afterReturn)
}
