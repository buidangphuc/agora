package settlement_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type xuRig struct {
	fixture
	t    *testing.T
	pool *pgxpool.Pool
	h    *settlement.Handler
}

func newXuRig(t *testing.T) xuRig {
	t.Helper()
	pool := migratedPool(t)
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	p, l := store.NewPostgresPaymentRepository(pool), store.NewPostgresLedgerRepository(pool)
	svc, err := payment.NewService(p, store.NewPostgresWalletRepository(pool, storetest.Money(pool)), noOrders{}, quiet, store.NewPgTxWriter(pool, ob),
		store.NewPgAttemptStore(pool, ob, events.UndoAnswerRow, storetest.Money(pool)), l, storetest.PostgresLedger(pool), payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	return xuRig{fixture: fixture{svc: svc, payments: p, ledger: l, pool: pool}, t: t, pool: pool, h: settlement.NewHandler(svc, quiet)}
}

func (r xuRig) handle(recs ...rec) {
	r.t.Helper()
	for _, x := range recs {
		if err := r.h.Handle(context.Background(), toRecord(x)); err != nil {
			r.t.Fatalf("%s: %v", x.Key, err)
		}
	}
}

func (r xuRig) paymentOf(orderID string) store.PaymentTransaction {
	r.t.Helper()
	got, err := r.payments.GetTransactionByOrderID(context.Background(), orderID)
	if err != nil {
		r.t.Fatalf("payment of %s: %v", orderID, err)
	}
	return got
}

func (r xuRig) count(sql string, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

func (r xuRig) wantSums(seller string, want map[string]int64) {
	r.t.Helper()
	got := map[string]int64{}
	for typ, entries := range r.entries(r.t, seller) {
		for _, e := range entries {
			got[typ] += e.Amount
		}
	}
	if len(got) != len(want) {
		r.t.Fatalf("%s has %v, want %v", seller, got, want)
	}
	for typ, amount := range want {
		if got[typ] != amount {
			r.t.Fatalf("%s has %v, want %v", seller, got, want)
		}
	}
}

func placedRecord(t *testing.T, orderID string, method paymentv1.PaymentMethod, total, xu int64) rec {
	t.Helper()
	return rec{Key: orderID, Value: envelope(t, settlement.OrderPlacedEventType, "placed-"+orderID, &orderv1.OrderPlaced{
		OrderId: orderID, BuyerId: "buyer", SellerId: "seller-" + orderID, PaymentMethod: method,
		TotalAmount: total, XuAmount: xu, Currency: "VND", PlacedAt: timestamppb.Now(),
	})}
}

const notNeeded = paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED

func goods(items, shop, platform int64) breakdown {
	return breakdown{items: amt(items), shipping: amt(0), shop: amt(shop), platform: amt(platform)}
}

func TestAFreeOrderIsSettledOnceByItsPlacement(t *testing.T) {
	r := newXuRig(t)
	placed := placedRecord(t, "free", notNeeded, 0, 100000)
	r.handle(placed, placed, placedRecord(t, "cod", paymentv1.PaymentMethod_PAYMENT_METHOD_COD, 5000, 0))
	got := r.paymentOf("free")
	if got.Status != store.PaymentStatusPaid || got.Amount != 0 || got.XuAmount != 100000 || got.BuyerID != "buyer" || got.Method != store.PaymentMethodNotNeeded {
		t.Fatalf("payment %+v, want one PAID payment of 0 with 100000 xu", got)
	}
	if n := r.count(`SELECT count(*) FROM payment_transactions`); n != 1 {
		t.Fatalf("%d payments, want 1", n)
	}
	if n := r.count(`SELECT count(*) FROM payment_outbox_events WHERE aggregate_id = 'free'`); n != 1 {
		t.Fatalf("%d PaymentSettled rows, want 1", n)
	}
	for name, bad := range map[string]rec{
		"a total to pay": placedRecord(t, "bad", notNeeded, 1, 0),
		"no order":       placedRecord(t, "", notNeeded, 0, 0),
	} {
		if err := r.h.Handle(context.Background(), toRecord(bad)); !isPermanent(err) {
			t.Errorf("%s: %v, want a permanent error", name, err)
		}
	}
}

func TestAFreeOrderCancelledWhilePendingCreditsNobody(t *testing.T) {
	r := newXuRig(t)
	cancelled := r.cancelled("free", byNothing, sale{xu: 100000}, 0)
	r.handle(placedRecord(t, "free", notNeeded, 0, 100000), cancelled, cancelled)
	if got := r.paymentOf("free"); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 0 || got.RefundedXu != 100000 {
		t.Fatalf("payment %+v, want it refunded", got)
	}
	r.wantSums("seller-free", nil)
}

func TestTheSellerGetsTheSameWithAndWithoutXu(t *testing.T) {
	r := newXuRig(t)
	for id, xu := range map[string]int64{"plain": 0, "mixed": 40000, "free": 100000} {
		if xu == 100000 {
			r.handle(placedRecord(t, id, notNeeded, 0, xu))
		} else {
			tx, err := r.payments.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: id, BuyerID: "buyer", Amount: 100000 - xu, XuAmount: xu})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.payments.UpdateTransactionStatus(context.Background(), tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
				t.Fatal(err)
			}
		}
		paid := paidBreakdownRecord(t, id, 100000-xu, goods(100000, 0, 0), "seller-"+id)
		r.handle(paid, paid)
		r.wantSums("seller-"+id, map[string]int64{store.LedgerTypeOrderSettlement: 100000, store.LedgerTypeCommission: -5000})
	}
}

func TestAnOrderCoveredByAVoucherIsCredited(t *testing.T) {
	r := newXuRig(t)
	r.handle(
		placedRecord(t, "platform", notNeeded, 0, 0), paidBreakdownRecord(t, "platform", 0, goods(100000, 0, 100000), "seller-platform"),
		placedRecord(t, "shop", notNeeded, 0, 0), paidBreakdownRecord(t, "shop", 0, goods(100000, 100000, 0), "seller-shop"),
		r.cancelled("shop", byProvider, sale{}, 0),
	)
	r.wantSums("seller-platform", map[string]int64{store.LedgerTypeOrderSettlement: 100000, store.LedgerTypeCommission: -5000})
	r.wantSums("seller-shop", nil)
	if got := r.paymentOf("shop"); got.Status != store.PaymentStatusRefunded {
		t.Fatalf("payment %+v, want it refunded", got)
	}
}

func TestCancellingAFreePaidOrderTakesTheCreditBack(t *testing.T) {
	for name, cancelFirst := range map[string]bool{"after the credit": false, "before the credit": true} {
		t.Run(name, func(t *testing.T) {
			r := newXuRig(t)
			r.handle(placedRecord(t, "free", notNeeded, 0, 40000))
			paid := paidBreakdownRecord(t, "free", 0, goods(100000, 0, 60000), "seller-free")
			cancelled := r.cancelled("free", byProvider, sale{xu: 40000, platform: 60000}, 0)
			if cancelFirst {
				r.handle(cancelled, paid, cancelled, paid)
			} else {
				r.handle(paid, cancelled, paid, cancelled)
			}
			if got := r.paymentOf("free"); got.Status != store.PaymentStatusRefunded {
				t.Fatalf("payment %+v, want it refunded", got)
			}
			r.wantSums("seller-free", map[string]int64{
				store.LedgerTypeOrderSettlement: 100000, store.LedgerTypeXuClawback: -40000, store.LedgerTypePlatformVoucherClawback: -60000,
				store.LedgerTypeCommission: -5000, store.LedgerTypeCommissionReversal: 5000,
			})
			if n := r.count(`SELECT count(*) FROM payment_undos WHERE money = 0 AND xu = 40000 AND kind = 'cancel' AND state = 'booked'`); n != 1 {
				t.Fatalf("%d refunds of 0 dong and 40000 xu, want 1", n)
			}
		})
	}
}

func TestTheCancelOfAFreeOrderWithOtherXuIsRefused(t *testing.T) {
	r := newXuRig(t)
	r.handle(placedRecord(t, "free", notNeeded, 0, 40000), paidBreakdownRecord(t, "free", 0, goods(40000, 0, 0), "seller-free"),
		r.cancelled("free", byProvider, sale{xu: 40001}, 0))
	if got := r.paymentOf("free"); got.Status != store.PaymentStatusPaid {
		t.Fatalf("payment %+v, want PAID", got)
	}
	if n := r.count(`SELECT count(*) FROM payment_undos WHERE code = 'sale_mismatch'`); n != 1 {
		t.Fatalf("%d refusals, want 1", n)
	}
	r.wantSums("seller-free", map[string]int64{store.LedgerTypeOrderSettlement: 40000, store.LedgerTypeCommission: -2000})
}

func TestAPlacementAfterTheCancelSettlesNothing(t *testing.T) {
	r := newXuRig(t)
	cancelOf := func(order string) rec {
		return r.part(orderv1.UndoKind_UNDO_KIND_CANCEL, orderv1.UndoChannel_UNDO_CHANNEL_NONE, order, "", sale{xu: 40000}, 0, 40000)
	}
	r.handle(cancelOf("free"), placedRecord(t, "free", notNeeded, 0, 40000))
	if n := r.count(`SELECT count(*) FROM payment_transactions`); n != 0 {
		t.Fatalf("%d payments, want 0", n)
	}
	if n := r.count(`SELECT count(*) FROM payment_outbox_events WHERE event_type = 'platform.payment.v1.PaymentSettled'`); n != 0 {
		t.Fatalf("%d PaymentSettled rows, want 0", n)
	}
	for i := range 50 {
		order := fmt.Sprintf("at-once-%d", i)
		var wg sync.WaitGroup
		for _, x := range []rec{cancelOf(order), placedRecord(t, order, notNeeded, 0, 40000)} {
			wg.Go(func() {
				if err := r.h.Handle(context.Background(), toRecord(x)); err != nil {
					t.Errorf("%s: %v", order, err)
				}
			})
		}
		wg.Wait()
	}
	if n := r.count(`SELECT count(*) FROM payment_transactions WHERE status <> $1`, store.PaymentStatusRefunded); n != 0 {
		t.Fatalf("%d payments that are not REFUNDED", n)
	}
}
