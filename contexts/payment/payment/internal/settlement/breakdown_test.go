package settlement_test

import (
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type breakdown struct{ items, shipping, shop, platform *int64 }

func amt(v int64) *int64 { return &v }

func paidBreakdownRecord(t *testing.T, orderID string, total int64, b breakdown, seller string) rec {
	t.Helper()
	ev := &orderv1.OrderPaidEvent{
		OrderId: orderID, BuyerId: "buyer", TotalAmount: total, Currency: "VND", PaidAt: timestamppb.Now(),
		Items:         []*orderv1.OrderLineItemFact{{ListingId: "l", SellerId: seller, Quantity: 1, UnitPrice: total}},
		ItemsSubtotal: b.items, ShippingFee: b.shipping, ShopDiscountAmount: b.shop, PlatformDiscountAmount: b.platform,
	}
	return rec{Key: orderID, Value: envelope(t, settlement.OrderPaidEventType, "paid-"+orderID, ev)}
}

func TestAnEventWithoutTheBreakdownIsParked(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		f.paid(t, "o1", 320000)
		f.paid(t, "o2", 1000)
		bare := rec{Key: "o1", Value: envelope(t, settlement.OrderPaidEventType, "paid-o1", &orderv1.OrderPaidEvent{
			OrderId: "o1", BuyerId: "buyer", TotalAmount: 320000, Currency: "VND", PaidAt: timestamppb.Now(),
			Items: []*orderv1.OrderLineItemFact{{ListingId: "l", SellerId: "s1", Quantity: 1, UnitPrice: 320000}},
		})}
		o := feed(t, f, bare, paidRecord(t, "o2", 1000, "s1"))
		if got := o.parked(); len(got) != 1 || got[0] != "o1" || o.loop.attemptsOf("o1") != 1 {
			t.Fatalf("parked %v after %d attempts", got, o.loop.attemptsOf("o1"))
		}
		if got := f.entries(t, "s1")[store.LedgerTypeOrderSettlement]; len(got) != 1 || got[0].ReferenceID != "o2" {
			t.Fatalf("credits: %+v", got)
		}
	})
}

func TestConsumer_PlatformVoucherIsCreditedToTheSellerOnTopOfThePaidAmount(t *testing.T) {
	f := newFixture(t)
	f.paid(t, "o1", 320000)
	dlq := feed(t, f, paidBreakdownRecord(t, "o1", 320000,
		breakdown{items: amt(300000), shipping: amt(30000), shop: amt(0), platform: amt(10000)}, "s1"))
	wantNoDLQ(t, dlq)
	got := f.entries(t, "s1")[store.LedgerTypeOrderSettlement]
	if len(got) != 1 || got[0].Amount != 330000 || got[0].ReferenceID != "o1" {
		t.Fatalf("credits: %+v, want one of 330000 referencing o1", got)
	}
}

func TestConsumer_InconsistentBreakdownIsParkedAndWritesNothing(t *testing.T) {
	cases := map[string]breakdown{
		"shop discount above subtotal": {items: amt(300000), shipping: amt(30000), shop: amt(400000), platform: amt(0)},
		"negative platform discount":   {items: amt(300000), shipping: amt(30000), shop: amt(0), platform: amt(-1)},
		"negative shipping":            {items: amt(300000), shipping: amt(-5), shop: amt(0), platform: amt(0)},
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.paid(t, "bad", 300000)
			f.paid(t, "good", 100000)
			dlq := feed(t, f,
				paidBreakdownRecord(t, "bad", 300000, b, "s1"),
				paidBreakdownRecord(t, "good", 100000,
					breakdown{items: amt(100000), shipping: amt(0), shop: amt(0), platform: amt(0)}, "s1"))
			if got := dlq.parked(); len(got) != 1 || got[0] != "bad" {
				t.Fatalf("dlq %v, want [bad]", got)
			}
			if n := dlq.loop.attemptsOf("bad"); n != 1 {
				t.Fatalf("bad record attempts %d, want 1 (permanent)", n)
			}
			credits := f.entries(t, "s1")[store.LedgerTypeOrderSettlement]
			if len(credits) != 1 || credits[0].Amount != 100000 {
				t.Fatalf("credits %+v, want only the later paid order's 100000", credits)
			}
		})
	}
}

func TestConsumer_CommissionBaseExcludesShippingAndThePlatformVoucher(t *testing.T) {
	p := fake.NewInMemoryPaymentRepository()
	l := fake.NewInMemoryLedgerRepository()
	svc, err := payment.NewService(p, fake.NewInMemoryWalletRepository(l), noOrders{}, quiet,
		fake.NewInMemoryTxWriter(p), fake.NewInMemoryAttemptStore(p, fake.NewInMemoryTxWriter(p)), l, fake.NewInMemorySettlementLedger(p, l), payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{svc: svc, payments: p, ledger: l}
	f.paid(t, "o1", 320000)
	dlq := feed(t, f, paidBreakdownRecord(t, "o1", 320000,
		breakdown{items: amt(300000), shipping: amt(30000), shop: amt(0), platform: amt(10000)}, "s1"))
	wantNoDLQ(t, dlq)
	got := f.entries(t, "s1")
	commission := got[store.LedgerTypeCommission]
	if len(commission) != 1 || commission[0].Amount != -15000 || commission[0].ReferenceID != "o1" {
		t.Fatalf("commission: %+v, want one of -15000 referencing %s", commission, "o1")
	}
	credits := got[store.LedgerTypeOrderSettlement]
	if len(credits) != 1 || credits[0].Amount != 330000 {
		t.Fatalf("credits: %+v, want one of 330000", credits)
	}
}
