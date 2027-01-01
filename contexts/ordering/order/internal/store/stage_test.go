package store_test

import (
	"fmt"
	"testing"
	"time"

	ordering "github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type (
	stage = orderv1.UndoStage
	money = orderv1.UndoMoneyState
)

const (
	stWaiting   = orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER
	stScheduled = orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED
	stRejected  = orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED
	stClosed    = orderv1.UndoStage_UNDO_STAGE_RETURN_CLOSED
	stBooking   = orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING
	stOnTheWay  = orderv1.UndoStage_UNDO_STAGE_MONEY_ON_THE_WAY
	stStuck     = orderv1.UndoStage_UNDO_STAGE_MONEY_STUCK
	stRefused   = orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED
	stPaid      = orderv1.UndoStage_UNDO_STAGE_MONEY_PAID
	stOwes      = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH
	stSaysPaid  = orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID
	stRuled     = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED
	stCashShut  = orderv1.UndoStage_UNDO_STAGE_CASH_CLOSED
	stUncollect = orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED
	stDone      = orderv1.UndoStage_UNDO_STAGE_UNDO_DONE
	stAlready   = orderv1.UndoStage_UNDO_STAGE_CANCELLED_ALREADY_REFUNDED
	stDisputed  = orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE
)

var claimStages = map[store.ReturnStatus]stage{
	store.ReturnStatusPending:       stWaiting,
	store.ReturnStatusApproved:      stScheduled,
	store.ReturnStatusRejected:      stRejected,
	store.ReturnStatusClosed:        stClosed,
	store.ReturnStatusRefundDecided: orderv1.UndoStage_UNDO_STAGE_UNSPECIFIED,
}

var cashStages = map[money]stage{
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:       stOwes,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:  stSaysPaid,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED: stRuled,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE:         stDone,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED:       stCashShut,
}

var bookedStages = map[money]stage{
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND:         stBooking,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY:      stOnTheWay,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK:           stStuck,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID:            stPaid,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND:    stPaid,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND: stDone,
}

func allowedByTheTable(kind orderv1.UndoKind, channel orderv1.UndoChannel, state money, booking paymentv1.UndoBookingState, code paymentv1.UndoRefusal, value int64) bool {
	const (
		cancel   = orderv1.UndoKind_UNDO_KIND_CANCEL
		goodwill = orderv1.UndoKind_UNDO_KIND_GOODWILL
		provider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
		cash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
		none     = orderv1.UndoChannel_UNDO_CHANNEL_NONE
	)
	if kind == cancel && channel == cash || kind == goodwill && (value == 0 || channel == none) {
		return false
	}
	if booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED && code != 0 ||
		booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED && code == 0 {
		return false
	}
	if state == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND {
		return true
	}
	_, isCash := cashStages[state]
	_, isTransfer := bookedStages[state]
	switch channel {
	case provider:
		return isTransfer
	case none:
		return state == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED ||
			isTransfer && state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND
	case cash:
		return isCash
	}
	return false
}

func wantStage(t *testing.T, u store.Undo) stage {
	t.Helper()
	unsent := u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED ||
		u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND
	none := u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE
	cancel := u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL
	if s, ok := cashStages[u.MoneyState]; ok && u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && u.Money > 0 {
		return s
	}
	switch {
	case none && unsent && u.Refusal == paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT:
		return stRefused
	case none && unsent, cancel && u.Value == 0 && u.Before == 0:
		return stUncollect
	case cancel && u.Value == 0:
		return stAlready
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED:
		return stRefused
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING:
		return stBooking
	}
	if s, ok := bookedStages[u.MoneyState]; ok {
		return s
	}
	if _, ok := cashStages[u.MoneyState]; ok && u.Money == 0 {
		return stDone
	}
	t.Fatalf("no row of the table for a booked undo in %v", u.MoneyState)
	return 0
}

func TestEveryStateHasItsStage(t *testing.T) {
	reached := map[stage]bool{}
	for value := range orderv1.ReturnStatus_name {
		status := store.ReturnStatus(value)
		if status == 0 {
			continue
		}
		want, ok := claimStages[status]
		if !ok {
			if status == 4 || status == 5 {
				continue
			}
			t.Fatalf("claim status %v has no row", status)
		}
		if got := store.StageOfClaim(store.OrderReturn{Status: status}); got != want {
			t.Errorf("claim %v = %v, want %v", status, got, want)
		}
		reached[want] = true
	}
	for s := range orderv1.UndoMoneyState_name {
		state := money(s)
		_, isCash := cashStages[state]
		_, isTransfer := bookedStages[state]
		if state != 0 && !isCash && !isTransfer && state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED {
			t.Fatalf("money state %v has no row", state)
		}
	}
	for kind := range orderv1.UndoKind_name {
		for channel := range orderv1.UndoChannel_name {
			for state := range orderv1.UndoMoneyState_name {
				for booking := range paymentv1.UndoBookingState_name {
					for code := range paymentv1.UndoRefusal_name {
						for _, value := range []int64{0, 10} {
							for _, before := range []int64{0, 10} {
								for _, cash := range []int64{0, value} {
									u := store.Undo{
										Kind: orderv1.UndoKind(kind), Channel: orderv1.UndoChannel(channel), MoneyState: money(state),
										Booking: paymentv1.UndoBookingState(booking), Refusal: paymentv1.UndoRefusal(code),
										Value: value, Before: before, Money: cash, Xu: value - cash,
									}
									if u.Kind == 0 || u.Channel == 0 || u.MoneyState == 0 || u.Booking == 0 ||
										!allowedByTheTable(u.Kind, u.Channel, u.MoneyState, u.Booking, u.Refusal, value) {
										continue
									}
									want := wantStage(t, u)
									got := store.StageOfUndo(u)
									if got != want || got == 0 {
										t.Fatalf("%s = %v, want %v", fmt.Sprintf("%v %v %v %v %v value %d before %d money %d",
											u.Kind, u.Channel, u.MoneyState, u.Booking, u.Refusal, value, before, cash), got, want)
									}
									reached[got] = true
								}
							}
						}
					}
				}
			}
		}
	}
	reached[store.StageOfClaim(store.OrderReturn{Status: store.ReturnStatusRejected, Disputed: true})] = true
	for s, name := range orderv1.UndoStage_name {
		if s != 0 && !reached[stage(s)] {
			t.Errorf("no state gives %s", name)
		}
	}
}

func TestAnOpenDisputeHasItsStage(t *testing.T) {
	check := func(name string, got, without stage, disputed bool) {
		t.Helper()
		want := without
		if disputed {
			want = stDisputed
		}
		if got != want {
			t.Errorf("%s, disputed %v: stage %v, want %v", name, disputed, got, want)
		}
	}
	for _, disputed := range []bool{false, true} {
		ret := store.OrderReturn{Status: store.ReturnStatusRejected, Disputed: disputed}
		check("rejected claim", store.StageOfClaim(ret), stRejected, disputed)
		for state, without := range map[money]stage{
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:      stOwes,
			orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID: stSaysPaid,
		} {
			u := store.Undo{
				Kind: orderv1.UndoKind_UNDO_KIND_RETURN, Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH,
				MoneyState: state, Money: 10, Value: 10, Disputed: disputed,
			}
			check(state.String(), store.StageOfUndo(u), without, disputed)
		}
	}
	none := store.StageDeadline(stDisputed, &store.OrderReturn{}, &store.Undo{}, store.Order{Status: store.OrderStatusShipped})
	if none != nil {
		t.Errorf("in dispute: deadline %v, want none", none)
	}
}

func TestTheDeadlineIsTheOneThatActs(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	approve, refund := at.Add(48*time.Hour), at.Add(72*time.Hour)
	claim := func(status store.ReturnStatus) store.OrderReturn {
		return store.OrderReturn{Status: status, StatusChangedAt: at, AutoApproveAt: &approve, AutoRefundAt: &refund}
	}
	is := func(name string, got *time.Time, want time.Time) {
		t.Helper()
		if got == nil || !got.Equal(want) {
			t.Errorf("%s: deadline %v, want %v", name, got, want)
		}
	}
	none := func(name string, got *time.Time) {
		t.Helper()
		if got != nil {
			t.Errorf("%s: deadline %v, want none", name, got)
		}
	}
	shipped := store.Order{Status: store.OrderStatusShipped}
	for status, want := range map[store.ReturnStatus]time.Time{store.ReturnStatusPending: approve, store.ReturnStatusApproved: refund} {
		ret := claim(status)
		is("claim", store.StageDeadline(store.StageOfClaim(ret), &ret, nil, shipped), want)
	}

	rejected := claim(store.ReturnStatusRejected)
	deadline := func(o store.Order) *time.Time { return store.StageDeadline(stRejected, &rejected, nil, o) }
	onTheRoad := deadline(shipped)
	is("shipped", onTheRoad, at.Add(store.ReturnClaimWindow))
	for _, now := range []time.Time{onTheRoad.Add(-time.Second), onTheRoad.Add(365 * 24 * time.Hour)} {
		if !ordering.CanEscalate(rejected, shipped, now) {
			t.Errorf("shipped: no dispute at %v", now)
		}
	}
	for name, window := range map[string]time.Time{"window inside the claim time": at.Add(time.Hour), "window after it": at.Add(30 * 24 * time.Hour)} {
		completed := store.Order{Status: store.OrderStatusCompleted, ReturnWindowEndsAt: &window}
		got := deadline(completed)
		want := at.Add(store.ReturnClaimWindow)
		if window.After(want) {
			want = window
		}
		is(name, got, want)
		if !ordering.CanEscalate(rejected, completed, got.Add(-time.Second)) || ordering.CanEscalate(rejected, completed, *got) {
			t.Errorf("%s: the right to dispute does not end at %v", name, got)
		}
		if got.Before(*onTheRoad) {
			t.Errorf("%s: completing the order moved the deadline to %v", name, got)
		}
	}
	none("cancelled", deadline(store.Order{Status: store.OrderStatusCancelled}))
	none("closed", store.StageDeadline(stClosed, &rejected, nil, shipped))

	from := at.Add(store.ApprovedCashGrace)
	owed := store.Undo{MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, MoneyStateAt: at, DisputeFrom: &from}
	ret := store.OrderReturn{Status: store.ReturnStatusRefundDecided, Undo: &owed}
	got := store.StageDeadline(stOwes, &ret, &owed, shipped)
	is("owed", got, from)
	if ordering.CanEscalate(ret, shipped, got.Add(-time.Second)) || !ordering.CanEscalate(ret, shipped, *got) {
		t.Errorf("owed: the right to dispute does not begin at %v", got)
	}
	said := store.Undo{MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID, MoneyStateAt: at}
	ret.Undo = &said
	got = store.StageDeadline(stSaysPaid, &ret, &said, shipped)
	is("reported", got, at.Add(store.CashAnswerWindow))
	if !ordering.CanEscalate(ret, shipped, got.Add(-time.Second)) || ordering.CanEscalate(ret, shipped, *got) {
		t.Errorf("reported: the right to dispute does not end at %v", got)
	}
	for _, s := range []stage{stBooking, stOnTheWay, stStuck, stRefused, stPaid, stRuled, stCashShut, stUncollect, stDone, stAlready} {
		none(s.String(), store.StageDeadline(s, &ret, &owed, shipped))
	}

	end := at.Add(store.ReturnClaimWindow)
	later := end.Add(48 * time.Hour)
	shown := func(s stage, ret store.OrderReturn, now time.Time) *time.Time {
		return store.ShownDeadline(s, &ret, ret.Undo, shipped, now)
	}
	unconfirmed := store.Holds{{DisputeID: "d1", OpenedAt: at}}

	held := claim(store.ReturnStatusRejected)
	held.Holds = unconfirmed
	is("rejection held before its end", shown(stRejected, held, end.Add(-time.Second)), end)
	none("rejection held after its end", shown(stRejected, held, end))
	is("the stored end of a held rejection", store.StageDeadline(stRejected, &held, nil, shipped), end)
	none("rejection without a hold after its end", shown(stRejected, rejected, end))

	report := said
	report.Holds = unconfirmed
	reported := store.OrderReturn{Status: store.ReturnStatusRefundDecided, Undo: &report, Holds: unconfirmed}
	is("report held before its end", shown(stSaysPaid, reported, end.Add(-time.Second)), end)
	none("report held after its end", shown(stSaysPaid, reported, end))
	is("the stored end of a held report", store.StageDeadline(stSaysPaid, nil, &report, shipped), end)
	is("report without a hold after its end", shown(stSaysPaid, store.OrderReturn{Status: store.ReturnStatusRefundDecided, Undo: &said}, end), end)

	again := claim(store.ReturnStatusRejected)
	again.DisputeAgainUntil = &later
	is("more days after the own claim", deadline(shipped), end)
	is("more days after the own claim", store.StageDeadline(stRejected, &again, nil, shipped), later)
	again.DisputeAgainUntil, again.Holds = nil, store.Holds{{ClosedAt: &at, End: store.HoldClosedByStaff, Until: &later}}
	is("time given back to a rejection", store.StageDeadline(stRejected, &again, nil, shipped), later)
	again.Holds = store.Holds{{ClosedAt: &at, End: store.HoldRuledForSeller}}
	none("a disputed rejection", store.StageDeadline(stRejected, &again, nil, shipped))

	given := said
	given.Holds = store.Holds{{ClosedAt: &at, End: store.HoldClosedByStaff, Until: &later}}
	is("time given back to a report", store.StageDeadline(stSaysPaid, nil, &given, shipped), later)
	unpaid := owed
	unpaid.Holds = store.Holds{{ClosedAt: &end, End: store.HoldDisputeRejected}}
	is("owed after a lost dispute", store.StageDeadline(stOwes, nil, &unpaid, shipped), end.Add(store.ApprovedCashGrace))
}
