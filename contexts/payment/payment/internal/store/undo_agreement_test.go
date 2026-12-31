package store_test

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type agreementSeries struct {
	cash                             bool
	items, shipping, platform, xu    int64
	value                            int64
	undos                            []store.UndoAsked
	wrong, again, cashDone, cashGone []bool
	booking                          []int
	creditAt                         int
}

func randomSeries(seed uint64, order, seller string) agreementSeries {
	rng := rand.New(rand.NewPCG(seed, 11))
	upTo := func(n int64) int64 {
		if n <= 0 {
			return 0
		}
		return rng.Int64N(n + 1)
	}
	s := agreementSeries{items: 1 + rng.Int64N(500000), shipping: upTo(50000), cash: rng.IntN(3) == 0}
	s.platform = upTo(s.items)
	if rng.IntN(4) == 0 {
		s.platform, s.shipping = s.items, s.shipping+1
	}
	bare := s.cash && rng.IntN(3) == 0
	if bare {
		s.platform = 0
	}
	s.value = s.items + s.shipping - s.platform
	if s.value == 0 {
		s.value, s.shipping = 1, s.shipping+1
	}
	if !bare {
		s.xu = upTo(s.value)
	}
	shipPaid := min(s.shipping, s.value)
	goodsPaid := s.value - shipPaid
	var seen, goodsDone, shipDone int64
	given := false
	voucherAt := func(done int64) int64 {
		if goodsPaid == 0 {
			return 0
		}
		return undocalc.Share(s.platform, done, goodsPaid)
	}
	add := func(kind orderv1.UndoKind, id, returnID string, goods, ship int64) {
		before, value := voucherAt(goodsDone), goods+ship
		u := books.Undo{
			ID: id, OrderID: order, SellerID: seller, Kind: kind, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
			BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, Before: seen, OrderValue: s.value, Goods: goods, Shipping: ship,
			GoodsPaid: goodsPaid,
		}
		goodsDone, shipDone, seen = goodsDone+goods, shipDone+ship, seen+value
		u.GoodsUndone = goodsDone
		u.AllGoodsUndone = kind != orderv1.UndoKind_UNDO_KIND_CANCEL && goodsDone == goodsPaid
		if goodsPaid == 0 {
			u.AllGoodsUndone = kind == orderv1.UndoKind_UNDO_KIND_CANCEL || (kind == orderv1.UndoKind_UNDO_KIND_RETURN && shipDone == shipPaid)
		}
		if kind == orderv1.UndoKind_UNDO_KIND_CANCEL {
			u.AllGoodsUndone = true
		}
		u.Xu = undocalc.Share(s.xu, seen, s.value) - undocalc.Share(s.xu, seen-value, s.value)
		u.Money = value - u.Xu
		u.Voucher = voucherAt(goodsDone) - before
		if goodsPaid == 0 && u.AllGoodsUndone && !given {
			given, u.Voucher = true, s.platform
		}
		u.VoucherGoods = u.Voucher
		if s.cash {
			u.Channel = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
		}
		if rng.IntN(4) == 0 {
			u.BorneBy = orderv1.UndoBearer_UNDO_BEARER_AGORA
		}
		s.undos = append(s.undos, store.UndoAsked{Undo: store.Undo{Undo: u, ReturnID: returnID, Seq: int32(len(s.undos) + 1), Asked: value}})
	}
	for i := range rng.IntN(5) {
		if seen == s.value {
			break
		}
		goods := upTo(goodsPaid - goodsDone)
		var ship int64
		if rng.IntN(3) == 0 {
			ship = upTo(shipPaid - shipDone)
		}
		goodwill := rng.IntN(3) == 0
		if goodwill && goodsPaid == 0 {
			ship = min(ship, shipPaid-shipDone-1)
		}
		if goods+ship <= 0 {
			continue
		}
		if goodwill {
			claim := ""
			if s.cash {
				claim = fmt.Sprintf("%s-claim%d", order, i)
			}
			add(orderv1.UndoKind_UNDO_KIND_GOODWILL, fmt.Sprintf("rpc:%s-g%d", order, i), claim, goods, ship)
		} else {
			add(orderv1.UndoKind_UNDO_KIND_RETURN, fmt.Sprintf("return:%s-%d", order, i), fmt.Sprintf("%s-%d", order, i), goods, ship)
		}
	}
	if s.cash {
		add(orderv1.UndoKind_UNDO_KIND_RETURN, "return:"+order+"-last", order+"-last", goodsPaid-goodsDone, shipPaid-shipDone)
	} else {
		add(orderv1.UndoKind_UNDO_KIND_CANCEL, "cancel:"+order, "", goodsPaid-goodsDone, shipPaid-shipDone)
	}
	n := len(s.undos)
	s.booking = rng.Perm(n)
	s.creditAt = rng.IntN(n + 1)
	for range n {
		s.wrong = append(s.wrong, rng.IntN(5) == 0)
		s.again = append(s.again, rng.IntN(4) == 0)
		done := s.cash && rng.IntN(2) == 0
		s.cashDone = append(s.cashDone, done)
		s.cashGone = append(s.cashGone, s.cash && !done && rng.IntN(3) == 0)
	}
	return s
}

type orderMoney struct {
	order *orderv1.OrderMoney
}

func (o orderMoney) ListOrderMoney(_ context.Context, req *orderv1.ListOrderMoneyRequest, _ ...grpc.CallOption) (*orderv1.ListOrderMoneyResponse, error) {
	if len(req.GetOrderIds()) == 0 {
		return &orderv1.ListOrderMoneyResponse{}, nil
	}
	return &orderv1.ListOrderMoneyResponse{Orders: []*orderv1.OrderMoney{o.order}}, nil
}

func linesOfSeller(t *testing.T, s stores, seller string) []string {
	t.Helper()
	byType, balance := ledgerOf(t, s, seller)
	out := []string{fmt.Sprint("balance ", balance)}
	for typ, entries := range byType {
		for _, e := range entries {
			out = append(out, fmt.Sprintf("%s %s %d", e.ReferenceID, typ, e.Amount))
		}
	}
	slices.SortFunc(out, cmp.Compare[string])
	return out
}

func TestAnySeriesBooksTheSameInBothStores(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	pg, memory := commissionStores(pool), inMemoryStores(t)
	both := []stores{memory, pg}
	for seed := range uint64(150) {
		order, seller := fmt.Sprintf("o-%d", seed), fmt.Sprintf("s-%d", seed)
		series := randomSeries(seed, order, seller)
		if !series.cash {
			for _, s := range both {
				tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{
					OrderID: order, BuyerID: "buyer", Amount: series.value - series.xu, XuAmount: series.xu,
				})
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				if tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				if tx.Amount > 0 {
					if err := s.receive(tx); err != nil {
						t.Fatalf("seed %d: %v", seed, err)
					}
				}
			}
		}
		view := &orderv1.OrderMoney{
			OrderId: order, SellerId: seller, PaidOnline: !series.cash, Status: orderv1.OrderStatus_ORDER_STATUS_PAID,
			TotalAmount: series.value - series.xu, XuAmount: series.xu, PlatformDiscountAmount: series.platform, ItemsSubtotal: series.items,
		}
		if series.cash {
			view.Status = orderv1.OrderStatus_ORDER_STATUS_SHIPPED
		}
		for _, in := range series.undos {
			u := in.Undo
			view.Undos = append(view.Undos, &orderv1.UndoMoney{
				UndoId: u.ID, Seq: u.Seq, Kind: u.Kind, Channel: u.Channel, BorneBy: u.BorneBy, BeforeValue: u.Before, GoodsValue: u.Goods,
				ShippingValue: u.Shipping, Money: u.Money, Xu: u.Xu, PlatformVoucher: u.Voucher, PlatformVoucherGoods: u.VoucherGoods,
				AllGoodsUndone: u.AllGoodsUndone,
			})
		}
		credited := false
		pending := map[string]bool{}
		for _, in := range series.undos {
			pending[in.Undo.ID] = true
		}
		check := func(step int) {
			t.Helper()
			if got, want := linesOfSeller(t, pg, seller), linesOfSeller(t, memory, seller); !slices.Equal(got, want) {
				t.Fatalf("seed %d step %d: postgres %v, memory %v", seed, step, got, want)
			}
			found, err := reconcile.Money(orderMoney{view}, store.NewReconcileBooks(pool))(ctx, job.Period{From: time.Unix(0, 0), To: time.Unix(0, 0)},
				[]job.Subject{{Rule: reconcile.RuleOrderPayment, ID: order}})
			if err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			for _, d := range found {
				_, undoID, _ := strings.Cut(d.ID, "/")
				if pending[undoID] || (!credited && d.Rule == reconcile.RuleSettlementEntry) {
					continue
				}
				t.Fatalf("seed %d step %d: %+v", seed, step, d)
			}
		}
		book := func(in store.UndoAsked) store.UndoAnswer {
			var answers [2]store.UndoAnswer
			for i, s := range both {
				a, err := s.settle.BookUndo(ctx, in)
				if err != nil {
					t.Fatalf("seed %d: %s: %v", seed, in.Undo.ID, err)
				}
				a.ChangedAt = time.Time{}
				answers[i] = a
			}
			if answers[0] != answers[1] {
				t.Fatalf("seed %d: %s: memory answers %+v, postgres %+v", seed, in.Undo.ID, answers[0], answers[1])
			}
			return answers[1]
		}
		versions := map[string]*orderv1.UndoMoney{}
		for _, u := range view.Undos {
			versions[u.UndoId] = u
		}
		answered := func(a store.UndoAnswer) {
			versions[a.UndoID].BookingState, versions[a.UndoID].AnswerVersion = a.State, a.Version
		}
		for step := 0; step <= len(series.undos); step++ {
			if step == series.creditAt {
				for _, s := range both {
					var err error
					if series.cash {
						err = s.settle.CreditCodShare(ctx, store.CodSale{
							OrderID: order, SellerID: seller, Cash: series.value - series.xu, Xu: series.xu, Voucher: series.platform,
						})
					} else {
						_, err = s.settle.CreditSettlement(ctx, order, seller, withBreakdown(series.items, series.platform, 500))
					}
					if err != nil {
						t.Fatalf("seed %d: credit: %v", seed, err)
					}
				}
				credited = true
				if series.cash {
					view.Status = orderv1.OrderStatus_ORDER_STATUS_COMPLETED
				}
				for _, in := range series.undos {
					if !pending[in.Undo.ID] {
						answered(book(in))
					}
				}
			}
			if step < len(series.undos) {
				i := series.booking[step]
				in := series.undos[i]
				if series.wrong[i] {
					wrong := in
					wrong.Invalid = true
					if got := book(wrong); got.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED {
						t.Fatalf("seed %d: a wrong %s was not refused: %+v", seed, in.Undo.ID, got)
					}
					check(step)
				}
				answered(book(in))
				delete(pending, in.Undo.ID)
				if state := cashStateOf(series, i); state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED {
					for _, s := range both {
						if err := s.settle.MoveUndoCash(ctx, in.Undo.ID, state); err != nil {
							t.Fatalf("seed %d: cash of %s: %v", seed, in.Undo.ID, err)
						}
					}
					versions[in.Undo.ID].MoneyState = state
					answered(book(in))
				}
				if series.again[i] {
					answered(book(in))
				}
			}
			check(step)
		}
	}
}

func cashStateOf(s agreementSeries, i int) orderv1.UndoMoneyState {
	switch {
	case s.cashDone[i]:
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	case s.cashGone[i]:
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
	default:
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED
	}
}
