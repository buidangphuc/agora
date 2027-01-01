package settlement_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	undoCancel = orderv1.UndoKind_UNDO_KIND_CANCEL
	undoReturn = orderv1.UndoKind_UNDO_KIND_RETURN
	byProvider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
	byCash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	byNothing  = orderv1.UndoChannel_UNDO_CHANNEL_NONE
)

type undoRig struct {
	fixture
	t       *testing.T
	h       *settlement.Handler
	answers func() []answer
	wallet  sellerWallet
	debts   func() []store.CashDebt
}

type sellerWallet interface {
	store.WalletRepository
	ApplyAccountStatus(ctx context.Context, userID string, status identityv1.UserStatus, changedAt time.Time) error
}

func newUndoRig(t *testing.T) undoRig {
	t.Helper()
	p := fake.NewInMemoryPaymentRepository()
	l := fake.NewInMemoryLedgerRepository()
	settle := fake.NewInMemorySettlementLedger(p, l)
	wallet := fake.NewInMemoryWalletRepository(l)
	svc, err := payment.NewService(p, wallet, noOrders{}, quiet, fake.NewInMemoryTxWriter(p),
		fake.NewInMemoryAttemptStore(p, fake.NewInMemoryTxWriter(p)), l, settle, payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	return undoRig{fixture: fixture{svc: svc, payments: p, ledger: l}, t: t, h: settlement.NewHandler(svc, quiet), answers: func() []answer { return fakeAnswers(settle) }, wallet: wallet, debts: settle.CashDebts}
}

func newPGUndoRig(t *testing.T) undoRig {
	t.Helper()
	pool := migratedPool(t)
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	p, l := store.NewPostgresPaymentRepository(pool), store.NewPostgresLedgerRepository(pool)
	wallet := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	svc, err := payment.NewService(p, wallet, noOrders{}, quiet, store.NewPgTxWriter(pool, ob),
		store.NewPgAttemptStore(pool, ob, events.UndoAnswerRow, storetest.Money(pool)), l, storetest.PostgresLedger(pool),
		payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	return undoRig{fixture: fixture{svc: svc, payments: p, ledger: l, pool: pool}, t: t, h: settlement.NewHandler(svc, quiet), answers: func() []answer { return pgAnswers(t, pool) }, wallet: wallet, debts: func() []store.CashDebt { return pgDebts(t, pool) }}
}

func eachUndoRig(t *testing.T, fn func(t *testing.T, r undoRig)) {
	t.Run("memory", func(t *testing.T) { fn(t, newUndoRig(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, newPGUndoRig(t)) })
}

func (r undoRig) handle(recs ...rec) {
	r.t.Helper()
	for _, x := range recs {
		if err := r.h.Handle(context.Background(), toRecord(x)); err != nil {
			r.t.Fatalf("%s: %v", x.Key, err)
		}
	}
}

func (r undoRig) paidWithXu(orderID string, money, xu int64) store.PaymentTransaction {
	r.t.Helper()
	ctx := context.Background()
	tx, err := r.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: orderID, BuyerID: "buyer", Amount: money, XuAmount: xu})
	if err != nil {
		r.t.Fatal(err)
	}
	if tx, err = r.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
		r.t.Fatal(err)
	}
	orderValues.Store(orderID, money+xu)
	return r.receive(r.t, tx)
}

func (r undoRig) workedSale() (store.PaymentTransaction, rec) {
	r.t.Helper()
	orderValues.Store("o", int64(429000))
	return r.paidWithXu("o", 392000, 37000), paidBreakdownRecord(r.t, "o", 392000, goods(447000, 0, 50000), "s1")
}

func (r undoRig) sumsByRef() map[string]map[string]int64 {
	r.t.Helper()
	out := map[string]map[string]int64{}
	for typ, entries := range r.entries(r.t, "s1") {
		if typ == store.LedgerTypeOrderSettlement || typ == store.LedgerTypeCommission {
			continue
		}
		for _, e := range entries {
			if out[e.ReferenceID] == nil {
				out[e.ReferenceID] = map[string]int64{}
			}
			out[e.ReferenceID][typ] += e.Amount
		}
	}
	return out
}

func booked(money, xu, voucher, commission int64) map[string]int64 {
	out := map[string]int64{}
	for typ, v := range map[string]int64{
		store.LedgerTypeRefundDeduction: -money, store.LedgerTypeXuClawback: -xu,
		store.LedgerTypePlatformVoucherClawback: -voucher, store.LedgerTypeCommissionReversal: commission,
	} {
		if v != 0 {
			out[typ] = v
		}
	}
	return out
}

func (r undoRig) wantBooked(ref string, want map[string]int64) {
	r.t.Helper()
	got := r.sumsByRef()[ref]
	if len(got) != len(want) {
		r.t.Fatalf("%s booked %v, want %v", ref, got, want)
	}
	for typ, v := range want {
		if got[typ] != v {
			r.t.Fatalf("%s booked %v, want %v", ref, got, want)
		}
	}
}

func (r undoRig) wantBalance(want int64) {
	r.t.Helper()
	got, err := r.ledger.Balance(context.Background(), "s1")
	if err != nil {
		r.t.Fatal(err)
	}
	if got != want {
		r.t.Fatalf("balance %d, want %d", got, want)
	}
}

type undo struct {
	order, returnID                       string
	kind                                  orderv1.UndoKind
	channel                               orderv1.UndoChannel
	value, shipping, xu, voucher, asked   int64
	before                                int64
	goodsPaid, goodsUndone, voucherUndone int64
	allGoods                              bool
	orderValue, voucherGoods              int64
	bearer                                orderv1.UndoBearer
	seq                                   int32
	refundID                              string
}

func (u undo) message() *orderv1.UndoDecided {
	id := "cancel:" + u.order
	if u.kind == undoReturn {
		id = "return:" + u.returnID
	}
	if u.refundID != "" {
		id = "rpc:" + u.refundID
	}
	orderValue, voucherGoods, bearer := u.orderValue, u.voucherGoods, u.bearer
	if orderValue == 0 {
		orderValue = 429000
		if v, ok := orderValues.Load(u.order); ok {
			orderValue = v.(int64)
		}
	}
	if voucherGoods == 0 {
		voucherGoods = u.voucher
	}
	if bearer == orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED {
		bearer = orderv1.UndoBearer_UNDO_BEARER_SELLER
	}
	return &orderv1.UndoDecided{
		OrderValue: orderValue, PlatformVoucherGoods: voucherGoods, BorneBy: bearer, Seq: u.seq,
		UndoId: id, OrderId: u.order, BuyerId: "buyer", SellerId: "s1", Kind: u.kind, Channel: u.channel, ReturnId: u.returnID,
		Value: u.value, GoodsValue: u.value - u.shipping, ShippingValue: u.shipping, Money: u.value - u.xu, Xu: u.xu,
		PlatformVoucher: u.voucher, AskedValue: u.asked, BeforeValue: u.before, GoodsPaid: u.goodsPaid, GoodsUndone: u.goodsUndone,
		PlatformVoucherUndone: u.voucherUndone, AllGoodsUndone: u.allGoods, Currency: "VND", DecidedAt: timestamppb.Now(),
	}
}

func messageRecord(t *testing.T, m *orderv1.UndoDecided) rec {
	t.Helper()
	return rec{Key: m.GetOrderId(), Value: envelope(t, settlement.UndoDecidedEventType, "undo-decided:"+m.GetUndoId(), m)}
}

func (u undo) record(t *testing.T) rec {
	t.Helper()
	return messageRecord(t, u.message())
}

func partialReturn() undo {
	return undo{
		order: "o", returnID: "r1", kind: undoReturn, channel: byProvider, value: 82396, xu: 7106, voucher: 10377, asked: 82396,
		goodsPaid: 397000, goodsUndone: 82396, voucherUndone: 10377,
	}
}

func restReturn() undo {
	return undo{
		order: "o", returnID: "r2", kind: undoReturn, channel: byProvider, value: 346604, shipping: 32000, xu: 29894, voucher: 39623, asked: 346604, before: 82396,
		goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
	}
}

type answer struct {
	undo                            string
	version                         int32
	state                           paymentv1.UndoBookingState
	code                            paymentv1.UndoRefusal
	transfer                        paymentv1.UndoTransferState
	commissionBack, sellerNet, late int64
	cashDone                        bool
}

func fakeAnswers(s *fake.InMemorySettlementLedger) []answer {
	var out []answer
	for _, a := range s.Answers() {
		out = append(out, answer{a.UndoID, a.Version, a.State, a.Code, a.Transfer, a.CommissionBack, a.SellerNet, a.Late, a.CashDone})
	}
	return out
}

func pgAnswers(t *testing.T, pool *pgxpool.Pool) []answer {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT payload FROM payment_outbox_events
		WHERE event_type = 'platform.payment.v1.UndoMoneyChanged' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatal(err)
	}
	var out []answer
	for _, p := range payloads {
		var env eventsv1.EventEnvelope
		var m paymentv1.UndoMoneyChanged
		if err := proto.Unmarshal(p, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, answer{
			m.GetUndoId(), m.GetVersion(), m.GetBookingState(), m.GetCode(), m.GetTransferState(), m.GetCommissionBack(),
			m.GetSellerNet(), m.GetLateMoney(), m.GetCashDone(),
		})
	}
	return out
}

func (r undoRig) last(undoID string) answer {
	r.t.Helper()
	all := r.answers()
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].undo == undoID {
			return all[i]
		}
	}
	r.t.Fatalf("no answer for %s in %+v", undoID, all)
	return answer{}
}

func (r undoRig) wantStatus(txID string, status store.PaymentStatus, refunded int64) {
	r.t.Helper()
	got := r.status(r.t, txID)
	if got.Status != status || got.RefundedValue() != refunded {
		r.t.Fatalf("payment %+v, want status %v with %d refunded", got, status, refunded)
	}
}

func cashOrderDone(t *testing.T, orderID string, cash, xu, voucher int64) rec {
	t.Helper()
	return rec{Key: orderID, Value: envelope(t, settlement.OrderCompletedEventType, "completed-"+orderID, &orderv1.OrderCompleted{
		OrderId: orderID, BuyerId: "buyer", SellerId: "s1", TotalAmount: cash, XuAmount: xu, PlatformDiscountAmount: voucher,
		Currency: "VND", CompletedAt: timestamppb.Now(),
	})}
}

func wholeUndo() undo {
	return undo{
		order: "o", kind: undoCancel, channel: byProvider, value: 429000, shipping: 32000, xu: 37000, voucher: 50000,
		goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
	}
}

func TestAPartialUndoFollowsTheGoods(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		r.handle(credit, partialReturn().record(t))
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 82396)
		r.handle(restReturn().record(t))
		r.wantBooked("return:r2", booked(316710, 29894, 39623, 17712))
		r.wantBalance(0)
	})
}

func TestTheCreditAfterAnUndoGivesTheSameEntries(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		r.handle(partialReturn().record(t), restReturn().record(t))
		r.wantBalance(0)
		r.handle(credit, credit)
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
		r.wantBooked("return:r2", booked(316710, 29894, 39623, 17712))
		r.wantBalance(0)
	})
}

func TestACancelGivesBackWhatOrderDecided(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		cancel := restReturn()
		cancel.kind, cancel.returnID = undoCancel, ""
		r.handle(credit, partialReturn().record(t), cancel.record(t), cancel.record(t))
		r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
		r.wantBalance(0)
	})
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		cancel := restReturn()
		cancel.kind, cancel.returnID = undoCancel, ""
		r.handle(credit, cancel.record(t))
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 346604)
	})
}

func TestAnUnpaidCancelUndoMovesNoMoney(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		open := r.open(t, "open", 1000, store.PaymentStatusPending)
		for _, id := range []string{"open", "none"} {
			u := undo{order: id, kind: undoCancel, channel: byNothing, value: 1000, orderValue: 1000, goodsPaid: 1000, goodsUndone: 1000, allGoods: true}
			r.handle(u.record(t))
			got := r.last("cancel:" + id)
			if got.state != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED || got.transfer != paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED {
				t.Fatalf("answer %+v", got)
			}
		}
		r.wantStatus(open.ID, store.PaymentStatusCancelled, 0)
		if len(r.sumsByRef()) != 0 {
			t.Fatalf("entries %v", r.sumsByRef())
		}
	})
}

func TestACashUndoTakesItsShareOnce(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		cash := partialReturn()
		cash.channel, cash.orderValue = byCash, 429000
		late := cash
		late.returnID = "r3"
		completed := cashOrderDone(t, "o", 392000, 37000, 50000)
		r.handle(cash.record(t), completed, cash.record(t), late.record(t), late.record(t))
		r.wantBooked("return:r1", map[string]int64{store.LedgerTypeCodShareReversal: -17483})
		r.wantBooked("return:r3", map[string]int64{store.LedgerTypeCodShareReversal: -17483})
		r.wantBalance(87000 - 2*17483)
		none := undo{order: "o", returnID: "r4", kind: undoReturn, channel: byCash, value: 100, orderValue: 429000, goodsPaid: 397000, goodsUndone: 100}
		r.handle(none.record(t))
		if got := r.last("return:r4"); got.state != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
			t.Fatalf("answer %+v", got)
		}
		r.wantBooked("return:r4", map[string]int64{})
	})
}

func TestAnUndoBeforeTheSaleOpensNoDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		cash := partialReturn()
		cash.channel, cash.orderValue = byCash, 429000
		r.handle(cash.record(t))
		r.wantBalance(0)
		if len(r.sumsByRef()) != 0 {
			t.Fatalf("entries %v", r.sumsByRef())
		}
		r.handle(cashOrderDone(t, "o", 392000, 37000, 50000))
		r.wantBalance(87000 - 17483)
	})
}

func TestACancelOfAFreeOrderClosesTheVoucher(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		orderValues.Store("o", int64(0))
		tx := r.paidWithXu("o", 0, 0)
		r.handle(paidBreakdownRecord(t, "o", 0, goods(100000, 0, 130000), "s1"))
		cancel := undo{order: "o", kind: undoCancel, channel: byProvider, voucher: 130000, voucherUndone: 130000, allGoods: true}
		r.handle(cancel.record(t), cancel.record(t))
		r.wantBooked("cancel:o", booked(0, 0, 130000, 5000))
		r.wantBalance(0)
		r.wantStatus(tx.ID, store.PaymentStatusRefunded, 0)
	})
}

func TestAnUndoOfValueZeroBooksItsVoucher(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		orderValues.Store("o", int64(30000))
		r.paidWithXu("o", 30000, 0)
		r.handle(paidBreakdownRecord(t, "o", 30000, goods(100000, 0, 100000), "s1"))
		r.handle(goodwillRecord(t, "g1", undo{order: "o", channel: byProvider, value: 30000, shipping: 30000}))
		cancel := undo{order: "o", kind: undoCancel, channel: byProvider, voucher: 100000, before: 30000, voucherUndone: 100000, allGoods: true}
		r.handle(cancel.record(t))
		r.wantBooked("cancel:o", booked(0, 0, 100000, 5000))
		r.wantBalance(0)
		if got := r.last("cancel:o"); got.transfer != paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND {
			t.Fatalf("answer %+v", got)
		}
	})
}

func TestSumsThatCannotBeAreRefused(t *testing.T) {
	bad := map[string]func(*orderv1.UndoDecided){
		"goods undone over paid":   func(m *orderv1.UndoDecided) { m.GoodsUndone = m.GoodsPaid + 1 },
		"goods undone under taken": func(m *orderv1.UndoDecided) { m.GoodsUndone = m.GoodsValue - 1 },
		"voucher goods above":      func(m *orderv1.UndoDecided) { m.PlatformVoucherGoods = m.PlatformVoucher + 1 },
		"negative xu":              func(m *orderv1.UndoDecided) { m.Xu, m.Money = -1, m.Value+1 },
		"value is not the parts":   func(m *orderv1.UndoDecided) { m.GoodsValue++ },
	}
	for name, damage := range bad {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				m := partialReturn().message()
				damage(m)
				r.handle(credit, messageRecord(t, m))
				got := r.last("return:r1")
				if got.state != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED || got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_INVALID_UNDO {
					t.Fatalf("answer %+v", got)
				}
				r.wantStatus(tx.ID, store.PaymentStatusPaid, 0)
				r.wantBalance(456650)
			})
		})
	}
}

func TestARecordThatCannotBeAnsweredIsParked(t *testing.T) {
	r := newUndoRig(t)
	tx, credit := r.workedSale()
	r.handle(credit, partialReturn().record(t))
	noID, noOrder := partialReturn().message(), partialReturn().message()
	noID.UndoId, noOrder.OrderId = "", ""
	other := partialReturn()
	other.value, other.xu = 82000, 7000
	recs := []rec{messageRecord(t, noID), messageRecord(t, noOrder), {Value: []byte{0xff}}, other.record(t)}
	for i := range recs {
		recs[i].Key = fmt.Sprint("bad", i)
	}
	o := feedHandler(t, r.h, append(recs, restReturn().record(t))...)
	if got := o.parked(); len(got) != len(recs) {
		t.Fatalf("parked %v", got)
	}
	for _, x := range recs {
		if n := o.loop.attemptsOf(x.Key); n != 1 {
			t.Errorf("%s: %d attempts", x.Key, n)
		}
	}
	r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
}

func TestAnUndoIsBookedOnce(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		record := partialReturn().record(t)
		other := orderCancelledRecord(t, "other", orderv1.OrderStatus_ORDER_STATUS_PAID, 1000)
		r.handle(credit, record, record, other)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if err := r.h.Handle(context.Background(), toRecord(record)); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 82396)
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
		if r.pool != nil {
			var n int
			if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM provider_refunds`).Scan(&n); err != nil || n != 1 {
				t.Fatalf("%d transfers, %v, want 1", n, err)
			}
		}
	})
}
