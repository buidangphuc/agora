package reconcile_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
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
	pool, err := pgxpool.New(t.Context(), testkit.MigratedDB(t).App)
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
		PaidOnline: status != orderv1.OrderStatus_ORDER_STATUS_PENDING,
		OrderId:    id, Status: status, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO, SellerId: "s",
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
	req := store.RefundRequest{PaymentID: t.ID, Key: key, Source: source, SourceID: key, Requested: amount, Mode: mode}
	if mode == store.RefundClamp {
		stored, err := r.pay.GetTransaction(r.t.Context(), t.ID)
		if err != nil {
			r.t.Fatal(err)
		}
		var platform int64
		if view, err := r.settle.OrderSettlement(r.t.Context(), t.OrderID); err == nil {
			platform = view.Credited - stored.Value()
		}
		req.Value, req.Undo = amount, storetest.Sums(stored.Value(), stored.RefundedValue()+amount, platform)
	}
	if _, err := r.settle.ApplyRefund(r.t.Context(), req); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) payout(key string, outcome store.PayoutStatus) string {
	r.t.Helper()
	for id := range r.book.byID {
		if err := r.settle.ReleaseOrder(r.t.Context(), id, "s", time.Now()); err != nil {
			r.t.Fatal(err)
		}
	}
	p, err := r.wallets.RequestPayoutTx(r.t.Context(), store.PayoutRequest{
		SellerID: "s", Amount: 10, BankCode: "VCB", AccountNumber: "1", AccountName: "A", IdempotencyKey: key,
	})
	if err != nil {
		r.t.Fatal(err)
	}
	if outcome != store.PayoutStatusPending {
		if _, err := r.wallets.ResolvePayoutTx(r.t.Context(), p.ID, outcome, "", "admin", false); err != nil {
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

func (r *moneyRig) undo(t store.PaymentTransaction, key string, value, goodsPaid, goodsUndone, voucherUndone int64, all bool) {
	r.t.Helper()
	req := store.RefundRequest{
		PaymentID: t.ID, Key: key, Source: store.RefundSourceReturn, SourceID: key, Requested: value, Value: value, Mode: store.RefundClamp,
		Undo: &store.UndoSums{GoodsPaid: goodsPaid, GoodsUndone: goodsUndone, VoucherUndone: voucherUndone, AllGoods: all},
	}
	if _, err := r.settle.ApplyRefund(r.t.Context(), req); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) undone() {
	r.t.Helper()
	after := r.credited("undone", 60000, 40000, 10000)
	r.undo(after, "return:u1", 30000, 90000, 20000, 2222, false)
	r.undo(after, "return:u2", 70000, 90000, 90000, 10000, true)

	r.order("undone-early", orderv1.OrderStatus_ORDER_STATUS_COMPLETED, 60000, 40000, 10000)
	early := r.paid("undone-early", 60000, 40000)
	r.undo(early, "return:u3", 30000, 90000, 20000, 2222, false)
	r.undo(early, "return:u4", 10000, 90000, 30000, 3333, false)
	r.credit("undone-early", 110000, 10000)
}

func TestRefundsByGoodsAndByValueAreBothRight(t *testing.T) {
	r := newMoneyRig(t)
	p := r.credited("o1", 60000, 40000, 10000)
	r.refund(p, "rpc:d", store.RefundSourceSellerOrAdmin, store.RefundClamp, 10000)
	r.undo(p, "return:r1", 20000, 90000, 30000, 3333, false)
	r.undo(p, "return:r2", 30000, 90000, 60000, 6666, false)
	r.want()
	r.exec(`UPDATE wallet_ledger SET amount = amount - 1 WHERE type = 'COMMISSION_REVERSAL' AND reference_id = 'return:r2'`)
	r.want(subject(reconcile.RuleRefundEntry, p.ID))
	r.exec(`UPDATE wallet_ledger SET amount = amount + 1 WHERE type = 'COMMISSION_REVERSAL' AND reference_id = 'return:r2'`)
	r.want()
}

func TestConsistentBooksGiveNoItem(t *testing.T) {
	r := newMoneyRig(t)
	r.undone()
	part := r.credited("part", 1000, 50, 100)
	r.refund(part, "rpc:a", store.RefundSourceSellerOrAdmin, store.RefundClamp, 300)
	r.credited("xu-only", 0, 500, 0)
	returned := r.credited("returned", 2000, 0, 0)
	r.refund(returned, "return:r1", store.RefundSourceReturn, store.RefundClamp, 2000)
	r.book.byID["returned"].Status = orderv1.OrderStatus_ORDER_STATUS_COMPLETED
	r.mixedRefunds()
	r.cashOrders()
	r.book.byID["returned"].RefundedReturns = []*orderv1.RefundedReturn{{ReturnId: "r1", UndoId: "return:r1", RefundAmount: 2000}}
	r.order("cancelled", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 700, 0, 0)
	r.refund(r.paid("cancelled", 700, 0), "cancel:cancelled", store.RefundSourceOrderCancel, store.RefundRemainder, 0)
	r.order("waiting", orderv1.OrderStatus_ORDER_STATUS_PENDING, 900, 0, 0)
	r.order("never-paid", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 900, 0, 0).PaidOnline = false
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
	r.book.byID["pending"].PaidOnline = true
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
	r.book.byID["o1"].RefundedReturns = []*orderv1.RefundedReturn{{ReturnId: "r1", UndoId: "return:r1", RefundAmount: 100}}
	r.want(subject(reconcile.RuleReturnRefund, "o1/r1"))
}

func TestAGoodwillRefundWithoutABookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	p := r.credited("o1", 1000, 0, 0)
	r.book.byID["o1"].RefundedReturns = []*orderv1.RefundedReturn{{UndoId: "rpc:g1", RefundAmount: 100}}
	r.want(subject(reconcile.RuleReturnRefund, "o1/g1"))
	r.refund(p, "rpc:g1", store.RefundSourceSellerOrAdmin, store.RefundClamp, 100)
	r.want()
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
	r.refund(sum, "rpc:sum", store.RefundSourceSellerOrAdmin, store.RefundClamp, 100)
	r.refund(entry, "rpc:entry", store.RefundSourceSellerOrAdmin, store.RefundClamp, 100)
	r.exec(`UPDATE payment_transactions SET refunded_amount = 90 WHERE id = $1`, sum.ID)
	r.exec(`DELETE FROM wallet_ledger WHERE type = 'REFUND_DEDUCTION' AND reference_id = 'rpc:entry'`)
	want := []job.Subject{subject(reconcile.RuleRefundEntry, sum.ID), subject(reconcile.RuleRefundEntry, entry.ID)}
	for name, damage := range map[string]string{
		"xu-sum":     `UPDATE payment_transactions SET refunded_xu = refunded_xu - 1 WHERE id = $1`,
		"xu-entry":   `DELETE FROM wallet_ledger WHERE type = 'XU_CLAWBACK' AND reference_id IN (SELECT id FROM payment_refunds WHERE payment_id = $1)`,
		"commission": `UPDATE wallet_ledger SET amount = amount + 1 WHERE type = 'COMMISSION_REVERSAL' AND reference_id IN (SELECT id FROM payment_refunds WHERE payment_id = $1)`,
		"voucher":    `DELETE FROM wallet_ledger WHERE type = 'PLATFORM_VOUCHER_CLAWBACK' AND reference_id IN (SELECT id FROM payment_refunds WHERE payment_id = $1)`,
	} {
		p := r.credited(name, 60000, 40000, 10000)
		r.refund(p, "rpc:"+name, store.RefundSourceSellerOrAdmin, store.RefundClamp, 50000)
		r.exec(damage, p.ID)
		want = append(want, subject(reconcile.RuleRefundEntry, p.ID))
	}
	split := r.credited("split", 60000, 40000, 0)
	r.refund(split, "rpc:split", store.RefundSourceSellerOrAdmin, store.RefundClamp, 50000)
	r.exec(`UPDATE payment_transactions SET refunded_amount = 30001, refunded_xu = 19999 WHERE id = $1`, split.ID)
	r.exec(`UPDATE payment_refunds SET amount = 30001, xu_amount = 19999 WHERE payment_id = $1`, split.ID)
	r.exec(`UPDATE wallet_ledger SET amount = -30001 WHERE type = 'REFUND_DEDUCTION' AND reference_id = 'rpc:split'`)
	r.exec(`UPDATE wallet_ledger SET amount = -19999 WHERE type = 'XU_CLAWBACK' AND reference_id = 'rpc:split'`)
	r.want(append(want, subject(reconcile.RuleRefundEntry, split.ID))...)
}

func TestAWrongPayoutBookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.credited("o1", 1000, 0, 0)
	debit, reversal := r.payout("p1", store.PayoutStatusPending), r.payout("p2", store.PayoutStatusRejected)
	r.exec(`DELETE FROM wallet_ledger WHERE id = (SELECT ledger_entry_id FROM payout_requests WHERE id = $1)`, debit)
	r.exec(`DELETE FROM wallet_ledger WHERE reference_id = $1`, store.PayoutReversalReference(reversal))
	r.want(subject(reconcile.RulePayoutEntry, debit), subject(reconcile.RulePayoutEntry, reversal))
}

func (r *moneyRig) mixedRefunds() {
	r.t.Helper()
	after := r.credited("mixed", 60000, 40000, 10000)
	r.refund(after, "rpc:m1", store.RefundSourceSellerOrAdmin, store.RefundClamp, 33333)
	r.refund(after, "rpc:m2", store.RefundSourceSellerOrAdmin, store.RefundClamp, 1)

	r.order("early", orderv1.OrderStatus_ORDER_STATUS_COMPLETED, 60000, 40000, 10000)
	early := r.paid("early", 60000, 40000)
	r.refund(early, "rpc:e1", store.RefundSourceSellerOrAdmin, store.RefundClamp, 33333)
	r.refund(early, "rpc:e2", store.RefundSourceSellerOrAdmin, store.RefundClamp, 66667)
	r.credit("early", 110000, 10000)

	r.refund(r.credited("xu-part", 0, 500, 0), "rpc:x1", store.RefundSourceSellerOrAdmin, store.RefundClamp, 200)

	r.credited("voucher-kept", 0, 0, 300)
	r.refund(r.credited("voucher-back", 0, 0, 300), "cancel:voucher-back", store.RefundSourceOrderCancel, store.RefundRemainder, 0)
	r.book.byID["voucher-back"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED

	r.credited("cash-method", 1000, 0, 0)
	r.book.byID["cash-method"].PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
}

func (r *moneyRig) cashOrder(id string, status orderv1.OrderStatus, cash, xu, voucher int64, returns ...*orderv1.ValuedReturn) *orderv1.OrderMoney {
	o := r.order(id, status, cash, xu, voucher)
	o.PaidOnline, o.PaymentMethod, o.ValuedReturns = false, paymentv1.PaymentMethod_PAYMENT_METHOD_COD, returns
	return o
}

func (r *moneyRig) completed(id string, cash, xu, voucher int64) {
	r.t.Helper()
	if err := r.settle.CreditCodShare(r.t.Context(), store.CodSale{OrderID: id, SellerID: "s", Cash: cash, Xu: xu, Voucher: voucher}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) reversed(orderID, returnID string, xu, voucher int64) *orderv1.ValuedReturn {
	r.t.Helper()
	if err := r.settle.ReverseCodShare(r.t.Context(), store.CodShareReversal{ReturnID: returnID, OrderID: orderID, SellerID: "s", Xu: xu, Voucher: voucher}); err != nil {
		r.t.Fatal(err)
	}
	return &orderv1.ValuedReturn{ReturnId: returnID, XuAmount: xu, PlatformDiscountAmount: voucher}
}

const orderCompleted = orderv1.OrderStatus_ORDER_STATUS_COMPLETED

func (r *moneyRig) cashOrders() {
	r.t.Helper()
	r.cashOrder("cod-cash", orderCompleted, 1000, 0, 0, &orderv1.ValuedReturn{ReturnId: "nothing"})
	r.completed("cod-cash", 1000, 0, 0)
	before := r.reversed("cod-share", "cr1", 200, 50)
	r.completed("cod-share", 600, 400, 100)
	r.cashOrder("cod-share", orderCompleted, 600, 400, 100, before, r.reversed("cod-share", "cr2", 100, 25))
	r.cashOrder("cod-shipped", orderv1.OrderStatus_ORDER_STATUS_SHIPPED, 600, 400, 100, r.reversed("cod-shipped", "cr3", 200, 50))
	r.cashOrder("cod-cancelled", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 600, 400, 100)
}

func TestAWrongPlatformShareOfACashOrderIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.cashOrder("unsold", orderCompleted, 1000, 0, 0)
	r.cashOrder("amount", orderCompleted, 600, 400, 0)
	r.completed("amount", 600, 400, 0)
	r.exec(`UPDATE wallet_ledger SET amount = 399 WHERE type = 'COD_PLATFORM_SHARE' AND reference_id = 'amount'`)
	r.cashOrder("cancelled", orderv1.OrderStatus_ORDER_STATUS_CANCELLED, 600, 400, 0)
	r.completed("cancelled", 600, 400, 0)
	r.completed("returned", 600, 400, 0)
	lost := r.reversed("returned", "lost", 100, 0)
	r.exec(`DELETE FROM wallet_ledger WHERE type = 'COD_SHARE_REVERSAL' AND reference_id = 'lost'`)
	r.cashOrder("returned", orderCompleted, 600, 400, 0, lost, &orderv1.ValuedReturn{ReturnId: "unknown", XuAmount: 100})
	want := []job.Subject{
		subject(reconcile.RuleCodShare, "unsold"), subject(reconcile.RuleCodShare, "amount"), subject(reconcile.RuleCodShare, "cancelled"),
		subject(reconcile.RuleCodShare, "returned/lost"), subject(reconcile.RuleCodShare, "returned/unknown"),
	}
	r.want(slices.Clone(want)...)
	r.book.changed = nil
	r.wantIn(job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, []job.Subject{want[0], want[4]}, want[0], want[3], want[4])
}

func TestHowAnOrderWasPaidDecidesTheRules(t *testing.T) {
	r := newMoneyRig(t)
	handed := r.order("handed-over", orderCompleted, 1000, 0, 0)
	handed.PaidOnline = false
	paid := r.order("cash-paid-online", orderCompleted, 1000, 0, 0)
	paid.PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	r.order("behind", orderv1.OrderStatus_ORDER_STATUS_SHIPPED, 1000, 0, 0).PaidOnline = false
	r.paid("behind", 1000, 0)
	r.want(subject(reconcile.RuleCodShare, "handed-over"), subject(reconcile.RuleOrderPayment, "cash-paid-online"), subject(reconcile.RulePaymentOrder, "behind"))
}

func TestTheCheckNeedsNoMoreThanRowRights(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderv1.OrderStatus_ORDER_STATUS_PAID, 1000, 0, 0)
	r.mixedRefunds()
	r.cashOrders()
	j, err := job.New(job.Options{Pool: r.pool, Rules: reconcile.Rules, Check: reconcile.Money(r.book, store.NewReconcileBooks(r.pool))})
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	var out strings.Builder
	if err := job.Command(t.Context(), j, []string{"-from", today, "-to", time.Now().Add(24 * time.Hour).Format("2006-01-02")}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 difference(s)") {
		t.Errorf("output = %q, want one difference", out.String())
	}
	if err := j.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
}
