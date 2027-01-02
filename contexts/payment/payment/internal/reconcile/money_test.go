package reconcile_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const rateBps = 500

const (
	orderPending   = orderv1.OrderStatus_ORDER_STATUS_PENDING
	orderPaid      = orderv1.OrderStatus_ORDER_STATUS_PAID
	orderShipped   = orderv1.OrderStatus_ORDER_STATUS_SHIPPED
	orderCompleted = orderv1.OrderStatus_ORDER_STATUS_COMPLETED
	orderCancelled = orderv1.OrderStatus_ORDER_STATUS_CANCELLED

	kindCancel   = orderv1.UndoKind_UNDO_KIND_CANCEL
	kindReturn   = orderv1.UndoKind_UNDO_KIND_RETURN
	kindGoodwill = orderv1.UndoKind_UNDO_KIND_GOODWILL

	viaProvider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
	viaCash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	viaNone     = orderv1.UndoChannel_UNDO_CHANNEL_NONE

	bySeller = orderv1.UndoBearer_UNDO_BEARER_SELLER
	byAgora  = orderv1.UndoBearer_UNDO_BEARER_AGORA
)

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
	t         *testing.T
	db        testkit.DB
	pool      *pgxpool.Pool
	book      *orderBook
	goodsPaid map[string]int64
}

func newMoneyRig(t *testing.T) *moneyRig {
	t.Helper()
	db := testkit.MigratedDB(t)
	pool, err := pgxpool.New(t.Context(), db.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &moneyRig{t: t, db: db, pool: pool, book: &orderBook{byID: map[string]*orderv1.OrderMoney{}}, goodsPaid: map[string]int64{}}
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

func (r *moneyRig) write(b books.Batch, ok bool) {
	r.t.Helper()
	if !ok {
		return
	}
	if err := pgx.BeginFunc(r.t.Context(), r.pool, func(tx pgx.Tx) error {
		_, err := books.Write(r.t.Context(), tx, b)
		return err
	}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *moneyRig) shift(batchID string, from, to books.Account, amount int64) {
	r.t.Helper()
	tag, err := r.pool.Exec(r.t.Context(), `UPDATE ledger_entries SET amount = amount + CASE WHEN account = $2 THEN -$4::bigint ELSE $4::bigint END
		WHERE batch_id = $1 AND account IN ($2, $3)`, batchID, string(from), string(to), amount)
	if err != nil {
		r.t.Fatal(err)
	}
	if tag.RowsAffected() != 2 {
		r.t.Fatalf("batch %s has %d of the entries %s and %s", batchID, tag.RowsAffected(), from, to)
	}
}

func (r *moneyRig) drop(batchID string) {
	r.t.Helper()
	if err := pgx.BeginFunc(r.t.Context(), r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.t.Context(), `DELETE FROM ledger_entries WHERE batch_id = $1`, batchID); err != nil {
			return err
		}
		tag, err := tx.Exec(r.t.Context(), `DELETE FROM ledger_batches WHERE batch_id = $1`, batchID)
		if err == nil && tag.RowsAffected() != 1 {
			r.t.Fatalf("no batch %s", batchID)
		}
		return err
	}); err != nil {
		r.t.Fatal(err)
	}
}

type amounts struct {
	items, shop, shipping, voucher, voucherGoods, xu, money int64
}

func simple(money int64) amounts { return amounts{items: money, money: money} }

var planOrder = amounts{items: 477000, shop: 30000, shipping: 32000, voucher: 50000, voucherGoods: 50000, xu: 37000, money: 392000}

func (r *moneyRig) order(id string, status orderv1.OrderStatus, a amounts) *orderv1.OrderMoney {
	o := &orderv1.OrderMoney{
		PaidOnline: status != orderPending, OrderId: id, Status: status, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
		SellerId: "s", TotalAmount: a.money, XuAmount: a.xu, PlatformDiscountAmount: a.voucher, ShopDiscountAmount: a.shop, ItemsSubtotal: a.items,
	}
	r.goodsPaid[id] = a.items - a.shop - a.voucherGoods
	r.book.byID[id] = o
	r.book.changed = append(r.book.changed, id)
	return o
}

func (r *moneyRig) payment(id string, money, xu int64, status store.PaymentStatus) {
	r.t.Helper()
	r.exec(`INSERT INTO payment_transactions (id, order_id, buyer_id, amount, xu_amount, status) VALUES ($1, $2, 'b', $3, $4, $5)`,
		"pay-"+id, id, money, xu, int32(status))
}

func saleOf(o *orderv1.OrderMoney, cash bool) books.Sale {
	s := books.Sale{
		OrderID: o.GetOrderId(), SellerID: o.GetSellerId(), Money: o.GetTotalAmount(), Xu: o.GetXuAmount(),
		Voucher: o.GetPlatformDiscountAmount(), Cash: cash,
	}
	if !cash {
		s.RateBps = rateBps
		s.Commission = books.CommissionAmount(o.GetItemsSubtotal()-o.GetShopDiscountAmount(), rateBps)
	}
	return s
}

func (r *moneyRig) online(id string, status orderv1.OrderStatus, a amounts) *orderv1.OrderMoney {
	r.t.Helper()
	o := r.order(id, status, a)
	r.payment(id, a.money, a.xu, store.PaymentStatusPaid)
	r.write(saleOf(o, false).Batch())
	return o
}

func (r *moneyRig) cashOrder(id string, status orderv1.OrderStatus, a amounts) *orderv1.OrderMoney {
	o := r.order(id, status, a)
	o.PaidOnline, o.PaymentMethod = false, paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	return o
}

func (r *moneyRig) codSale(o *orderv1.OrderMoney) {
	r.t.Helper()
	r.exec(`INSERT INTO cod_sales (order_id, seller_id, cash_amount, xu_amount, voucher_amount) VALUES ($1, $2, $3, $4, $5)`,
		o.GetOrderId(), o.GetSellerId(), o.GetTotalAmount(), o.GetXuAmount(), o.GetPlatformDiscountAmount())
	r.write(saleOf(o, true).Batch())
}

func (r *moneyRig) sold(id string, a amounts) *orderv1.OrderMoney {
	r.t.Helper()
	o := r.cashOrder(id, orderCompleted, a)
	r.codSale(o)
	return o
}

type part struct {
	id                                                string
	kind                                              orderv1.UndoKind
	channel                                           orderv1.UndoChannel
	bearer                                            orderv1.UndoBearer
	goods, shipping, money, xu, voucher, voucherGoods int64
	allGoods                                          bool
}

var (
	transferWords = map[orderv1.UndoChannel]string{viaProvider: "on_the_way", viaCash: "", viaNone: "not_collected"}
	kindWords     = map[orderv1.UndoKind]string{kindCancel: "cancel", kindReturn: "return", kindGoodwill: "goodwill"}
	channelWords  = map[orderv1.UndoChannel]string{viaProvider: "provider", viaCash: "seller_cash", viaNone: "none"}
	bearerWords   = map[orderv1.UndoBearer]string{bySeller: "seller", byAgora: "agora"}
)

// undo adds a booked undo to order and to payment, with the refund and the transfer of the provider and no batch.
func (r *moneyRig) undo(o *orderv1.OrderMoney, p part) books.Undo {
	r.t.Helper()
	var before, goodsUndone int64
	for _, u := range o.GetUndos() {
		before += u.GetMoney() + u.GetXu()
		goodsUndone += u.GetGoodsValue()
	}
	goodsUndone += p.goods
	orderValue := o.GetTotalAmount() + o.GetXuAmount()
	b := books.Undo{
		ID: p.id, OrderID: o.GetOrderId(), SellerID: o.GetSellerId(), Kind: p.kind, Channel: p.channel, BorneBy: p.bearer,
		Before: before, OrderValue: orderValue, Goods: p.goods, Shipping: p.shipping, Money: p.money, Xu: p.xu,
		Voucher: p.voucher, VoucherGoods: p.voucherGoods, GoodsPaid: r.goodsPaid[o.GetOrderId()], GoodsUndone: goodsUndone, AllGoodsUndone: p.allGoods,
	}
	state := transferWords[p.channel]
	if p.channel == viaProvider && p.money == 0 {
		state = "nothing_to_send"
	}
	var payment, transfer any
	if p.channel == viaProvider {
		payment = "pay-" + o.GetOrderId()
		if p.money > 0 {
			transfer = r.transfer(p.id, p.money)
		}
		r.exec(`UPDATE payment_transactions SET refunded_amount = refunded_amount + $2, refunded_xu = refunded_xu + $3,
			status = CASE WHEN refunded_amount + $2 = amount AND refunded_xu + $3 = xu_amount THEN $4::int ELSE $5::int END WHERE id = $1`,
			payment, p.money, p.xu, int32(store.PaymentStatusRefunded), int32(store.PaymentStatusPartiallyRefunded))
	}
	seq := int32(len(o.GetUndos()) + 1)
	r.exec(`INSERT INTO payment_undos (undo_id, order_id, seller_id, payment_id, transfer_id, seq, kind, channel, borne_by,
			before_value, asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods,
			order_value, goods_paid, goods_undone, all_goods_undone, state, transfer_state, decided_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, 'booked', $22, now())`,
		p.id, b.OrderID, b.SellerID, payment, transfer, seq, kindWords[p.kind], channelWords[p.channel], bearerWords[p.bearer],
		before, p.money+p.xu, p.goods, p.shipping, p.money, p.xu, p.voucher, p.voucherGoods,
		orderValue, b.GoodsPaid, goodsUndone, p.allGoods, state)
	moneyState := orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED
	if p.channel == viaCash {
		moneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
	}
	o.Undos = append(o.Undos, &orderv1.UndoMoney{
		UndoId: p.id, Seq: seq, Kind: p.kind, Channel: p.channel, BorneBy: p.bearer, BeforeValue: before, GoodsValue: p.goods,
		ShippingValue: p.shipping, Money: p.money, Xu: p.xu, PlatformVoucher: p.voucher, PlatformVoucherGoods: p.voucherGoods,
		AllGoodsUndone: p.allGoods, BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED, AnswerVersion: 1, MoneyState: moneyState,
	})
	return b
}

// booked adds the undo and the batch it has on a credited order.
func (r *moneyRig) booked(o *orderv1.OrderMoney, p part) books.Undo {
	r.t.Helper()
	u := r.undo(o, p)
	var commission int64
	if o.GetPaidOnline() {
		commission = saleOf(o, false).Commission
	}
	r.write(u.Batch(commission))
	return u
}

func (r *moneyRig) cashDone(o *orderv1.OrderMoney, undoID string) {
	for _, u := range o.GetUndos() {
		if u.GetUndoId() == undoID {
			u.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
		}
	}
}

func (r *moneyRig) transfer(id string, amount int64) string {
	r.t.Helper()
	r.exec(`INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', $1, 'a', $2, now(), now())`, "txn-"+id, amount)
	r.exec(`INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, next_try_at) VALUES ($1, 'mock', $2, $3, now())`,
		"tr-"+id, "txn-"+id, amount)
	return "tr-" + id
}

func (r *moneyRig) release(o *orderv1.OrderMoney) {
	r.t.Helper()
	o.ReturnsClosedAt = timestamppb.Now()
	r.exec(`INSERT INTO released_orders (order_id, seller_id, released_at) VALUES ($1, $2, now())`, o.GetOrderId(), o.GetSellerId())
}

func (r *moneyRig) payout(id string, status store.PayoutStatus) {
	r.t.Helper()
	r.exec(`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, transfer_code, approved_at, paid_at, reject_reason)
		VALUES ($1, 's', 10, 'VCB', '100001', 'A', $2::int, CASE WHEN $2::int IN (2, 3) THEN 'AGR' || upper(left(replace(gen_random_uuid()::text, '-', ''), 12)) ELSE '' END, CASE WHEN $2::int IN (2, 3) THEN now() END, CASE WHEN $2::int = 3 THEN now() END, CASE WHEN $2::int = 4 THEN 'other' ELSE '' END)`, id, int32(status))
	r.write(books.PayoutBatch(id, "s", 10), true)
	if status == store.PayoutStatusRejected {
		r.write(books.PayoutBackBatch(id, "s", 10), true)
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
	want = slices.Clone(want)
	order := func(a, b job.Subject) int { return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.ID, b.ID)) }
	slices.SortFunc(got, order)
	slices.SortFunc(want, order)
	if !slices.Equal(got, want) {
		r.t.Fatalf("found %v, want %v", got, want)
	}
}

func subject(rule, id string) job.Subject { return job.Subject{Rule: rule, ID: id} }

var (
	firstReturn = part{kind: kindReturn, channel: viaProvider, bearer: bySeller, goods: 82396, money: 75290, xu: 7106, voucher: 10377, voucherGoods: 10377}
	goodwill    = part{kind: kindGoodwill, channel: viaProvider, bearer: bySeller, goods: 20000, money: 18275, xu: 1725, voucher: 2519, voucherGoods: 2519}
	restReturn  = part{
		kind: kindReturn, channel: viaProvider, bearer: bySeller, goods: 294604, shipping: 32000, money: 298435, xu: 28169,
		voucher: 37104, voucherGoods: 37104, allGoods: true,
	}
)

func (p part) named(id string) part { p.id = id; return p }

func (p part) agora() part { p.bearer = byAgora; return p }

func cancelOf(id string, channel orderv1.UndoChannel, a amounts) part {
	return part{
		id: id, kind: kindCancel, channel: channel, bearer: bySeller, goods: a.money + a.xu - a.shipping, shipping: a.shipping,
		money: a.money, xu: a.xu, voucher: a.voucher, voucherGoods: a.voucherGoods, allGoods: true,
	}
}

func (r *moneyRig) planSeries() {
	r.t.Helper()
	o := r.online("plan", orderCompleted, planOrder)
	r.booked(o, firstReturn.named("return:p1"))
	g := r.booked(o, goodwill.named("rpc:p2").agora())
	r.write(g.Compensation(21393))
	last := r.booked(o, restReturn.named("return:p3"))
	r.write(last.CompensationBack(21393))
	r.release(o)

	lost := r.online("lost-online", orderShipped, planOrder)
	lost.Status = orderCancelled
	r.booked(lost, firstReturn.named("return:l1"))
	r.write(r.booked(lost, goodwill.named("rpc:l2").agora()).Compensation(21393))
	parcel := restReturn.named("cancel:lost-online").agora()
	parcel.kind = kindCancel
	r.write(r.booked(lost, parcel).Compensation(347122))
}

func (r *moneyRig) cashSeries() {
	r.t.Helper()
	o := r.sold("cash", amounts{items: 100000, money: 100000})
	first := r.booked(o, part{id: "rpc:c1", kind: kindGoodwill, channel: viaCash, bearer: byAgora, goods: 20000, money: 20000})
	r.cashDone(o, "rpc:c1")
	r.write(first.CompensationCash())
	rest := r.booked(o, part{id: "return:c2", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 80000, money: 80000, allGoods: true})
	r.cashDone(o, "return:c2")
	r.write(rest.CompensationBack(20000))

	with := r.sold("cash-share", amounts{items: 1000, voucher: 100, voucherGoods: 100, xu: 400, money: 500})
	r.booked(with, part{id: "return:c3", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 300, xu: 200, voucher: 50, voucherGoods: 50})

	early := r.cashOrder("cash-shipped", orderShipped, simple(1000))
	r.undo(early, part{id: "return:c4", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})

	ruled := r.cashOrder("cash-ruled", orderShipped, simple(1000))
	r.undo(ruled, part{id: "return:c5", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})
	r.ruled(ruled, "return:c5")
	r.debt("return:c5", 500)

	confirmed := r.cashOrder("cash-confirmed", orderShipped, simple(1000))
	r.undo(confirmed, part{id: "return:c6", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})
	r.debt("return:c6", 500)
	r.closeDebt("return:c6")
	r.cashDone(confirmed, "return:c6")

	r.cashOrder("cash-cancelled", orderCancelled, simple(1000))

	lost := r.cashOrder("cash-lost", orderCancelled, planOrder)
	u := r.undo(lost, cancelOf("cancel:cash-lost", viaNone, planOrder).agora())
	r.write(u.Compensation(447000))
}

func (r *moneyRig) unpaid() {
	r.t.Helper()
	o := r.cashOrder("never-paid", orderCancelled, simple(900))
	r.undo(o, cancelOf("cancel:never-paid", viaNone, simple(900)))

	late := r.cashOrder("late", orderCancelled, simple(900))
	r.payment("late", 900, 0, store.PaymentStatusCancelled)
	r.undo(late, cancelOf("cancel:late", viaNone, simple(900)))
	r.exec(`UPDATE payment_undos SET payment_id = 'pay-late', transfer_id = $1, late_money = 900, transfer_state = 'on_the_way' WHERE undo_id = 'cancel:late'`,
		r.transfer("late", 900))
}

func TestConsistentBooksGiveNoItem(t *testing.T) {
	r := newMoneyRig(t)
	r.planSeries()
	r.cashSeries()
	r.unpaid()
	r.online("paid", orderPaid, simple(1000))
	r.online("xu-only", orderPaid, amounts{items: 500, xu: 500})
	r.online("voucher-only", orderPaid, amounts{items: 300, voucher: 300, voucherGoods: 300})

	free := amounts{items: 100000, shipping: 30000, voucher: 130000, voucherGoods: 100000}
	cancelled := r.online("voucher-paid-all", orderCancelled, free)
	c := cancelOf("cancel:voucher-paid-all", viaProvider, free)
	c.goods, c.shipping = 0, 0
	r.booked(cancelled, c)

	ship := amounts{items: 100000, shipping: 30000, voucher: 100000, voucherGoods: 100000, money: 30000}
	kept := r.online("shipping-back", orderCompleted, ship)
	r.booked(kept, part{id: "rpc:s1", kind: kindGoodwill, channel: viaProvider, bearer: bySeller, shipping: 30000, money: 30000})

	after := r.online("cancelled-paid", orderCancelled, simple(700))
	r.booked(after, cancelOf("cancel:cancelled-paid", viaProvider, simple(700)))

	r.order("waiting", orderPending, simple(900))
	r.payout("p1", store.PayoutStatusPending)
	r.payout("p2", store.PayoutStatusCompleted)
	r.payout("p3", store.PayoutStatusRejected)
	r.corrected()
	r.want()
}

func (r *moneyRig) funded() {
	r.t.Helper()
	r.write(books.Sale{OrderID: "funds", SellerID: "s", Money: 1000}.Batch())
}

func (r *moneyRig) corrected() {
	r.t.Helper()
	r.online("corrected", orderCompleted, simple(1000)).SellerId = "s"
	r.write(books.FeeBatch("debtor", "d1", 1000), true)
	corrections := store.NewPostgresCorrections(r.pool, storetest.Money(r.pool))
	book := func(key, seller string, reason paymentv1.AdjustmentReason, amount int64, batchID string) {
		var balance int64
		if err := r.pool.QueryRow(r.t.Context(), `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries
			WHERE account = 'seller' AND owner_id = $1`, seller).Scan(&balance); err != nil {
			r.t.Fatal(err)
		}
		if _, err := corrections.CreateAdjustment(r.t.Context(), store.AdjustmentAsked{
			Key: key, SellerID: seller, Amount: amount, Reason: reason, CorrectsBatchID: batchID, ExpectedBalance: balance, RequestedBy: "fp",
		}); err != nil {
			r.t.Fatal(err)
		}
	}
	book("k1", "s", paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING, -100, "sale:corrected")
	book("k2", "debtor", paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID, 400, "")
	book("k3", "debtor", paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF, 600, "")
}

func TestAnOrderWithoutItsMoneyIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderShipped, simple(1000))
	r.online("amount", orderPaid, simple(1000)).TotalAmount = 999
	r.online("xu", orderPaid, amounts{items: 1050, money: 1000, xu: 50}).XuAmount = 40
	r.want(subject(reconcile.RuleOrderPayment, "none"), subject(reconcile.RuleOrderPayment, "amount"), subject(reconcile.RuleOrderPayment, "xu"))
}

func TestAPaymentWhoseOrderStayedBehindIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("pending", orderPending, simple(1000))
	r.payment("pending", 1000, 0, store.PaymentStatusPaid)
	r.order("cancelled", orderCancelled, simple(1000))
	r.payment("cancelled", 1000, 0, store.PaymentStatusPaid)
	r.payment("ghost", 1000, 0, store.PaymentStatusPaid)
	r.book.changed = nil
	want := []job.Subject{subject(reconcile.RulePaymentOrder, "pending"), subject(reconcile.RulePaymentOrder, "cancelled"), subject(reconcile.RulePaymentOrder, "ghost")}
	r.want(want...)

	old := job.Period{From: time.Now().Add(-240 * time.Hour), To: time.Now().Add(-239 * time.Hour)}
	r.wantIn(old, nil)
	r.wantIn(old, want[:1], want[0])
	pending := r.book.byID["pending"]
	pending.Status, pending.PaidOnline = orderPaid, true
	r.write(saleOf(pending, false).Batch())
	r.wantIn(old, want[:1])

	r.book.err = errors.New("order is down")
	if found, err := reconcile.Money(r.book, store.NewReconcileBooks(r.pool))(t.Context(), old, want); !errors.Is(err, r.book.err) || found != nil {
		t.Fatalf("check = %v, %v; want the error alone", found, err)
	}
}

func TestAnOrderWithAWaitingUndoIsNotHeldToAFullRefund(t *testing.T) {
	r := newMoneyRig(t)
	o := r.online("o1", orderCancelled, simple(1000))
	o.Undos = []*orderv1.UndoMoney{{
		UndoId: "cancel:o1", Seq: 1, Kind: kindCancel, Channel: viaProvider, BorneBy: bySeller, GoodsValue: 1000, Money: 1000,
		BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING,
	}}
	r.want(subject(reconcile.RuleUndoBooking, "o1/cancel:o1"))
}

func TestAWrongSettlementIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderPaid, simple(1000))
	r.payment("none", 1000, 0, store.PaymentStatusPaid)
	r.online("amount", orderPaid, simple(1000))
	r.shift("sale:amount", books.Seller, books.BuyerMoney, 1)
	r.online("seller", orderPaid, simple(1000)).SellerId = "other"
	r.online("commission", orderPaid, simple(1000))
	r.shift("sale:commission", books.Seller, books.Commission, 1)
	want := []job.Subject{
		subject(reconcile.RuleSettlementEntry, "none"), subject(reconcile.RuleSettlementEntry, "amount"),
		subject(reconcile.RuleSettlementEntry, "seller"), subject(reconcile.RuleSettlementEntry, "commission"),
	}
	r.want(want...)
	r.book.changed = nil
	r.wantIn(job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, want[:1], want[0])
}

func TestAWrongPayoutBookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.funded()
	r.payout("none", store.PayoutStatusPending)
	r.drop("payout:none")
	r.payout("kept", store.PayoutStatusRejected)
	r.drop("payout:kept:back")
	r.payout("back", store.PayoutStatusCompleted)
	r.write(books.PayoutBackBatch("back", "s", 10), true)
	r.payout("amount", store.PayoutStatusPending)
	r.shift("payout:amount", books.Seller, books.Bank, 1)
	r.payout("good", store.PayoutStatusRejected)
	want := []job.Subject{
		subject(reconcile.RulePayoutEntry, "none"), subject(reconcile.RulePayoutEntry, "kept"),
		subject(reconcile.RulePayoutEntry, "back"), subject(reconcile.RulePayoutEntry, "amount"),
	}
	r.want(want...)
	r.wantIn(job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, want[:1], want[0])
}

func TestAnUnbalancedBatchIsFound(t *testing.T) {
	r := newMoneyRig(t)
	owner, err := pgx.Connect(t.Context(), r.db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.Background()) })
	r.funded()
	r.payout("sum", store.PayoutStatusPending)
	if _, err := owner.Exec(t.Context(), `ALTER TABLE ledger_entries DISABLE TRIGGER ledger_entries_balance_check`); err != nil {
		t.Fatal(err)
	}
	r.exec(`UPDATE ledger_entries SET amount = 11 WHERE batch_id = 'payout:sum' AND account = 'bank'`)
	r.exec(`INSERT INTO ledger_batches (batch_id, kind, seller_id, reference_id) VALUES ('fee:subscription:empty', 'fee', 's', 'empty')`)
	want := []job.Subject{
		subject(reconcile.RuleLedgerBatch, "payout:sum"), subject(reconcile.RuleLedgerBatch, "fee:subscription:empty"),
		subject(reconcile.RulePayoutEntry, "sum"),
	}
	r.want(want...)
	old := job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}
	r.wantIn(old, nil)
	r.wantIn(old, want[:1], want[0])
}

func TestAWrongPlatformShareOfACashOrderIsFound(t *testing.T) {
	r := newMoneyRig(t)
	a := amounts{items: 1000, xu: 400, money: 600}
	r.cashOrder("unsold", orderCompleted, simple(1000))
	r.sold("amount", a)
	r.shift("sale:amount", books.Seller, books.XuCost, 1)
	r.sold("cancelled", a).Status = orderCancelled
	r.sold("row", a)
	r.exec(`UPDATE cod_sales SET cash_amount = 599 WHERE order_id = 'row'`)
	r.sold("unbooked", a)
	r.drop("sale:unbooked")
	want := []job.Subject{
		subject(reconcile.RuleCodShare, "unsold"), subject(reconcile.RuleCodShare, "amount"), subject(reconcile.RuleCodShare, "cancelled"),
		subject(reconcile.RuleCodShare, "row"), subject(reconcile.RuleCodShare, "unbooked"),
	}
	r.want(want...)
	r.book.changed = nil
	r.wantIn(job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, want[:2], want[:2]...)
}

func TestHowAnOrderWasPaidDecidesTheRules(t *testing.T) {
	r := newMoneyRig(t)
	r.order("handed-over", orderCompleted, simple(1000)).PaidOnline = false
	r.order("cash-paid-online", orderCompleted, simple(1000)).PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	r.order("behind", orderShipped, simple(1000)).PaidOnline = false
	r.payment("behind", 1000, 0, store.PaymentStatusPaid)
	r.want(subject(reconcile.RuleCodShare, "handed-over"), subject(reconcile.RuleOrderPayment, "cash-paid-online"), subject(reconcile.RulePaymentOrder, "behind"))
}

func booking(order, undo string) job.Subject {
	return subject(reconcile.RuleUndoBooking, order+"/"+undo)
}

func (r *moneyRig) forget(undoID string) {
	r.t.Helper()
	r.exec(`DELETE FROM payment_undos WHERE undo_id = $1`, undoID)
}

func TestAnUndoWithoutItsBookingIsFound(t *testing.T) {
	r := newMoneyRig(t)
	online := func(id string) *orderv1.OrderMoney { return r.online(id, orderCompleted, planOrder) }
	ret := online("ret")
	r.undo(ret, firstReturn.named("return:1"))
	r.forget("return:1")
	r.exec(`UPDATE payment_transactions SET status = $1, refunded_amount = 0, refunded_xu = 0 WHERE id = 'pay-ret'`, int32(store.PaymentStatusPaid))
	gw := online("gw")
	r.undo(gw, goodwill.named("rpc:2"))
	r.forget("rpc:2")
	r.exec(`UPDATE payment_transactions SET status = $1, refunded_amount = 0, refunded_xu = 0 WHERE id = 'pay-gw'`, int32(store.PaymentStatusPaid))
	cash := r.sold("cash", simple(1000))
	r.undo(cash, part{id: "return:3", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})
	r.forget("return:3")
	unpaid := r.cashOrder("unpaid", orderCancelled, simple(900))
	r.undo(unpaid, cancelOf("cancel:4", viaNone, simple(900)))
	r.forget("cancel:4")
	refused := r.cashOrder("refused", orderCancelled, simple(900))
	r.undo(refused, cancelOf("cancel:5", viaNone, simple(900)))
	r.exec(`UPDATE payment_undos SET state = 'refused', code = 'invalid_undo', transfer_state = '' WHERE undo_id = 'cancel:5'`)
	xu := online("xu")
	r.booked(xu, firstReturn.named("return:6"))
	r.exec(`UPDATE payment_undos SET xu = xu + 1, goods_value = goods_value + 1, goods_undone = goods_undone + 1 WHERE undo_id = 'return:6'`)
	version := online("version")
	r.booked(version, firstReturn.named("return:7"))
	version.Undos[0].AnswerVersion = 2
	want := []job.Subject{
		booking("ret", "return:1"), booking("gw", "rpc:2"), booking("cash", "return:3"), booking("unpaid", "cancel:4"),
		booking("refused", "cancel:5"), booking("xu", "return:6"), booking("version", "return:7"),
	}
	var got []job.Subject
	for _, d := range r.find(job.Period{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}) {
		if d.Rule == reconcile.RuleUndoBooking && !slices.Contains(got, d.Subject) {
			got = append(got, d.Subject)
		}
	}
	for _, s := range want {
		if !slices.Contains(got, s) {
			t.Errorf("%v is not found", s)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("found %v, want %v", got, want)
	}
}

func TestAnUndoBookedAndAnsweredGivesNoItem(t *testing.T) {
	r := newMoneyRig(t)
	o := r.online("o1", orderCompleted, planOrder)
	r.booked(o, firstReturn.named("return:1"))
	o.Undos[0].AnswerVersion = 2
	r.book.changed = nil
	r.want(booking("o1", "return:1"))
	open := []job.Subject{booking("o1", "return:1")}
	old := job.Period{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}
	r.wantIn(old, open, open...)
	r.exec(`UPDATE payment_undos SET version = 2 WHERE undo_id = 'return:1'`)
	r.wantIn(old, open)
}

func TestAGapBetweenTheUndosIsFound(t *testing.T) {
	r := newMoneyRig(t)
	o := r.online("o1", orderCompleted, planOrder)
	r.booked(o, firstReturn.named("return:1"))
	r.booked(o, goodwill.named("rpc:2"))
	r.booked(o, restReturn.named("return:3"))
	o.Undos = []*orderv1.UndoMoney{o.Undos[0], o.Undos[2]}
	r.forget("rpc:2")
	r.drop("undo:rpc:2")
	r.exec(`UPDATE payment_transactions SET status = $1, refunded_amount = refunded_amount - 18275, refunded_xu = refunded_xu - 1725 WHERE id = 'pay-o1'`,
		int32(store.PaymentStatusPartiallyRefunded))
	other := r.online("o2", orderCompleted, planOrder)
	r.booked(other, firstReturn.named("return:4"))
	other.Undos = nil
	r.want(booking("o1", "return:3"), booking("o2", "return:4"))
}

func TestAWrongTransferIsFound(t *testing.T) {
	r := newMoneyRig(t)
	undone := func(order, undo string) {
		r.booked(r.online(order, orderCompleted, planOrder), firstReturn.named(undo))
	}
	undone("none", "return:1")
	r.exec(`UPDATE payment_undos SET transfer_id = NULL WHERE undo_id = 'return:1'`)
	undone("amount", "return:2")
	r.exec(`UPDATE provider_refunds SET amount = amount - 1 WHERE id = 'tr-return:2'`)
	undone("state", "return:3")
	r.exec(`UPDATE payment_undos SET transfer_state = 'paid' WHERE undo_id = 'return:3'`)
	r.exec(`UPDATE provider_refunds SET status = 'FAILED' WHERE id = 'tr-return:3'`)
	undone("hand", "return:4")
	r.exec(`UPDATE payment_undos SET transfer_state = 'paid_by_hand' WHERE undo_id = 'return:4'`)
	r.exec(`UPDATE provider_refunds SET status = 'SUCCEEDED', paid_by_hand = true, bank_reference = 'FT1', by_hand_reason = 'account_closed' WHERE id = 'tr-return:4'`)
	undone("stuck", "return:5")
	r.exec(`UPDATE payment_undos SET transfer_state = 'stuck' WHERE undo_id = 'return:5'`)
	r.exec(`UPDATE provider_refunds SET status = 'FAILED' WHERE id = 'tr-return:5'`)
	transfer := func(id string) job.Subject { return subject(reconcile.RuleUndoTransfer, id) }
	r.want(transfer("none/return:1"), transfer("amount/return:2"), transfer("state/return:3"))
}

func batchOf(order, undo string) job.Subject { return subject(reconcile.RuleUndoBatch, order+"/"+undo) }

func TestAWrongBatchOfAnUndoIsFound(t *testing.T) {
	r := newMoneyRig(t)
	online := func(id string) *orderv1.OrderMoney { return r.online(id, orderCompleted, planOrder) }
	r.undo(online("none"), firstReturn.named("return:1"))
	r.booked(online("commission"), firstReturn.named("return:2"))
	r.shift("undo:return:2", books.Seller, books.Commission, -1)
	r.booked(online("uncompensated"), goodwill.named("rpc:3").agora())
	early := r.sold("early", amounts{items: 1000, voucher: 100, voucherGoods: 100, money: 900})
	u := r.booked(early, part{id: "rpc:4", kind: kindGoodwill, channel: viaCash, bearer: byAgora, goods: 500, money: 500, voucher: 50, voucherGoods: 50})
	r.write(u.Compensation(50))
	r.write(u.CompensationCash())
	bare := r.sold("bare", simple(1000))
	r.booked(bare, part{id: "rpc:5", kind: kindGoodwill, channel: viaCash, bearer: byAgora, goods: 500, money: 500})
	r.cashDone(bare, "rpc:5")
	uncredited := r.cashOrder("uncredited", orderShipped, simple(1000))
	r.booked(uncredited, part{id: "return:6", kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500, voucher: 10, voucherGoods: 10})
	kept := online("kept")
	r.booked(kept, firstReturn.named("return:k0"))
	r.write(r.booked(kept, goodwill.named("rpc:7").agora()).Compensation(21393))
	r.booked(kept, restReturn.named("return:8"))
	taken := online("taken")
	r.write(r.booked(taken, goodwill.named("rpc:9").agora()).CompensationBack(21393))
	r.want(batchOf("none", "return:1"), batchOf("commission", "return:2"), batchOf("uncompensated", "rpc:3"), batchOf("early", "rpc:4"),
		batchOf("bare", "rpc:5"), batchOf("uncredited", "return:6"), batchOf("kept", "return:8"), batchOf("taken", "rpc:9"))
}

func TestASellerWhoDoesNotEndAtZeroIsFound(t *testing.T) {
	r := newMoneyRig(t)
	left := r.online("left", orderCompleted, planOrder)
	r.booked(left, cancelOf("return:1", viaProvider, planOrder))
	r.shift("undo:return:1", books.Seller, books.BuyerMoney, -1)
	lost := r.online("lost", orderCancelled, planOrder)
	c := cancelOf("cancel:lost", viaProvider, planOrder).agora()
	r.write(r.booked(lost, c).Compensation(456650))
	ship := r.online("fee", orderCompleted, planOrder)
	goods := cancelOf("return:3", viaProvider, planOrder)
	goods.kind, goods.shipping, goods.money = kindReturn, 0, goods.money-32000
	r.booked(ship, goods)
	r.want(subject(reconcile.RuleOrderZero, "left"), batchOf("left", "return:1"))
}

func TestAReleaseOnOneSideIsFound(t *testing.T) {
	r := newMoneyRig(t)
	r.online("order-only", orderCompleted, simple(1000)).ReturnsClosedAt = timestamppb.Now()
	payment := r.online("payment-only", orderCompleted, simple(1000))
	r.release(payment)
	payment.ReturnsClosedAt = nil
	r.release(r.online("both", orderCompleted, simple(1000)))
	r.want(subject(reconcile.RuleReleasedOrder, "order-only"), subject(reconcile.RuleReleasedOrder, "payment-only"))
}

func TestAnUndoUpdatedInThePeriodBringsItsOrder(t *testing.T) {
	r := newMoneyRig(t)
	o := r.cashOrder("o1", orderCancelled, simple(900))
	r.undo(o, cancelOf("cancel:o1", viaNone, simple(900)))
	proto.Reset(o)
	o.OrderId, o.Status = "o1", orderCancelled
	r.book.changed = nil
	r.want(booking("o1", "cancel:o1"))
}

func TestTheCheckNeedsNoMoreThanRowRights(t *testing.T) {
	r := newMoneyRig(t)
	r.order("none", orderPaid, simple(1000))
	r.planSeries()
	r.cashSeries()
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
