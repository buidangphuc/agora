package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	bookedBooking  = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
	refusedBooking = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED
	onTheWay       = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	paidTransfer   = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
)

type keptUndo struct {
	Booking, Money, Code                 string
	Version                              int32
	CommissionBack, SellerNet, LateMoney int64
	MoneyStateAt                         time.Time
	NextAsk                              *time.Time
}

func readKept(t *testing.T, pool *pgxpool.Pool, undoID string) keptUndo {
	t.Helper()
	var k keptUndo
	if err := pool.QueryRow(t.Context(), `SELECT booking_state, money_state, answer_code, answer_version, commission_back, seller_net,
		late_money, money_state_at, next_ask_at FROM order_undos WHERE id = $1`, undoID).Scan(&k.Booking, &k.Money, &k.Code, &k.Version,
		&k.CommissionBack, &k.SellerNet, &k.LateMoney, &k.MoneyStateAt, &k.NextAsk); err != nil {
		t.Fatalf("read undo %s: %v", undoID, err)
	}
	return k
}

func (r *undoRig) cancelled(paid bool) (store.Order, string) {
	r.t.Helper()
	o := r.order(paid)
	if err := r.cancel(o.ID); err != nil {
		r.t.Fatal(err)
	}
	return o, "cancel:" + o.ID
}

func (r *undoRig) answer(a store.UndoAnswer, now time.Time) bool {
	r.t.Helper()
	applied, err := r.orders.ApplyUndoAnswer(r.t.Context(), a, now)
	if err != nil {
		r.t.Fatal(err)
	}
	return applied
}

func TestAnAnswerNeverTouchesTheOrder(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(true)
	before, err := r.orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: bookedBooking, Transfer: onTheWay, CommissionBack: 4638, SellerNet: -88135}, time.Now())
	after, err := r.orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) || after.UndoneGoods != before.UndoneGoods || after.Status != before.Status {
		t.Fatalf("order changed: %v -> %v", before, after)
	}
}

func TestOnlyANewerAnswerCounts(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(true)
	answer := func(v int32) store.UndoAnswer {
		return store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: v, Booking: bookedBooking, Transfer: onTheWay, SellerNet: int64(v)}
	}
	var applied []bool
	for _, v := range []int32{3, 1, 2, 3} {
		applied = append(applied, r.answer(answer(v), time.Now()))
	}
	if !slices.Equal(applied, []bool{true, false, false, false}) {
		t.Fatalf("applied = %v", applied)
	}
	var wg sync.WaitGroup
	for v := int32(4); v < 12; v++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.orders.ApplyUndoAnswer(t.Context(), answer(v), time.Now()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if k := readKept(t, r.pool, id); k.Version != 11 || k.SellerNet != 11 {
		t.Fatalf("kept = %+v", k)
	}
}

func TestAnAnswerForAnotherOrderOrNoUndoIsNotFound(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(true)
	for name, a := range map[string]store.UndoAnswer{
		"unknown undo":  {UndoID: "cancel:nothing", OrderID: o.ID, Version: 1, Booking: bookedBooking},
		"another order": {UndoID: id, OrderID: "another", Version: 1, Booking: bookedBooking},
	} {
		if _, err := r.orders.ApplyUndoAnswer(t.Context(), a, time.Now()); !errors.Is(err, store.ErrUndoNotFound) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if k := readKept(t, r.pool, id); k.Version != 0 || k.Booking != "waiting" {
		t.Fatalf("kept = %+v", k)
	}
}

func TestABookedUndoStaysBooked(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(true)
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: bookedBooking, Transfer: onTheWay}, time.Now())
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 2, Booking: refusedBooking, Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT}, time.Now())
	if k := readKept(t, r.pool, id); k.Booking != "booked" || k.Code != "" || k.Money != "on_the_way" {
		t.Fatalf("kept = %+v", k)
	}
}

func TestARefusedAnswerKeepsTheMoneyToSend(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(true)
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: refusedBooking, Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT}, time.Now())
	if k := readKept(t, r.pool, id); k.Booking != "refused" || k.Code != "above_payment" || k.Money != "to_send" || k.NextAsk != nil {
		t.Fatalf("kept = %+v", k)
	}
}

func TestEachTransferStateHasItsMoneyState(t *testing.T) {
	transfers := map[paymentv1.UndoTransferState]orderv1.UndoMoneyState{
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND: orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND,
		onTheWay:     orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY,
		paidTransfer: orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK:        orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND: orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND,
	}
	values := []paymentv1.UndoTransferState{99}
	for v := range paymentv1.UndoTransferState_name {
		values = append(values, paymentv1.UndoTransferState(v))
	}
	for c := range orderv1.UndoChannel_name {
		channel := orderv1.UndoChannel(c)
		for s := range orderv1.UndoMoneyState_name {
			current := orderv1.UndoMoneyState(s)
			for _, transfer := range values {
				want := current
				to, known := transfers[transfer]
				switch channel {
				case orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
					if known {
						want = to
					}
				case orderv1.UndoChannel_UNDO_CHANNEL_NONE:
					if known && transfer != paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND {
						want = to
					}
				}
				if got := store.MoneyStateAfter(channel, current, transfer); got != want {
					t.Fatalf("%v %v %v = %v, want %v", channel, current, transfer, got, want)
				}
			}
		}
	}
}

func TestLateMoneyMovesAnUnpaidCancel(t *testing.T) {
	r := newUndoRig(t)
	o, id := r.cancelled(false)
	at := time.Now().Truncate(time.Microsecond)
	first := readKept(t, r.pool, id)
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: bookedBooking, Transfer: paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED}, at)
	if k := readKept(t, r.pool, id); k.Money != "not_collected" || !k.MoneyStateAt.Equal(first.MoneyStateAt) || k.NextAsk != nil {
		t.Fatalf("kept = %+v", k)
	}
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 2, Booking: bookedBooking, Transfer: onTheWay, LateMoney: 392000}, at)
	k := readKept(t, r.pool, id)
	if k.Money != "on_the_way" || k.LateMoney != 392000 || !k.MoneyStateAt.Equal(at) || k.NextAsk == nil || !k.NextAsk.Equal(at.Add(24*time.Hour)) {
		t.Fatalf("kept = %+v", k)
	}
}

func TestADecisionWaitsForItsAnswerFromTheStart(t *testing.T) {
	r := newUndoRig(t)
	_, id := r.cancelled(true)
	var voucherGoods int64
	var body []byte
	var decidedAt time.Time
	if err := r.pool.QueryRow(t.Context(), `SELECT platform_voucher_goods, decided_event, decided_at FROM order_undos WHERE id = $1`, id).
		Scan(&voucherGoods, &body, &decidedAt); err != nil {
		t.Fatal(err)
	}
	k := readKept(t, r.pool, id)
	if k.Booking != "waiting" || k.Version != 0 || len(body) == 0 || k.NextAsk == nil || !k.NextAsk.Equal(decidedAt.Add(10*time.Minute)) {
		t.Fatalf("kept = %+v body = %d", k, len(body))
	}
	if voucherGoods != r.decided[0].Undo.VoucherGoods {
		t.Fatalf("voucher goods = %d", voucherGoods)
	}
}

func (r *undoRig) cashRefundByAgora() (store.Order, store.Undo) {
	r.t.Helper()
	o := r.order(false, func(o *store.Order) { o.XuAmount, o.DiscountAmount, o.PlatformDiscountAmount = 0, 0, 0 })
	mustExec(r.t, r.pool, `UPDATE orders SET status = $2, delivered_at = now() WHERE id = $1`, o.ID, int32(store.OrderStatusCompleted))
	u, err := r.returns.RefundGoodwill(r.t.Context(), o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: uid("g"), Goods: 10000, Note: "late", BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA}, time.Now())
	if err != nil {
		r.t.Fatal(err)
	}
	return o, u
}

func TestAnAnswerBeforeTheCashKeepsTheQuestion(t *testing.T) {
	for _, cashFirst := range []bool{false, true} {
		r := newUndoRig(t)
		o, u := r.cashRefundByAgora()
		answer := func() {
			r.answer(store.UndoAnswer{UndoID: u.ID, OrderID: o.ID, Version: 1, Booking: bookedBooking}, time.Now())
		}
		confirm := func() {
			if _, err := r.returns.ConfirmCash(t.Context(), u.ReturnID, store.By{}); err != nil {
				t.Fatal(err)
			}
		}
		before := time.Now()
		if cashFirst {
			confirm()
			answer()
		} else {
			answer()
			confirm()
		}
		k := readKept(t, r.pool, u.ID)
		if k.NextAsk == nil || k.NextAsk.Before(before.Add(10*time.Minute-time.Second)) || k.NextAsk.After(time.Now().Add(10*time.Minute)) {
			t.Fatalf("cash first %v: kept = %+v", cashFirst, k)
		}
	}
}

func TestAnAnswerBeforeTheRulingKeepsTheQuestion(t *testing.T) {
	for name, c := range map[string]struct {
		ruled    bool
		reported bool
		booking  paymentv1.UndoBookingState
	}{
		"answer first":              {booking: bookedBooking},
		"ruling first":              {ruled: true, booking: bookedBooking},
		"reported after the ruling": {ruled: true, reported: true, booking: bookedBooking},
		"refused":                   {ruled: true, booking: refusedBooking},
	} {
		r := newHoldRig(t)
		ret := r.cashIn("owes")
		answer := func() {
			r.answer(store.UndoAnswer{UndoID: ret.Undo.ID, OrderID: ret.OrderID, Version: 1, Booking: c.booking, Code: map[bool]paymentv1.UndoRefusal{true: aboveReceipt}[c.booking == refusedBooking]}, time.Now())
		}
		rule := func() { r.rule(ret.ID) }
		if c.ruled && c.booking == bookedBooking {
			rule()
			if c.reported {
				if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller); err != nil {
					t.Fatal(err)
				}
			}
			answer()
		} else {
			answer()
			rule()
		}
		k := readKept(t, r.pool, ret.Undo.ID)
		switch {
		case c.booking == refusedBooking:
			if k.NextAsk != nil {
				t.Errorf("%s: next question = %v", name, k.NextAsk)
			}
		case k.NextAsk == nil || k.NextAsk.After(time.Now().Add(11*time.Minute)) || k.NextAsk.Before(time.Now().Add(9*time.Minute)):
			t.Errorf("%s: next question = %v", name, k.NextAsk)
		}
	}
}
