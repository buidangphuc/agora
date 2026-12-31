package settlement_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
	t    *testing.T
	h    *settlement.Handler
	pool *pgxpool.Pool
}

func newUndoRig(t *testing.T) undoRig {
	t.Helper()
	p := fake.NewInMemoryPaymentRepository()
	l := fake.NewInMemoryLedgerRepository()
	svc, err := payment.NewService(p, fake.NewInMemoryWalletRepository(l), noOrders{}, quiet, fake.NewInMemoryTxWriter(p),
		fake.NewInMemoryAttemptStore(p, fake.NewInMemoryTxWriter(p)), l, fake.NewInMemorySettlementLedger(p, l), payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	return undoRig{fixture: fixture{svc: svc, payments: p, ledger: l}, t: t, h: settlement.NewHandler(svc, quiet)}
}

func newPGUndoRig(t *testing.T) undoRig {
	t.Helper()
	pool := migratedPool(t)
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	p, l := store.NewPostgresPaymentRepository(pool), store.NewPostgresLedgerRepository(pool)
	svc, err := payment.NewService(p, store.NewPostgresWalletRepository(pool), noOrders{}, quiet, store.NewPgTxWriter(pool, ob),
		store.NewPgAttemptStore(pool, ob), l, store.NewPostgresSettlementLedger(pool, store.WithRefundOutbox(ob, events.BuildPaymentRefundedOutboxRow)),
		payment.WithCommissionRate(500))
	if err != nil {
		t.Fatal(err)
	}
	return undoRig{fixture: fixture{svc: svc, payments: p, ledger: l}, t: t, h: settlement.NewHandler(svc, quiet), pool: pool}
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
	return tx
}

func (r undoRig) workedSale() (store.PaymentTransaction, rec) {
	r.t.Helper()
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
	return &orderv1.UndoDecided{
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

func TestAPartialUndoFollowsTheGoods(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		r.handle(credit, partialReturn().record(t))
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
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

func TestAnUndoCorrectsAnEarlierDirectRefund(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		r.handle(credit)
		if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 100000, "goodwill"); err != nil {
			t.Fatal(err)
		}
		r.wantBooked("rpc:d", booked(91376, 8624, 11655, 5209))
		first := partialReturn()
		first.goodsUndone, first.voucherUndone, first.voucher, first.before = 182396, 22971, 11316, 100000
		r.handle(first.record(t))
		r.wantBooked("return:r1", booked(75289, 7107, 11316, 5059))
		cancel := undo{
			order: "o", kind: undoCancel, channel: byProvider, value: 246604, shipping: 32000, xu: 21269, voucher: 27029, before: 182396,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(cancel.record(t))
		r.wantBooked("cancel:o", booked(225335, 21269, 27029, 12082))
		r.wantBalance(0)
	})
}

func TestTheOldAndTheNewEventRefundOnce(t *testing.T) {
	old := func(t *testing.T) rec { return returnRecord(t, "o", "r1", 82396) }
	for name, newFirst := range map[string]bool{"new first": true, "old first": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				if r.pool != nil {
					r.receipt()
				}
				first, second := partialReturn().record(t), old(t)
				if !newFirst {
					first, second = second, first
				}
				r.handle(credit, first, first, second, second)
				rows := r.refundRows(t, tx.ID)
				if len(rows) != 1 || rows[0].ID != "return:r1" || rows[0].Value() != 82396 || rows[0].RequestedAmount != 82396 {
					t.Fatalf("refunds %+v, want one return:r1 of 82396", rows)
				}
				voucher, commission := int64(10377), int64(4638)
				if !newFirst {
					voucher, commission = 9603, 4292
				}
				r.wantBooked("return:r1", booked(75290, 7106, voucher, commission))
				if r.pool == nil {
					return
				}
				for what, sql := range map[string]string{
					"transfers":       `SELECT count(*) FROM provider_refunds WHERE id = 'return:r1'`,
					"PaymentRefunded": `SELECT count(*) FROM payment_outbox_events WHERE event_id = 'payment-refunded:return:r1'`,
				} {
					var n int
					if err := r.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
						t.Fatal(err)
					}
					if n != 1 {
						t.Errorf("%d %s, want 1", n, what)
					}
				}
			})
		})
	}
}

func (r undoRig) receipt() {
	r.t.Helper()
	for _, sql := range []string{
		`INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at) VALUES ('mock', 'txn', 'a', 392000, now(), now())`,
		`UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = 'txn'`,
	} {
		if _, err := r.pool.Exec(context.Background(), sql); err != nil {
			r.t.Fatal(err)
		}
	}
}

func TestACancelUndoGivesBackAllThatIsLeft(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		cancel := undo{
			order: "o", kind: undoCancel, channel: byProvider, value: 346604, shipping: 32000, xu: 29894, voucher: 39623,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(credit, partialReturn().record(t), cancel.record(t), cancelledRecord(t, "o", stPaid, 392000))
		rows := r.refundRows(t, tx.ID)
		if len(rows) != 2 || rows[1].ID != "cancel:o" || rows[1].Value() != 346604 || rows[1].Source != store.RefundSourceOrderCancel {
			t.Fatalf("refunds %+v, want cancel:o of 346604", rows)
		}
		if got := r.status(t, tx.ID); got.Status != store.PaymentStatusRefunded {
			t.Fatalf("payment %+v, want REFUNDED", got)
		}
		r.wantBalance(0)
	})
}

func TestAnUnpaidCancelUndoMovesNoMoney(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		open := r.open(t, "open", 1000, store.PaymentStatusPending)
		settled := r.open(t, "settled", 1000, store.PaymentStatusPaid)
		var recs []rec
		for _, id := range []string{"open", "none", "settled"} {
			u := undo{order: id, kind: undoCancel, channel: byNothing, value: 1000, goodsPaid: 1000, goodsUndone: 1000, allGoods: true}
			recs = append(recs, u.record(t), u.record(t))
		}
		r.handle(recs...)
		if got := r.status(t, open.ID); got.Status != store.PaymentStatusCancelled || got.RefundedAmount != 0 {
			t.Fatalf("open payment %+v, want void", got)
		}
		if n := len(r.refundRows(t, open.ID)); n != 0 {
			t.Fatalf("%d refunds of the voided payment", n)
		}
		if _, err := r.payments.GetTransactionByOrderID(context.Background(), "none"); err == nil {
			t.Fatal("a payment was written for an order without one")
		}
		r.wantRefund(t, settled.ID, "cancel:settled", 1000)
	})
}

func TestACashUndoTakesItsShareOnce(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		cash := partialReturn()
		cash.channel = byCash
		m := cash.message()
		reversed := rec{Key: "o", Value: envelope(t, settlement.CodPlatformShareReversedEventType, "reversed-r1", &orderv1.CodPlatformShareReversed{
			ReturnId: "r1", OrderId: "o", SellerId: "s1", XuAmount: 7106, PlatformDiscountAmount: 10377, ReversedAt: timestamppb.Now(),
		})}
		completed := rec{Key: "o", Value: envelope(t, settlement.OrderCompletedEventType, "completed-o", &orderv1.OrderCompleted{
			OrderId: "o", BuyerId: "buyer", SellerId: "s1", TotalAmount: 392000, XuAmount: 37000, PlatformDiscountAmount: 50000,
			Currency: "VND", CompletedAt: timestamppb.Now(),
		})}
		late := partialReturn()
		late.channel, late.returnID = byCash, "r3"
		r.handle(messageRecord(t, m), completed, messageRecord(t, m), reversed, late.record(t), late.record(t))
		r.wantBooked("r1", map[string]int64{store.LedgerTypeCodShareReversal: -17483})
		r.wantBooked("r3", map[string]int64{store.LedgerTypeCodShareReversal: -17483})
		r.wantBalance(87000 - 2*17483)
		if _, err := r.payments.GetTransactionByOrderID(context.Background(), "o"); err == nil {
			t.Fatal("a payment exists for a cash order")
		}
		none := undo{order: "o", returnID: "r4", kind: undoReturn, channel: byCash, value: 100, goodsPaid: 397000, goodsUndone: 100}
		r.handle(none.record(t))
		r.wantBooked("r4", map[string]int64{})
	})
}

func TestAnImpossibleUndoIsParked(t *testing.T) {
	r := newUndoRig(t)
	tx, credit := r.workedSale()
	r.handle(credit)
	bad := map[string]func(*orderv1.UndoDecided){
		"no id":                  func(m *orderv1.UndoDecided) { m.UndoId = "" },
		"no order":               func(m *orderv1.UndoDecided) { m.OrderId = "" },
		"no seller":              func(m *orderv1.UndoDecided) { m.SellerId = "" },
		"negative xu":            func(m *orderv1.UndoDecided) { m.Xu, m.Money = -1, m.Value+1 },
		"negative voucher":       func(m *orderv1.UndoDecided) { m.PlatformVoucher = -1 },
		"negative voucher sum":   func(m *orderv1.UndoDecided) { m.PlatformVoucherUndone = -1 },
		"value is not money+xu":  func(m *orderv1.UndoDecided) { m.Money++ },
		"value is not the parts": func(m *orderv1.UndoDecided) { m.GoodsValue++ },
		"goods undone over paid": func(m *orderv1.UndoDecided) { m.GoodsUndone = m.GoodsPaid + 1 },
		"value above the asked":  func(m *orderv1.UndoDecided) { m.AskedValue = m.Value - 1 },
		"return without return":  func(m *orderv1.UndoDecided) { m.ReturnId = "" },
		"id of another return":   func(m *orderv1.UndoDecided) { m.UndoId = "return:other" },
		"cancel id for a return": func(m *orderv1.UndoDecided) { m.UndoId = "cancel:o" },
		"no kind":                func(m *orderv1.UndoDecided) { m.Kind = orderv1.UndoKind_UNDO_KIND_UNSPECIFIED },
		"no channel":             func(m *orderv1.UndoDecided) { m.Channel = orderv1.UndoChannel_UNDO_CHANNEL_UNSPECIFIED },
		"return with no money":   func(m *orderv1.UndoDecided) { m.Channel = byNothing },
		"cancel in cash": func(m *orderv1.UndoDecided) {
			m.Kind, m.Channel, m.UndoId = undoCancel, byCash, "cancel:o"
		},
	}
	var recs []rec
	var want int
	for name, damage := range bad {
		m := partialReturn().message()
		damage(m)
		x := messageRecord(t, m)
		x.Key = name
		recs = append(recs, x)
		want++
	}
	recs = append(recs, restReturn().record(t))
	o := feedHandler(t, r.h, recs...)
	if got := o.parked(); len(got) != want {
		t.Fatalf("parked %v, want %d records", got, want)
	}
	r.wantRefund(t, tx.ID, "return:r2", 316711)
}

func TestAnUndoNeverPassesWhatThePaymentHasLeft(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		r.handle(credit)
		if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 300000, "goodwill"); err != nil {
			t.Fatal(err)
		}
		unseen := undo{
			order: "o", returnID: "r1", kind: undoReturn, channel: byProvider, value: 200000, xu: 17249, voucher: 25188, asked: 200000,
			goodsPaid: 397000, goodsUndone: 200000, voucherUndone: 25188,
		}
		r.handle(unseen.record(t))
		rows := r.refundRows(t, tx.ID)
		if len(rows) != 2 || rows[1].Value() != 129000 || rows[1].RequestedAmount != 200000 {
			t.Fatalf("refunds %+v, want 129000 of 200000", rows)
		}
		if got := r.status(t, tx.ID); got.Status != store.PaymentStatusRefunded {
			t.Fatalf("payment %+v, want REFUNDED", got)
		}
		r.wantBalance(0)
	})
}

func TestAnUndoCountsADirectRefundThatTheOrderHadNotSeen(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "credit last": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				if creditFirst {
					r.handle(credit)
				}
				if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 200000, "goodwill"); err != nil {
					t.Fatal(err)
				}
				unseen := undo{
					order: "o", returnID: "r1", kind: undoReturn, channel: byProvider, value: 197000, xu: 16991, voucher: 24811, asked: 197000,
					goodsPaid: 397000, goodsUndone: 197000, voucherUndone: 24811,
				}
				r.handle(unseen.record(t), unseen.record(t), returnRecord(t, "o", "r1", 197000))
				if !creditFirst {
					r.handle(credit)
				}
				got := r.sumsByRef()
				if voucher := -got["rpc:d"][store.LedgerTypePlatformVoucherClawback] - got["return:r1"][store.LedgerTypePlatformVoucherClawback]; voucher != 50000 {
					t.Fatalf("voucher back %d, want 50000: %v", voucher, got)
				}
				if commission := got["rpc:d"][store.LedgerTypeCommissionReversal] + got["return:r1"][store.LedgerTypeCommissionReversal]; commission != 22350 {
					t.Fatalf("commission back %d, want 22350: %v", commission, got)
				}
				r.wantBalance(32000)
			})
		})
	}
}

func TestAnUnseenDirectRefundBooksWhatASeenOneBooks(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "credit last": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				if creditFirst {
					r.handle(credit)
				}
				if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 100000, "goodwill"); err != nil {
					t.Fatal(err)
				}
				r.handle(partialReturn().record(t))
				if !creditFirst {
					r.handle(credit)
				}
				r.wantBooked("rpc:d", booked(91376, 8624, 11655, 5209))
				r.wantBooked("return:r1", booked(75289, 7107, 11316, 5059))
			})
		})
	}
}

func TestAnUndoOfValueZeroBooksNothing(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		r.handle(credit)
		if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 397000, "goodwill"); err != nil {
			t.Fatal(err)
		}
		r.wantBooked("rpc:d", booked(362760, 34240, 46270, 20682))
		empty := undo{
			order: "o", returnID: "r1", kind: undoReturn, channel: byProvider, asked: 82396, before: 397000,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(empty.record(t))
		r.wantBooked("return:r1", map[string]int64{})
		cancel := undo{
			order: "o", kind: undoCancel, channel: byProvider, value: 32000, shipping: 32000, xu: 2774, before: 397000,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(cancel.record(t))
		r.wantBalance(0)
	})
}

func TestACancelOfAFreeOrderClosesTheVoucher(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx := r.paidWithXu("o", 0, 0)
		r.handle(paidBreakdownRecord(t, "o", 0, goods(100000, 0, 130000), "s1"))
		cancel := undo{order: "o", kind: undoCancel, channel: byProvider, voucher: 130000, voucherUndone: 130000, allGoods: true}
		r.handle(cancel.record(t), cancel.record(t))
		r.wantBooked("cancel:o", booked(0, 0, 130000, 5000))
		r.wantBalance(0)
		if got := r.status(t, tx.ID); got.Status != store.PaymentStatusRefunded {
			t.Fatalf("payment %+v, want REFUNDED", got)
		}
	})
}
