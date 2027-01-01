package events_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	codeDisputeOpened   = notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_OPENED_SELLER
	codeRuledBuyer      = notificationv1.NotificationCode_NOTIFICATION_CODE_RULED_REFUND_BUYER
	codeRuledSeller     = notificationv1.NotificationCode_NOTIFICATION_CODE_RULED_REFUND_SELLER
	codeOwesRuledBuyer  = notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_RULED_BUYER
	codeOwesRuledSeller = notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_RULED_SELLER
	codeNotUpheldBuyer  = notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_NOT_UPHELD_BUYER
	codeNotUpheldSeller = notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_NOT_UPHELD_SELLER
	codeEndedByBuyer    = notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_ENDED_BY_BUYER_SELLER
	stageInDispute      = orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE
	stageOwesRuled      = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED
	stageRejected       = orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED
	stageUndoDone       = orderv1.UndoStage_UNDO_STAGE_UNDO_DONE
	actorBuyer          = orderv1.UndoActor_UNDO_ACTOR_BUYER
	actorSeller         = orderv1.UndoActor_UNDO_ACTOR_SELLER
	actorDispute        = orderv1.UndoActor_UNDO_ACTOR_DISPUTE
	cashOwed            = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
	cashSaid            = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	cashClosed          = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
)

func actors() []orderv1.UndoActor {
	var out []orderv1.UndoActor
	for v := range orderv1.UndoActor_name {
		out = append(out, orderv1.UndoActor(v))
	}
	slices.Sort(out)
	return out
}

func stages() []orderv1.UndoStage {
	var out []orderv1.UndoStage
	for v := range orderv1.UndoStage_name {
		out = append(out, orderv1.UndoStage(v))
	}
	slices.Sort(out)
	return out
}

func openedTold(amount int64, held bool) []told {
	p := &set{}
	if amount > 0 {
		p.Amount = money(amount)
	}
	if held {
		p.OrderMoneyHeld = proto.Bool(true)
	}
	return []told{forSeller(codeDisputeOpened, sellerReturns, p)}
}

func TestADisputeOfAClaimThatAskedForNothingNamesNoAmount(t *testing.T) {
	c := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageInDispute)
	c.PreviousStage, c.OrderMoneyHeld, c.RefundAmount = stageRejected, true, 0
	requireTold(t, c, openedTold(0, true)...)
}

func notUpheldTold() []told {
	return []told{forBuyer(codeNotUpheldBuyer, buyerReturns, &set{}), forSeller(codeNotUpheldSeller, sellerReturns, &set{})}
}

func owesRuledTold(amount int64, xu *int64) []told {
	return []told{
		forBuyer(codeOwesRuledBuyer, buyerReturns, &set{Amount: money(amount), Xu: xu}),
		forSeller(codeOwesRuledSeller, sellerReturns, &set{Amount: money(amount)}),
	}
}

func cashNotUpheldTold(state orderv1.UndoMoneyState, amount int64) []told {
	return []told{
		forBuyer(codeNotUpheldBuyer, buyerReturns, &set{Amount: money(amount), CashState: state.Enum()}),
		forSeller(codeNotUpheldSeller, sellerReturns, &set{Amount: money(amount), CashState: state.Enum()}),
	}
}

func saidNotUpheldTold(state orderv1.UndoMoneyState, amount int64) []told {
	out := cashNotUpheldTold(state, amount)
	out[0].params.Deadline = decideBy
	return out
}

func claimNotices(stage orderv1.UndoStage) []told {
	for _, row := range returnTable() {
		if row.stage == stage {
			return row.want
		}
	}
	return nil
}

func wantOfClaim(e *orderv1.ReturnChanged) []told {
	switch {
	case e.Stage == stageInDispute:
		return openedTold(e.RefundAmount, e.OrderMoneyHeld)
	case e.PreviousStage == stageInDispute && e.Stage == stageRejected:
		return notUpheldTold()
	}
	return claimNotices(e.Stage)
}

func wantOfCash(e *orderv1.UndoProgressed) []told {
	switch {
	case e.Stage == stageInDispute:
		return openedTold(e.Money, false)
	case e.Stage == stageOwesRuled:
		return owesRuledTold(e.Money, nil)
	case e.Actor == actorDispute && e.Stage == stageUndoDone:
		return notUpheldTold()
	case e.Actor == actorDispute && e.Stage == stageSaysPaid:
		return saidNotUpheldTold(e.MoneyState, e.Money)
	case e.Actor == actorDispute && (e.Stage == stageOwes || e.Stage == stageCashClosed):
		return cashNotUpheldTold(e.MoneyState, e.Money)
	case e.PreviousStage == stageInDispute && e.Actor == actorBuyer && e.Stage == stageUndoDone:
		return []told{forSeller(codeEndedByBuyer, sellerReturns, &set{Amount: money(e.Money)})}
	case e.PreviousStage == stageInDispute:
		return nil
	}
	return progressTable(e)
}

func TestEveryDisputeEventGivesTheNoticesOfTheTable(t *testing.T) {
	for _, stage := range stages() {
		for _, previous := range stages() {
			for _, actor := range actors() {
				for _, f := range everyFlags {
					for _, held := range []bool{false, true} {
						c := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stage)
						c.PreviousStage, c.Actor, c.OrderMoneyHeld, c.RefundAmount = previous, actor, held, 120000
						c.ActorIsBuyer, c.ActorIsSeller, c.BuyerErased, c.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
						want := wantOfClaim(c)
						if stage == orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER {
							want = []told{forSeller(codeRequested, sellerReturns, &set{Amount: money(120000), Deadline: decideBy})}
						}
						requireTold(t, c, heard(f, want)...)
					}
					for _, channel := range []orderv1.UndoChannel{channelCash, channelNone} {
						p := progress(stage, channel, 70000)
						p.PreviousStage, p.Actor, p.MoneyState = previous, actor, cashOwed
						p.ActorIsBuyer, p.ActorIsSeller, p.BuyerErased, p.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
						requireTold(t, p, heard(f, wantOfCash(p))...)
					}
				}
				if t.Failed() {
					t.FailNow()
				}
			}
		}
		for _, actor := range actors() {
			for _, f := range everyFlags {
				d := decidedFor(payments[0], kindReturn, 0, stage)
				d.Actor = actor
				d.ActorIsBuyer, d.ActorIsSeller, d.BuyerErased, d.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
				want := decidedTable(payments[0], d)
				switch {
				case actor == actorDispute && stage == stageBooking:
					want = []told{
						forBuyer(codeRuledBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000)}),
						forSeller(codeRuledSeller, sellerReturns, &set{Amount: money(105000)}),
					}
				case actor == actorDispute && stage == stageOwesRuled:
					want = owesRuledTold(100000, money(5000))
				}
				requireTold(t, d, heard(f, want)...)
			}
		}
		if t.Failed() {
			t.FailNow()
		}
	}
}

func ruled(stage orderv1.UndoStage, amount, xu int64) *orderv1.UndoDecided {
	channel := channelProvider
	if stage == stageOwesRuled {
		channel = channelCash
	}
	e := undo(kindReturn, channel, amount, xu)
	e.Stage, e.Actor, e.PaymentMethod = stage, actorDispute, methodMomo
	return e
}

func TestARulingReplacesTheNoticeOfARefund(t *testing.T) {
	requireTold(t, ruled(stageBooking, 100000, 5000),
		forBuyer(codeRuledBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000)}),
		forSeller(codeRuledSeller, sellerReturns, &set{Amount: money(105000)}))
	requireTold(t, ruled(stageOwesRuled, 70000, 5000), owesRuledTold(70000, money(5000))...)
	requireTold(t, ruled(stageBooking, 0, 5000),
		forBuyer(codeRuledBuyer, buyerReturns, &set{Xu: money(5000)}),
		forSeller(codeRuledSeller, sellerReturns, &set{Amount: money(5000)}))
	requireTold(t, ruled(stageBooking, 100000, 0),
		forBuyer(codeRuledBuyer, buyerReturns, &set{Amount: money(100000)}),
		forSeller(codeRuledSeller, sellerReturns, &set{Amount: money(100000)}))
	requireTold(t, ruled(stageOwesRuled, 70000, 0), owesRuledTold(70000, nil)...)
}

func TestARulingAsksTheSellerForTheGoods(t *testing.T) {
	online := ruled(stageBooking, 100000, 5000)
	online.Lines = undoLines()
	requireTold(t, online,
		forBuyer(codeRuledBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000)}),
		forSeller(codeRuledSeller, sellerReturns, &set{Amount: money(105000), Units: unitsIn(online)}))
	cash := ruled(stageOwesRuled, 70000, 0)
	cash.Lines = undoLines()
	requireTold(t, cash,
		forBuyer(codeOwesRuledBuyer, buyerReturns, &set{Amount: money(70000)}),
		forSeller(codeOwesRuledSeller, sellerReturns, &set{Amount: money(70000), Units: unitsIn(cash)}))
}

func endOfCash(stage orderv1.UndoStage, state orderv1.UndoMoneyState, amount int64) *orderv1.UndoProgressed {
	e := progress(stage, channelCash, amount)
	e.Actor, e.PreviousStage, e.MoneyState = actorDispute, stageInDispute, state
	return e
}

func TestTheEndOfADisputeRepeatsNoEarlierNotice(t *testing.T) {
	rejection := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageRejected)
	rejection.PreviousStage, rejection.Actor = stageInDispute, actorDispute
	requireTold(t, rejection, notUpheldTold()...)
	requireTold(t, endOfCash(stageUndoDone, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, 120000), notUpheldTold()...)
	requireTold(t, endOfCash(stageCashClosed, cashClosed, 50000), cashNotUpheldTold(cashClosed, 50000)...)
	requireTold(t, endOfCash(stageOwes, cashOwed, 70000), cashNotUpheldTold(cashOwed, 70000)...)
	requireTold(t, endOfCash(stageSaysPaid, cashSaid, 90000), saidNotUpheldTold(cashSaid, 90000)...)
}

func TestHeldMoneyIsNamedOnlyWhenOrderSaysSo(t *testing.T) {
	for name, tc := range map[string]struct {
		method orderv1.UndoChannel
		held   bool
	}{
		"online, held":     {channelProvider, true},
		"online, released": {channelProvider, false},
		"cash on delivery": {channelCash, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := claim(orderv1.ReturnStatus_RETURN_STATUS_REJECTED, stageInDispute)
			e.PreviousStage, e.Actor, e.ActorIsBuyer, e.RefundAmount, e.OrderMoneyHeld = stageRejected, actorBuyer, true, 120000, tc.held
			requireTold(t, e, openedTold(120000, tc.held)...)
		})
	}
	cash := progress(stageInDispute, channelCash, 70000)
	cash.PreviousStage, cash.Actor, cash.ActorIsBuyer = stageSaysPaid, actorBuyer, true
	requireTold(t, cash, openedTold(70000, false)...)
}
