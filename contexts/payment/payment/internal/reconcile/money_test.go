package reconcile_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const rateBps = 500

type orderBook struct {
	byID    map[string]*orderv1.OrderMoney
	changed []string
	err     error
}

func (b *orderBook) ListOrderMoney(_ context.Context, req *orderv1.ListOrderMoneyRequest, _ ...grpc.CallOption) (*orderv1.ListOrderMoneyResponse, error) {
	if b.err != nil {
		return nil, b.err
	}
	resp := &orderv1.ListOrderMoneyResponse{}
	if ids := req.GetOrderIds(); len(ids) > 0 {
		for _, id := range ids {
			if o, ok := b.byID[id]; ok {
				resp.Orders = append(resp.Orders, o)
			}
		}
		return resp, nil
	}
	rest := b.changed
	if c := req.GetCursor(); c != "" {
		rest = rest[slices.Index(rest, c)+1:]
	}
	if len(rest) > 1 {
		rest = rest[:1]
		resp.NextCursor = rest[0]
	}
	for _, id := range rest {
		resp.Orders = append(resp.Orders, b.byID[id])
	}
	return resp, nil
}

type moneyRig struct {
	t       *testing.T
	pool    *pgxpool.Pool
	pay     *store.PostgresPaymentRepository
	settle  *store.PostgresSettlementLedger
	wallets *store.PostgresWalletRepository
	book    *orderBook
}

func newMoneyRig(t *testing.T) *moneyRig {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(t.Context(), dsn, store.Migrations()); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &moneyRig{
		t: t, pool: pool, pay: store.NewPostgresPaymentRepository(pool), settle: store.NewPostgresSettlementLedger(pool),
		wallets: store.NewPostgresWalletRepository(pool), book: &orderBook{byID: map[string]*orderv1.OrderMoney{}},
	}
}

func (r *moneyRig) order(id string, status orderv1.OrderStatus, money, xu, platform int64) *orderv1.OrderMoney {
	o := &orderv1.OrderMoney{
		OrderId: id, Status: status, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO, SellerId: "s",
		TotalAmount: money, XuAmount: xu, PlatformDiscountAmount: platform, ShopDiscountAmount: 100, ItemsSubtotal: money + xu + platform + 100,
	}
	r.book.byID[id] = o
	r.book.changed = append(r.book.changed, id)
	return o
}

func (r *moneyRig) paid(id string, money, xu int64) store.PaymentTransaction {
	r.t.Helper()
	t, err := r.pay.CreateTransaction(r.t.Context(), store.PaymentTransaction{OrderID: id, BuyerID: "b", Amount: money, XuAmount: xu})
	if err != nil {
		r.t.Fatal(err)
	}
	if t, err = r.pay.UpdateTransactionStatus(r.t.Context(), t.ID, store.PaymentStatusPaid, "ref"); err != nil {
		r.t.Fatal(err)
	}
	return t
}

func (r *moneyRig) credited(id string, money, xu, platform int64) store.PaymentTransaction {
	r.t.Helper()
	r.order(id, orderv1.OrderStatus_ORDER_STATUS_PAID, money, xu, platform)
	t := r.paid(id, money, xu)
	r.credit(id, money+xu+platform, platform)
	return t
}

func (r *moneyRig) credit(id string, base, platform int64) {
	r.t.Helper()
	if _, err := r.settle.CreditSettlement(r.t.Context(), id, "s", store.Commissionable{OK: true, PlatformDiscount: platform, Base: base, RateBps: rateBps}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) refund(t store.PaymentTransaction, key, source string, mode store.RefundMode, amount int64) {
	r.t.Helper()
	if _, err := r.settle.ApplyRefund(r.t.Context(), store.RefundRequest{PaymentID: t.ID, Key: key, Source: source, SourceID: key, Requested: amount, Mode: mode}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) payout(key string, outcome store.PayoutStatus) string {
	r.t.Helper()
	p, err := r.wallets.RequestPayoutTx(r.t.Context(), store.Holdback{}, store.PayoutRequest{
		SellerID: "s", Amount: 10, BankCode: "VCB", AccountNumber: "1", AccountName: "A", IdempotencyKey: key,
	})
	if err != nil {
		r.t.Fatal(err)
	}
	if outcome != store.PayoutStatusPending {
		if _, err := r.wallets.ResolvePayoutTx(r.t.Context(), store.Holdback{}, p.ID, outcome, "", "admin"); err != nil {
			r.t.Fatal(err)
		}
	}
	return p.ID
}

func (r *moneyRig) exec(sql string, args ...any) {
	r.t.Helper()
	tag, err := r.pool.Exec(r.t.Context(), sql, args...)
	if err != nil {
		r.t.Fatal(err)
	}
	if tag.RowsAffected() != 1 {
		r.t.Fatalf("%q changed %d rows, want 1", sql, tag.RowsAffected())
	}
}

func (r *moneyRig) find(p job.Period, open ...job.Subject) []job.Difference {
	r.t.Helper()
	found, err := reconcile.Money(r.book, store.NewReconcileBooks(r.pool))(r.t.Context(), p, open)
	if err != nil {
		r.t.Fatal(err)
	}
	return found
}

func (r *moneyRig) want(want ...job.Subject) {
	r.t.Helper()
	r.wantIn(job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}, nil, want...)
}

func (r *moneyRig) wantIn(p job.Period, open []job.Subject, want ...job.Subject) {
	r.t.Helper()
	seen := map[job.Subject]bool{}
	var got []job.Subject
	for _, d := range r.find(p, open...) {
		if d.Ours == "" || d.Theirs == "" {
			r.t.Errorf("%v names only one side: %q, %q", d.Subject, d.Ours, d.Theirs)
		}
		if !seen[d.Subject] {
			seen[d.Subject] = true
			got = append(got, d.Subject)
		}
	}
	order := func(a, b job.Subject) int { return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.ID, b.ID)) }
	slices.SortFunc(got, order)
	slices.SortFunc(want, order)
	if !slices.Equal(got, want) {
		r.t.Fatalf("found %v, want %v", got, want)
	}
}

func subject(rule, id string) job.Subject { return job.Subject{Rule: rule, ID: id} }

func TestConsistentBooksGiveNoItem(t *testing.T) {
	r := newMoneyRig(t)
	part := r.credited("part", 1000, 50, 100)
	r.refund(part, "rpc:a", store.RefundSourceSellerOrAdmin, store.RefundStrict, 300)
	r.credited("xu-only", 0, 500, 0)
	returned := r.credited("returned", 2000, 0, 0)
	r.refund(returned, "return:r1", store.RefundSourceReturn, store.RefundClamp, 2000)
	r.book.byID["returned"].Status = orderv1.OrderStatus_ORDER_STATUS_COMPLETED
	r.book.byID["returned"].RefundedReturns = []*orderv1.RefundedReturn{{ReturnId: "r1", RefundAmount: 2000}}
	r.order("cancelled", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 700, 0, 0)
	r.refund(r.paid("cancelled", 700, 0), "cancel:cancelled", store.RefundSourceOrderCancel, store.RefundRemainder, 0)
	r.order("waiting", orderv1.OrderStatus_ORDER_STATUS_PENDING, 900, 0, 0)
	r.order("never-paid", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 900, 0, 0)
	r.payout("p1", store.PayoutStatusPending)
	r.payout("p2", store.PayoutStatusCompleted)
	r.payout("p3", store.PayoutStatusRejected)
	r.want()
}

func TestAnOrderWithoutItsMoneyIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderv1.OrderStatus_ORDER_STATUS_SHIPPED, 1000, 0, 0)
	r.credited("amount", 1000, 0, 0)
	r.book.byID["amount"].TotalAmount = 999
	r.credited("xu", 1000, 50, 0)
	r.book.byID["xu"].XuAmount = 40
	r.want(subject(reconcile.RuleOrderPayment, "none"), subject(reconcile.RuleOrderPayment, "amount"), subject(reconcile.RuleOrderPayment, "xu"))
}

func TestAPaymentWhoseOrderStayedBehindIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("pending", orderv1.OrderStatus_ORDER_STATUS_PENDING, 1000, 0, 0)
	r.paid("pending", 1000, 0)
	r.order("cancelled", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 1000, 0, 0)
	r.paid("cancelled", 1000, 0)
	r.paid("ghost", 1000, 0)
	r.book.changed = nil
	want := []job.Subject{subject(reconcile.RulePaymentOrder, "pending"), subject(reconcile.RulePaymentOrder, "cancelled"), subject(reconcile.RulePaymentOrder, "ghost")}
	r.want(slices.Clone(want)...)

	old := job.Period{From: time.Now().Add(-240 * time.Hour), To: time.Now().Add(-239 * time.Hour)}
	r.wantIn(old, nil)
	r.wantIn(old, want[:1], want[0])
	r.book.byID["pending"].Status = orderv1.OrderStatus_ORDER_STATUS_PAID
	r.credit("pending", 1000, 0)
	r.wantIn(old, want[:1])

	r.book.err = errors.New("order is down")
	if found, err := reconcile.Money(r.book, store.NewReconcileBooks(r.pool))(t.Context(), old, want); !errors.Is(err, r.book.err) || found != nil {
		t.Fatalf("check = %v, %v; want the error alone", found, err)
	}
}

func TestARefundedReturnWithoutARefundIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.credited("o1", 1000, 0, 0)
	r.book.byID["o1"].RefundedReturns = []*orderv1.RefundedReturn{{ReturnId: "r1", RefundAmount: 100}}
	r.want(subject(reconcile.RuleReturnRefund, "o1/r1"))
}

func TestAWrongSettlementIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderv1.OrderStatus_ORDER_STATUS_PAID, 1000, 0, 0)
	none := r.paid("none", 1000, 0)
	amount, seller, commission := r.credited("amount", 1000, 0, 0), r.credited("seller", 1000, 0, 0), r.credited("commission", 1000, 0, 0)
	r.exec(`UPDATE wallet_ledger SET amount = 999 WHERE type = 'ORDER_SETTLEMENT' AND reference_id = $1`, amount.ID)
	r.book.byID["seller"].SellerId = "other"
	r.exec(`UPDATE wallet_ledger SET amount = amount - 1 WHERE type = 'COMMISSION' AND reference_id = $1`, commission.ID)
	want := []job.Subject{
		subject(reconcile.RuleSettlementEntry, none.ID), subject(reconcile.RuleSettlementEntry, amount.ID),
		subject(reconcile.RuleSettlementEntry, seller.ID), subject(reconcile.RuleSettlementEntry, commission.ID),
	}
	r.want(slices.Clone(want)...)
	r.book.changed = nil
	r.wantIn(job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, want[:1], want[0])
}

func TestAWrongRefundBookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	sum, entry := r.credited("sum", 1000, 0, 0), r.credited("entry", 1000, 0, 0)
	r.refund(sum, "rpc:sum", store.RefundSourceSellerOrAdmin, store.RefundStrict, 100)
	r.refund(entry, "rpc:entry", store.RefundSourceSellerOrAdmin, store.RefundStrict, 100)
	r.exec(`UPDATE payment_transactions SET refunded_amount = 90 WHERE id = $1`, sum.ID)
	r.exec(`DELETE FROM wallet_ledger WHERE type = 'REFUND_DEDUCTION' AND reference_id = 'rpc:entry'`)
	r.want(subject(reconcile.RuleRefundEntry, sum.ID), subject(reconcile.RuleRefundEntry, entry.ID))
}

func TestAWrongPayoutBookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.credited("o1", 1000, 0, 0)
	debit, reversal := r.payout("p1", store.PayoutStatusPending), r.payout("p2", store.PayoutStatusRejected)
	r.exec(`DELETE FROM wallet_ledger WHERE id = (SELECT ledger_entry_id FROM payout_requests WHERE id = $1)`, debit)
	r.exec(`DELETE FROM wallet_ledger WHERE reference_id = $1`, store.PayoutReversalReference(reversal))
	r.want(subject(reconcile.RulePayoutEntry, debit), subject(reconcile.RulePayoutEntry, reversal))
}

func TestCashOnDeliveryIsLeftOut(t *testing.T) {
	r := newMoneyRig(t)
	r.order("cod", orderv1.OrderStatus_ORDER_STATUS_COMPLETED, 1000, 0, 0).PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	r.want()
}
