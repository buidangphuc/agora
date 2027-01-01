package store_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheHoldsOfAReturnAnswerAboutThem(t *testing.T) {
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(n int) *time.Time { d := day.AddDate(0, 0, n); return &d }
	holds := store.Holds{
		{DisputeID: "lost", ClosedAt: at(1), End: store.HoldDisputeRejected, Until: at(9)},
		{DisputeID: "staff", ClosedAt: at(3), End: store.HoldClosedByStaff, Until: at(5)},
		{DisputeID: "open", ConfirmedAt: at(4)},
	}
	if open := holds.Open(); open == nil || open.DisputeID != "open" {
		t.Errorf("Open = %+v", open)
	}
	if !holds.Shown() || (store.Holds{{DisputeID: "new"}}).Shown() || holds[:2].Open() != nil {
		t.Error("only an open and confirmed hold is shown")
	}
	if !holds.SettledSince(*at(1)) || holds.SettledSince(*at(2)) {
		t.Error("settled by a rejected dispute on day 1 and by nothing later")
	}
	if got := holds.RejectedAt(); got == nil || !got.Equal(*at(1)) {
		t.Errorf("RejectedAt = %v", got)
	}
	if got := holds.Until(); got == nil || !got.Equal(*at(9)) {
		t.Errorf("Until = %v", got)
	}
}

var disputeNow = time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC)

func daysAgo(n int) *time.Time { d := disputeNow.AddDate(0, 0, -n); return &d }

func rejectedClaim(id string, days int, holds ...store.DisputeHold) store.OrderReturn {
	return store.OrderReturn{
		ID: id, Status: store.ReturnStatusRejected, StatusChangedAt: *daysAgo(days), Holds: holds,
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND,
		Lines: []store.ClaimLine{{ItemID: "a", Quantity: 1}, {ItemID: "b", Quantity: 1}},
	}
}

func cashClaim(state orderv1.UndoMoneyState, days int, holds ...store.DisputeHold) store.OrderReturn {
	from := daysAgo(days).Add(store.ApprovedCashGrace)
	return store.OrderReturn{
		ID: "r1", Status: store.ReturnStatusRefundDecided, StatusChangedAt: *daysAgo(days), Holds: holds,
		Undo: &store.Undo{MoneyState: state, MoneyStateAt: *daysAgo(days), DisputeFrom: &from, Money: 500, Holds: holds},
	}
}

func lost(closed int) store.DisputeHold {
	return store.DisputeHold{DisputeID: "d0", ClosedAt: daysAgo(closed), End: store.HoldDisputeRejected}
}

func until(days int) store.DisputeHold {
	return store.DisputeHold{DisputeID: "d0", ClosedAt: daysAgo(30), End: store.HoldClosedByStaff, Until: daysAgo(days)}
}

func TestWhenAReturnCanBeDisputed(t *testing.T) {
	const (
		owes = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
		says = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	)
	unconfirmed := store.DisputeHold{DisputeID: "d1", OpenedAt: *daysAgo(1)}
	confirmed := store.DisputeHold{DisputeID: "d1", OpenedAt: *daysAgo(1), ConfirmedAt: daysAgo(1)}
	past, ahead := *daysAgo(1), disputeNow.Add(time.Hour)
	shipped := store.Order{Status: store.OrderStatusShipped}
	done := store.Order{Status: store.OrderStatusCompleted, ReturnWindowEndsAt: &past}
	inWindow := store.Order{Status: store.OrderStatusCompleted, ReturnWindowEndsAt: &ahead}
	released := store.Order{Status: store.OrderStatusCompleted, ReturnsClosedAt: &past}
	cancelled := store.Order{Status: store.OrderStatusCancelled}
	again := func(days, ago int) store.OrderReturn {
		r := rejectedClaim("r1", days)
		r.DisputeAgainUntil = daysAgo(ago)
		return r
	}
	rows := []struct {
		name string
		ret  store.OrderReturn
		o    store.Order
		want bool
	}{
		{"1 a confirmed hold is open", rejectedClaim("r1", 1, confirmed), shipped, false},
		{"2 an unconfirmed hold is open", rejectedClaim("r1", 30, unconfirmed), released, true},
		{"3 the order is released", rejectedClaim("r1", 1), released, false},
		{"3 the order is cancelled", rejectedClaim("r1", 1, until(-1)), cancelled, false},
		{"4 time given back", rejectedClaim("r1", 30, until(-1)), done, true},
		{"4 time given back is over", rejectedClaim("r1", 30, until(1)), done, false},
		{"5 the rejection was disputed", rejectedClaim("r1", 3, lost(1)), shipped, false},
		{"5 a dispute before this rejection", rejectedClaim("r1", 3, lost(5)), shipped, true},
		{"5 the report was disputed", cashClaim(says, 3, lost(1)), shipped, false},
		{"5 a dispute before this report", cashClaim(says, 3, lost(5)), shipped, true},
		{"6 shipped", rejectedClaim("r1", 90), shipped, true},
		{"6 a young rejection", rejectedClaim("r1", 6), done, true},
		{"6 the window is open", rejectedClaim("r1", 30), inWindow, true},
		{"6 an old rejection", rejectedClaim("r1", 8), done, false},
		{"6 before the more days end", again(30, -7), done, true},
		{"6 in the last hour of the more days", func() store.OrderReturn {
			r := rejectedClaim("r1", 30)
			r.DisputeAgainUntil = &ahead
			return r
		}(), done, true},
		{"6 after the more days", again(30, 1), done, false},
		{"7 cash owed before dispute_from", cashClaim(owes, 2), done, false},
		{"7 cash owed from dispute_from on", cashClaim(owes, 3), done, true},
		{"7 cash owed 2 days after a lost dispute", cashClaim(owes, 30, lost(2)), done, false},
		{"7 cash owed 3 days after a lost dispute", cashClaim(owes, 30, lost(3)), done, true},
		{"7 reported for 6 days", cashClaim(says, 6), done, true},
		{"7 reported for 7 days", cashClaim(says, 7), done, false},
		{"8 a pending return", store.OrderReturn{Status: store.ReturnStatusPending}, shipped, false},
	}
	for _, r := range rows {
		if got := store.CanEscalate(r.ret, r.o, disputeNow); got != r.want {
			t.Errorf("%s: CanEscalate = %v, want %v", r.name, got, r.want)
		}
	}
}

func TestTheLimitOfAnAwardLeavesRoomForEarlierHolds(t *testing.T) {
	other := func(opened int, goods int64) store.OrderReturn {
		r := rejectedClaim("r0", 3, store.DisputeHold{DisputeID: "d0", OpenedAt: *daysAgo(opened), AwardGoods: goods})
		r.Lines = []store.ClaimLine{{ItemID: "b", Quantity: 1}}
		return r
	}
	mine := store.DisputeHold{DisputeID: "d1", OpenedAt: *daysAgo(2)}
	onlyA := rejectedClaim("r1", 3)
	onlyA.Lines = []store.ClaimLine{{ItemID: "a", Quantity: 1}}
	noGoods := func(id string, status store.ReturnStatus, amount int64) store.OrderReturn {
		return store.OrderReturn{ID: id, Status: status, Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, GoodsAmount: amount, RefundAmount: amount}
	}
	cash := cashClaim(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, 3)
	rows := []struct {
		name   string
		claims []store.OrderReturn
		ret    store.OrderReturn
		want   store.Award
		may    error
	}{
		{"a whole return brings the fee", nil, rejectedClaim("r1", 3), store.Award{Goods: 1000, Shipping: 100, Limit: 1100}, nil},
		{"a part of the goods", nil, onlyA, store.Award{Goods: 600, Limit: 600}, nil},
		{"money without goods has no fee", nil, noGoods("r1", store.ReturnStatusRejected, 300), store.Award{Goods: 300, Limit: 300}, nil},
		{"an earlier hold", []store.OrderReturn{other(5, 400)}, rejectedClaim("r1", 3, mine), store.Award{Goods: 600, Limit: 600}, nil},
		{"a claim without a hold stands behind every hold", []store.OrderReturn{other(1, 400)}, rejectedClaim("r1", 3), store.Award{Goods: 600, Limit: 600}, nil},
		{"a later hold", []store.OrderReturn{other(1, 400)}, rejectedClaim("r1", 3, mine), store.Award{Goods: 1000, Shipping: 100, Limit: 1100}, nil},
		{"equal times go by return id", []store.OrderReturn{other(2, 400)}, rejectedClaim("r1", 3, mine), store.Award{Goods: 600, Limit: 600}, nil},
		{"open claims have the goods", []store.OrderReturn{noGoods("r0", store.ReturnStatusPending, 1000)}, rejectedClaim("r1", 3), store.Award{}, store.ErrDisputeNotAllowed},
		{"an earlier hold has the goods", []store.OrderReturn{func() store.OrderReturn {
			r := noGoods("r0", store.ReturnStatusRejected, 1000)
			r.StatusChangedAt = *daysAgo(3)
			r.Holds = store.Holds{{DisputeID: "d0", OpenedAt: *daysAgo(5), AwardGoods: 1000}}
			return r
		}()}, rejectedClaim("r1", 3), store.Award{}, store.ErrDisputeNotAllowed},
		{"cash that is decided", nil, cash, store.Award{Limit: 500, Fixed: true}, nil},
	}
	for _, r := range rows {
		in := claimInput(1000, 100, 600, 400)
		in.Claims = append(r.claims, r.ret)
		got, err := store.AwardLimit(in, r.ret)
		if err != nil || got != r.want {
			t.Errorf("%s: AwardLimit = %+v, %v, want %+v", r.name, got, err, r.want)
		}
		if err := store.MayDispute(in, r.ret, disputeNow); !errors.Is(err, r.may) {
			t.Errorf("%s: MayDispute = %v, want %v", r.name, err, r.may)
		}
	}
}

func TestTheLimitOfAnAwardReservesWhatAnEarlierHoldStores(t *testing.T) {
	earlier := func(line string, stored int64) store.OrderReturn {
		r := rejectedClaim("r0", 3, store.DisputeHold{DisputeID: "d0", OpenedAt: *daysAgo(5), AwardGoods: stored})
		r.Lines = []store.ClaimLine{{ItemID: line, Quantity: 1}}
		return r
	}
	mine := func(line string) store.OrderReturn {
		r := rejectedClaim("r1", 3)
		r.Lines = []store.ClaimLine{{ItemID: line, Quantity: 1}}
		return r
	}
	rows := []struct {
		name          string
		earlier, line string
		stored, want  int64
	}{
		{"stored below the worth of the units", "a", "b", 300, 300},
		{"stored 0", "a", "b", 0, 400},
		{"the units stay taken", "b", "a", 100, 500},
		{"the units stay taken with stored 0", "b", "a", 0, 600},
	}
	for _, r := range rows {
		in := claimInput(1000, 100, 600, 400)
		in.Order.UndoneGoods = 400
		ret := mine(r.line)
		in.Claims = []store.OrderReturn{earlier(r.earlier, r.stored), ret}
		got, err := store.AwardLimit(in, ret)
		if want := (store.Award{Goods: r.want, Limit: r.want}); err != nil || got != want {
			t.Errorf("%s: AwardLimit = %+v, %v, want %+v", r.name, got, err, want)
		}
		if err := store.MayDispute(in, ret, disputeNow); err != nil {
			t.Errorf("%s: MayDispute = %v", r.name, err)
		}
	}
}

func TestADisputeIsRefusedInItsWords(t *testing.T) {
	in := claimInput(1000, 100, 600, 400)
	open := rejectedClaim("r1", 3, store.DisputeHold{DisputeID: "d1", ConfirmedAt: daysAgo(1)})
	if err := store.MayDispute(in, open, disputeNow); !errors.Is(err, store.ErrDisputeOpen) {
		t.Errorf("confirmed hold: %v", err)
	}
	pending := store.OrderReturn{ID: "r1", Status: store.ReturnStatusPending}
	if err := store.MayDispute(in, pending, disputeNow); !errors.Is(err, store.ErrDisputeNotAllowed) {
		t.Errorf("pending: %v", err)
	}
	in.Order.Items = nil
	if err := store.MayDispute(in, rejectedClaim("r1", 3), disputeNow); !errors.Is(err, store.ErrDisputeNotAllowed) {
		t.Errorf("an undo that cannot be calculated: %v", err)
	}
}

func TestStaffCloseOnlyAnOldUnconfirmedHold(t *testing.T) {
	old, young := *daysAgo(1), daysAgo(1).Add(time.Second)
	rows := map[string]struct {
		hold store.DisputeHold
		want bool
	}{
		"24 hours old": {store.DisputeHold{OpenedAt: old}, true},
		"younger":      {store.DisputeHold{OpenedAt: young}, false},
		"confirmed":    {store.DisputeHold{OpenedAt: old, ConfirmedAt: &old}, false},
		"closed":       {store.DisputeHold{OpenedAt: old, ClosedAt: &old}, false},
	}
	for name, r := range rows {
		if got := store.HoldClosable(r.hold, disputeNow); got != r.want {
			t.Errorf("%s: HoldClosable = %v, want %v", name, got, r.want)
		}
	}
}

func TestAHoldIsPlannedOnlyForTheReturnItNames(t *testing.T) {
	in := claimInput(1000, 100, 600, 400)
	in.Claims = []store.OrderReturn{rejectedClaim("r1", 3)}
	in.Claims[0].OrderID, in.Claims[0].BuyerID = "o1", "b1"
	ask := store.HoldAsk{ReturnID: "r1", OrderID: "o1", DisputeID: "d1", BuyerID: "b1"}
	rows := map[string]struct {
		change func(*store.HoldAsk)
		used   *store.DisputeHold
		want   error
	}{
		"an unknown return":          {func(a *store.HoldAsk) { a.ReturnID = "r9" }, nil, store.ErrReturnNotFound},
		"another order":              {func(a *store.HoldAsk) { a.OrderID = "o9" }, nil, store.ErrReturnNotFound},
		"another buyer":              {func(a *store.HoldAsk) { a.BuyerID = "b9" }, nil, store.ErrReturnNotFound},
		"the id of a closed hold":    {func(*store.HoldAsk) {}, &store.DisputeHold{ReturnID: "r1", ClosedAt: daysAgo(1)}, store.ErrDisputeIDTaken},
		"the id of another return":   {func(*store.HoldAsk) {}, &store.DisputeHold{ReturnID: "r9"}, store.ErrDisputeIDTaken},
		"the id of the hold that is": {func(*store.HoldAsk) {}, &store.DisputeHold{ReturnID: "r1"}, nil},
	}
	for name, r := range rows {
		got := ask
		r.change(&got)
		if _, _, err := store.PlanHold(in, got, r.used, disputeNow); !errors.Is(err, r.want) {
			t.Errorf("%s: PlanHold = %v, want %v", name, err, r.want)
		}
	}
}

func TestAnAnnouncementIsPlannedByWhatIsStored(t *testing.T) {
	news := store.DisputeNews{DisputeID: "d1", OrderID: "o1", ReturnID: "r1", Version: 1, At: *daysAgo(1)}
	claim := func(holds ...store.DisputeHold) store.OrderReturn {
		r := rejectedClaim("r1", 3, holds...)
		r.OrderID = "o1"
		return r
	}
	pending := claim()
	pending.Status = store.ReturnStatusPending
	confirmed := store.DisputeHold{DisputeID: "d2", OpenedAt: *daysAgo(2), ConfirmedAt: daysAgo(2)}
	inserted := &store.HoldWrite{Hold: store.DisputeHold{
		DisputeID: "d1", ReturnID: "r1", OrderID: "o1", OpenedAt: news.At, AskedAt: news.At,
		ConfirmedAt: &disputeNow, Version: 1, AwardGoods: 1000, AwardShipping: 100,
	}}
	rows := []struct {
		name      string
		ret       store.OrderReturn
		orderID   string
		returnID  string
		cancelled bool
		want      *store.HoldWrite
		err       error
	}{
		{"without any hold", claim(), "o1", "r1", false, inserted, nil},
		{"an unknown return", claim(), "o1", "r9", false, nil, store.ErrReturnNotFound},
		{"another order", claim(), "o9", "r1", false, nil, store.ErrReturnNotFound},
		{"another dispute is confirmed", claim(confirmed), "o1", "r1", false, nil, store.ErrDisputeOther},
		{"a claim that cannot be held", pending, "o1", "r1", false, nil, nil},
		{"a cancelled order", claim(), "o1", "r1", true, nil, nil},
	}
	for _, r := range rows {
		in := claimInput(1000, 100, 600, 400)
		if r.cancelled {
			in.Order.Status = store.OrderStatusCancelled
		}
		in.Claims = []store.OrderReturn{r.ret}
		n := news
		n.OrderID, n.ReturnID = r.orderID, r.returnID
		got, err := store.PlanConfirm(in, n, disputeNow)
		if !errors.Is(err, r.err) || !reflect.DeepEqual(got, r.want) {
			t.Errorf("%s: PlanConfirm = %+v, %v, want %+v, %v", r.name, got, err, r.want, r.err)
		}
	}
}
