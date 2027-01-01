package events_test

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var decideBy = timestamppb.New(time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC))

const (
	buyerOrder    = "/account/orders/O1"
	buyerReturns  = "/account/orders/O1?tab=returns"
	sellerOrder   = "/seller/orders/O1"
	sellerReturns = "/seller/orders/O1?tab=returns"
)

const (
	codeRequested        = notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REQUESTED_SELLER
	codeEndedBuyer       = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER
	codeEndedSeller      = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER
	codeUnpaid           = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_UNPAID_BUYER
	codeCancelRefund     = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_REFUND_BUYER
	codeCancelSeller     = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_SELLER
	codeScheduledBuyer   = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_BUYER
	codeScheduledSeller  = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_SELLER
	codeRejected         = notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REJECTED_BUYER
	codeDecidedBuyer     = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DECIDED_BUYER
	codeDecidedSeller    = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DECIDED_SELLER
	codeOwesBuyer        = notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_CASH_BUYER
	codeOwesSeller       = notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_CASH_SELLER
	codeSaysPaid         = notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_SAYS_PAID_BUYER
	codeDelayed          = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DELAYED_BUYER
	codeArrived          = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_ARRIVED_BUYER
	codeLate             = notificationv1.NotificationCode_NOTIFICATION_CODE_LATE_MONEY_BUYER
	codeClosedBuyer      = notificationv1.NotificationCode_NOTIFICATION_CODE_CASH_CLOSED_BUYER
	codeClosedSeller     = notificationv1.NotificationCode_NOTIFICATION_CODE_CASH_CLOSED_SELLER
	codeAlreadyRefunded  = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_ALREADY_REFUNDED_BUYER
	codeByHand           = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_PAID_BY_HAND_BUYER
	codeBeforePayment    = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_BEFORE_PAYMENT_BUYER
	codeNoGoods          = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_REQUESTED_SELLER
	codeNothingDue       = notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_NOTHING_DUE_BUYER
	methodMomo           = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO
	methodCOD            = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	methodVouchers       = paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED
	channelProvider      = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
	channelCash          = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	channelNone          = orderv1.UndoChannel_UNDO_CHANNEL_NONE
	kindCancel           = orderv1.UndoKind_UNDO_KIND_CANCEL
	kindReturn           = orderv1.UndoKind_UNDO_KIND_RETURN
	kindGoodwill         = orderv1.UndoKind_UNDO_KIND_GOODWILL
	stageBooking         = orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING
	stageOnTheWay        = orderv1.UndoStage_UNDO_STAGE_MONEY_ON_THE_WAY
	stageStuck           = orderv1.UndoStage_UNDO_STAGE_MONEY_STUCK
	stageRefused         = orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED
	stagePaid            = orderv1.UndoStage_UNDO_STAGE_MONEY_PAID
	stageOwes            = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH
	stageSaysPaid        = orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID
	stageCashClosed      = orderv1.UndoStage_UNDO_STAGE_CASH_CLOSED
	stageNotCollected    = orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED
	stageAlreadyRefunded = orderv1.UndoStage_UNDO_STAGE_CANCELLED_ALREADY_REFUNDED
)

type told struct {
	user   string
	code   notificationv1.NotificationCode
	params *notificationv1.NotificationParams
	link   string
}

type set = notificationv1.NotificationParams

func forBuyer(code notificationv1.NotificationCode, link string, p *set) told {
	p.OrderId = proto.String("O1")
	return told{"B1", code, p, link}
}

func forSeller(code notificationv1.NotificationCode, link string, p *set) told {
	p.OrderId = proto.String("O1")
	return told{"S1", code, p, link}
}

func money(v int64) *int64 { return proto.Int64(v) }

func requireTold(t *testing.T, msg proto.Message, want ...told) {
	t.Helper()
	got := buildAll(t, msg)
	if len(got) != len(want) {
		t.Fatalf("%v: notices = %v, want %v", msg, got, want)
	}
	for i, n := range got {
		w := want[i]
		audience := toBuyer
		if w.user == "S1" {
			audience = toSeller
		}
		if n.GetUserId() != w.user || n.GetCode() != w.code || n.GetLinkUrl() != w.link || !proto.Equal(n.GetParams(), w.params) ||
			n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY || n.GetAudience() != audience {
			t.Errorf("%v: notice %d = %v, want %s %v %v %s", msg, i, n, w.user, w.code, w.params, w.link)
		}
	}
}

type flags struct{ actorBuyer, actorSeller, buyerErased, sellerErased bool }

var everyFlags = []flags{{}, {actorBuyer: true}, {actorSeller: true}, {actorBuyer: true, actorSeller: true}, {buyerErased: true}, {sellerErased: true}}

func heard(f flags, all []told) []told {
	return slices.DeleteFunc(slices.Clone(all), func(n told) bool {
		if n.user == "B1" {
			return f.actorBuyer || f.buyerErased
		}
		return f.actorSeller || f.sellerErased
	})
}

type paidBy struct {
	name     string
	method   paymentv1.PaymentMethod
	channel  orderv1.UndoChannel
	paid     bool
	money    int64
	unpaid   notificationv1.NotificationCode
	toldSale bool
}

var payments = []paidBy{
	{"online", methodMomo, channelProvider, true, 100000, codeUnpaid, true},
	{"cash", methodCOD, channelNone, false, 100000, codeUnpaid, true},
	{"vouchers", methodVouchers, channelProvider, true, 0, codeUnpaid, true},
	{"never paid", methodMomo, channelNone, false, 100000, codeBeforePayment, false},
}

func decidedFor(p paidBy, kind orderv1.UndoKind, reason orderv1.CancelReason, stage orderv1.UndoStage) *orderv1.UndoDecided {
	e := undo(kind, p.channel, p.money, 5000)
	e.CancelReason, e.Stage, e.PaymentMethod, e.DeadlineAt = reason, stage, p.method, decideBy
	e.ReturnReason = orderv1.ReturnReason_RETURN_REASON_DAMAGED
	if p.paid {
		e.SalePaidAt = shipBy
	}
	return e
}

func units(n int32) *int32 {
	if n == 0 {
		return nil
	}
	return proto.Int32(n)
}

func claimLines() []*orderv1.ReturnLineFact {
	return []*orderv1.ReturnLineFact{{OrderItemId: "I1", Quantity: 2}, {OrderItemId: "I2", Quantity: 1}}
}

func undoLines() []*orderv1.UndoLineFact {
	return []*orderv1.UndoLineFact{{OrderItemId: "I1", Quantity: 2}, {OrderItemId: "I2", Quantity: 1}}
}

func unitsIn(e *orderv1.UndoDecided) *int32 {
	var n int32
	for _, l := range e.Lines {
		n += l.Quantity
	}
	return units(n)
}

func worthNothing(e *orderv1.UndoDecided, actor orderv1.UndoActor, asked int64) {
	e.Value, e.Money, e.Xu, e.Actor, e.AskedValue, e.Lines = 0, 0, 0, actor, asked, undoLines()
}

var decisions = []func(*orderv1.UndoDecided){
	func(*orderv1.UndoDecided) {},
	func(e *orderv1.UndoDecided) { e.Lines = undoLines() },
	func(e *orderv1.UndoDecided) { worthNothing(e, orderv1.UndoActor_UNDO_ACTOR_SYSTEM, 0) },
	func(e *orderv1.UndoDecided) { worthNothing(e, orderv1.UndoActor_UNDO_ACTOR_DISPUTE, 0) },
	func(e *orderv1.UndoDecided) { worthNothing(e, orderv1.UndoActor_UNDO_ACTOR_SYSTEM, 82396) },
}

func decidedTable(p paidBy, e *orderv1.UndoDecided) []told {
	var amount *int64
	if e.Money > 0 {
		amount = money(e.Money)
	}
	var xu *int64
	if e.Xu > 0 {
		xu = money(e.Xu)
	}
	reason := e.CancelReason.Enum()
	stage := e.Stage
	if stage == 0 || orderv1.UndoStage_name[int32(stage)] == "" {
		return nil
	}
	if e.Kind == kindCancel && slices.Contains(deliveryReasons, e.CancelReason) {
		params := &set{CancelReason: reason, Xu: money(e.Xu)}
		if p.paid && e.Money > 0 {
			params.Amount, params.Currency = money(e.Money), proto.String("VND")
		}
		return []told{forBuyer(codeEndedBuyer, buyerOrder, params), forSeller(codeEndedSeller, sellerOrder, &set{CancelReason: reason})}
	}
	toSellerCancel := forSeller(codeCancelSeller, sellerOrder, &set{CancelReason: reason})
	switch {
	case e.Kind == kindCancel && stage == stageNotCollected && p.unpaid == codeBeforePayment:
		return []told{forBuyer(codeBeforePayment, buyerOrder, &set{CancelReason: reason, Xu: money(e.Xu)})}
	case e.Kind == kindCancel && stage == stageNotCollected:
		out := []told{forBuyer(codeUnpaid, buyerOrder, &set{CancelReason: reason, Xu: money(e.Xu)})}
		if p.toldSale {
			out = append(out, toSellerCancel)
		}
		return out
	case e.Kind == kindCancel && stage == stageAlreadyRefunded:
		return []told{forBuyer(codeAlreadyRefunded, buyerReturns, &set{CancelReason: reason}), toSellerCancel}
	case e.Kind == kindCancel && stage == stageBooking:
		return []told{forBuyer(codeCancelRefund, buyerReturns, &set{CancelReason: reason, Amount: amount, Xu: money(e.Xu)}), toSellerCancel}
	case (e.Kind == kindReturn || e.Kind == kindGoodwill) && stage == stageBooking:
		seller := forSeller(codeDecidedSeller, sellerReturns, &set{Amount: money(e.Money + e.Xu), UndoKind: e.Kind.Enum(), ReturnReason: e.ReturnReason.Enum(), Units: unitsIn(e)})
		switch {
		case e.Kind != kindReturn || e.Value > 0:
			return []told{forBuyer(codeDecidedBuyer, buyerReturns, &set{Amount: amount, Xu: money(e.Xu)}), seller}
		case e.Actor == orderv1.UndoActor_UNDO_ACTOR_DISPUTE || e.AskedValue > 0:
			return []told{forBuyer(codeNothingDue, buyerReturns, &set{}), seller}
		}
		return []told{seller}
	case (e.Kind == kindReturn || e.Kind == kindGoodwill) && stage == stageOwes:
		return []told{
			forBuyer(codeOwesBuyer, buyerReturns, &set{Amount: money(e.Money), Xu: xu, Deadline: decideBy}),
			forSeller(codeOwesSeller, sellerReturns, &set{Amount: money(e.Money), Units: unitsIn(e)}),
		}
	case e.Actor == orderv1.UndoActor_UNDO_ACTOR_DISPUTE && stage == stageOwesRuled:
		return []told{
			forBuyer(codeOwesRuledBuyer, buyerReturns, &set{Amount: money(e.Money), Xu: xu}),
			forSeller(codeOwesRuledSeller, sellerReturns, &set{Amount: money(e.Money)}),
		}
	}
	return nil
}

func returnTable() map[orderv1.ReturnStatus]struct {
	stage orderv1.UndoStage
	want  []told
} {
	type row = struct {
		stage orderv1.UndoStage
		want  []told
	}
	return map[orderv1.ReturnStatus]row{
		orderv1.ReturnStatus_RETURN_STATUS_UNSPECIFIED: {},
		orderv1.ReturnStatus_RETURN_STATUS_PENDING: {orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER, []told{
			forSeller(codeRequested, sellerReturns, &set{Amount: money(120000), Deadline: decideBy}),
		}},
		orderv1.ReturnStatus_RETURN_STATUS_APPROVED: {orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED, []told{
			forBuyer(codeScheduledBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000), Deadline: decideBy}),
			forSeller(codeScheduledSeller, sellerReturns, &set{Amount: money(105000), Deadline: decideBy}),
		}},
		orderv1.ReturnStatus_RETURN_STATUS_REJECTED: {orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED, []told{
			forBuyer(codeRejected, buyerReturns, &set{RejectReason: orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED.Enum(), Deadline: decideBy}),
		}},
		orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED: {},
		orderv1.ReturnStatus_RETURN_STATUS_CLOSED:         {stage: orderv1.UndoStage_UNDO_STAGE_RETURN_CLOSED},
	}
}

func claim(status orderv1.ReturnStatus, stage orderv1.UndoStage) *orderv1.ReturnChanged {
	e := returnChanged(status)
	e.Stage, e.DeadlineAt, e.Money, e.Xu = stage, decideBy, 100000, 5000
	e.RejectReason = orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED
	return e
}

func claimTable(e *orderv1.ReturnChanged, want []told) []told {
	switch {
	case e.Status == orderv1.ReturnStatus_RETURN_STATUS_PENDING && e.Kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY:
		return []told{forSeller(codeNoGoods, sellerReturns, &set{
			Amount: money(120000), UndoKind: kindReturn.Enum(), ReturnReason: e.ReasonCode.Enum(), Deadline: decideBy,
		})}
	case e.Status == orderv1.ReturnStatus_RETURN_STATUS_PENDING && len(e.Lines) > 0:
		return []told{forSeller(codeRequested, sellerReturns, &set{Amount: money(120000), Units: units(3), Deadline: decideBy})}
	case e.Status == orderv1.ReturnStatus_RETURN_STATUS_APPROVED && e.Money == 0 && e.Xu == 0:
		return []told{
			forBuyer(codeNothingDue, buyerReturns, &set{}),
			forSeller(codeScheduledSeller, sellerReturns, &set{Amount: money(0), Deadline: decideBy}),
		}
	}
	return want
}

var lateStages = []orderv1.UndoStage{stageRefused, stageOnTheWay, stageStuck}

func progress(stage orderv1.UndoStage, channel orderv1.UndoChannel, amount int64) *orderv1.UndoProgressed {
	return &orderv1.UndoProgressed{
		UndoId: "U1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", Stage: stage, Channel: channel, Money: amount, Xu: 5000,
		DeadlineAt: decideBy, PaymentMethod: methodMomo,
	}
}

func progressTable(e *orderv1.UndoProgressed) []told {
	var amount *int64
	if e.Money > 0 {
		amount = money(e.Money)
	}
	late := e.Channel == channelNone && slices.Contains(lateStages, e.Stage)
	var out []told
	if late {
		out = append(out, forBuyer(codeLate, buyerReturns, &set{Amount: amount}))
	}
	switch e.Stage {
	case stageInDispute:
		out = append(out, forSeller(codeDisputeOpened, sellerReturns, &set{Amount: money(e.Money)}))
	case stageOwesRuled:
		out = append(out, forBuyer(codeOwesRuledBuyer, buyerReturns, &set{Amount: money(e.Money)}),
			forSeller(codeOwesRuledSeller, sellerReturns, &set{Amount: money(e.Money)}))
	case stageSaysPaid:
		out = append(out, forBuyer(codeSaysPaid, buyerReturns, &set{Amount: money(e.Money), Deadline: decideBy}))
	case stageStuck, stageRefused:
		out = append(out, forBuyer(codeDelayed, buyerReturns, &set{}))
	case stagePaid:
		if e.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND {
			out = append(out, forBuyer(codeByHand, buyerReturns, &set{Amount: money(e.Money)}))
		} else {
			out = append(out, forBuyer(codeArrived, buyerReturns, &set{Amount: money(e.Money), PaymentMethod: e.PaymentMethod.Enum()}))
		}
	case stageCashClosed:
		out = append(out, forBuyer(codeClosedBuyer, buyerReturns, &set{Amount: money(e.Money)}),
			forSeller(codeClosedSeller, sellerReturns, &set{Amount: money(e.Money)}))
	}
	return out
}

var namedStages = []orderv1.UndoStage{
	orderv1.UndoStage_UNDO_STAGE_UNSPECIFIED, orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER,
	orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED, orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED,
	orderv1.UndoStage_UNDO_STAGE_RETURN_CLOSED, stageBooking, stageOnTheWay, stageStuck, stageRefused, stagePaid, stageOwes,
	stageSaysPaid, orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED, stageCashClosed, stageNotCollected,
	orderv1.UndoStage_UNDO_STAGE_UNDO_DONE, stageAlreadyRefunded, orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE,
}

func TestEveryUndoEventGivesTheNoticesOfTheTable(t *testing.T) {
	for v, name := range orderv1.UndoStage_name {
		if !slices.Contains(namedStages, orderv1.UndoStage(v)) {
			t.Errorf("the table does not name the stage %s", name)
		}
	}
	claims := returnTable()
	for v, name := range orderv1.ReturnStatus_name {
		row, ok := claims[orderv1.ReturnStatus(v)]
		if !ok {
			t.Errorf("the table does not name the status %s", name)
		}
		for k := range orderv1.ReturnKind_name {
			for _, nothing := range []bool{false, true} {
				for _, f := range everyFlags {
					e := claim(orderv1.ReturnStatus(v), row.stage)
					e.Kind = orderv1.ReturnKind(k)
					e.ReasonCode = orderv1.ReturnReason_RETURN_REASON_DAMAGED
					if e.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS {
						e.Lines = claimLines()
					}
					if nothing {
						e.Money, e.Xu = 0, 0
					}
					e.ActorIsBuyer, e.ActorIsSeller, e.BuyerErased, e.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
					requireTold(t, e, heard(f, claimTable(e, row.want))...)
				}
			}
		}
	}
	for v := range orderv1.UndoStage_name {
		stage := orderv1.UndoStage(v)
		for _, p := range payments {
			for k := range orderv1.UndoKind_name {
				for r := range orderv1.CancelReason_name {
					reason := orderv1.CancelReason(r)
					if orderv1.UndoKind(k) != kindCancel && reason != 0 {
						continue
					}
					variants := decisions
					if orderv1.UndoKind(k) != kindReturn {
						variants = decisions[:1]
					}
					for _, variant := range variants {
						for _, f := range everyFlags {
							e := decidedFor(p, orderv1.UndoKind(k), reason, stage)
							variant(e)
							e.ActorIsBuyer, e.ActorIsSeller, e.BuyerErased, e.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
							requireTold(t, e, heard(f, decidedTable(p, e))...)
						}
					}
				}
			}
		}
		for _, channel := range []orderv1.UndoChannel{channelProvider, channelCash, channelNone} {
			for state := range orderv1.UndoMoneyState_name {
				for _, amount := range []int64{0, 70000} {
					for _, f := range everyFlags {
						e := progress(stage, channel, amount)
						e.MoneyState = orderv1.UndoMoneyState(state)
						e.ActorIsBuyer, e.ActorIsSeller, e.BuyerErased, e.SellerErased = f.actorBuyer, f.actorSeller, f.buyerErased, f.sellerErased
						requireTold(t, e, heard(f, progressTable(e))...)
					}
				}
			}
		}
		if t.Failed() {
			t.FailNow()
		}
	}
}

func TestAnEventWithoutAStageTellsNobody(t *testing.T) {
	for _, stage := range []orderv1.UndoStage{0, 99} {
		for typ, msg := range map[string]proto.Message{
			undoDecidedType:   decidedFor(payments[0], kindCancel, orderv1.CancelReason_CANCEL_REASON_OTHER, stage),
			returnChangedType: claim(orderv1.ReturnStatus_RETURN_STATUS_PENDING, stage),
			undoProgressType:  progress(stage, channelNone, 1000),
		} {
			t.Run(fmt.Sprintf("%s/%d", typ, stage), func(t *testing.T) {
				tx := &scriptedTx{}
				err := events.NewOrderHandler(&scriptedPool{tx: tx}, slog.New(slog.DiscardHandler))(context.Background(), record(envelopeOf(t, "e1", typ, msg)))
				if err != nil || len(tx.created) != 0 || tx.commits != 1 {
					t.Fatalf("error %v, notices %v, commits %d, want none, none and 1", err, tx.created, tx.commits)
				}
			})
		}
	}
}

func refund(actor orderv1.UndoActor, actorIsSeller bool) *orderv1.UndoDecided {
	e := decidedFor(payments[0], kindReturn, 0, stageBooking)
	e.Actor, e.ActorIsSeller = actor, actorIsSeller
	return e
}

func codesFor(t *testing.T, msg proto.Message, user string) []notificationv1.NotificationCode {
	t.Helper()
	var out []notificationv1.NotificationCode
	for _, n := range buildAll(t, msg) {
		if n.GetUserId() == user {
			out = append(out, n.GetCode())
		}
	}
	return out
}

func TestTheClickerHearsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		e      *orderv1.UndoDecided
		seller []notificationv1.NotificationCode
	}{
		"by the seller":                   {refund(orderv1.UndoActor_UNDO_ACTOR_SELLER, true), nil},
		"by staff":                        {refund(orderv1.UndoActor_UNDO_ACTOR_STAFF, false), []notificationv1.NotificationCode{codeDecidedSeller}},
		"by a staff member who is seller": {refund(orderv1.UndoActor_UNDO_ACTOR_STAFF, true), nil},
		"by the timer":                    {refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false), []notificationv1.NotificationCode{codeDecidedSeller}},
	} {
		if got := codesFor(t, tc.e, "S1"); !slices.Equal(got, tc.seller) {
			t.Errorf("%s: seller %v, want %v", name, got, tc.seller)
		}
	}
	own := decidedFor(payments[0], kindCancel, orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND, stageBooking)
	own.ActorIsBuyer = true
	if got := codesFor(t, own, "B1"); len(got) != 0 {
		t.Errorf("own cancel: buyer %v", got)
	}
	staff := decidedFor(payments[0], kindCancel, orderv1.CancelReason_CANCEL_REASON_OTHER, stageBooking)
	staff.Actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
	if got := codesFor(t, staff, "B1"); !slices.Equal(got, []notificationv1.NotificationCode{codeCancelRefund}) {
		t.Errorf("cancel by staff: buyer %v", got)
	}
}

func TestAnUnpaidCancelNamesNoMoney(t *testing.T) {
	cash := decidedFor(paidBy{method: methodCOD, channel: channelNone, money: 392000}, kindCancel, orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL, stageNotCollected)
	cash.Xu = 37000
	reason := orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL.Enum()
	requireTold(t, cash,
		forBuyer(codeUnpaid, buyerOrder, &set{CancelReason: reason, Xu: money(37000)}),
		forSeller(codeCancelSeller, sellerOrder, &set{CancelReason: reason}))

	expired := decidedFor(payments[3], kindCancel, orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED, stageNotCollected)
	expired.Xu = 0
	requireTold(t, expired, forBuyer(codeBeforePayment, buyerOrder, &set{CancelReason: orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED.Enum()}))
}

func TestACancelAfterAFullRefundDoesNotDenyThePayment(t *testing.T) {
	reason := orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL.Enum()
	staff := decidedFor(payments[0], kindCancel, *reason, stageAlreadyRefunded)
	staff.Money, staff.Xu = 0, 0
	requireTold(t, staff,
		forBuyer(codeAlreadyRefunded, buyerReturns, &set{CancelReason: reason}),
		forSeller(codeCancelSeller, sellerOrder, &set{CancelReason: reason}))

	lost := orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED.Enum()
	parcel := decidedFor(payments[0], kindCancel, *lost, stageAlreadyRefunded)
	parcel.Money, parcel.Xu = 0, 0
	requireTold(t, parcel,
		forBuyer(codeEndedBuyer, buyerOrder, &set{CancelReason: lost}),
		forSeller(codeEndedSeller, sellerOrder, &set{CancelReason: lost}))
}

func TestTheCancelNoticeNamesWhatIsLeft(t *testing.T) {
	reason := orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE.Enum()
	e := decidedFor(payments[0], kindCancel, *reason, stageBooking)
	e.Money, e.Xu, e.OrderValue, e.BeforeValue = 373724, 35276, 429000, 20000
	requireTold(t, e,
		forBuyer(codeCancelRefund, buyerReturns, &set{CancelReason: reason, Amount: money(373724), Xu: money(35276)}),
		forSeller(codeCancelSeller, sellerOrder, &set{CancelReason: reason}))
}

func TestACancelByAParcelIsToldOnce(t *testing.T) {
	closed := claim(orderv1.ReturnStatus_RETURN_STATUS_CLOSED, orderv1.UndoStage_UNDO_STAGE_RETURN_CLOSED)
	requireTold(t, closed)
	for _, r := range deliveryReasons {
		e := decidedFor(payments[0], kindCancel, r, stageBooking)
		requireTold(t, e,
			forBuyer(codeEndedBuyer, buyerOrder, &set{CancelReason: r.Enum(), Amount: money(100000), Xu: money(5000), Currency: proto.String("VND")}),
			forSeller(codeEndedSeller, sellerOrder, &set{CancelReason: r.Enum()}))
	}
}

func TestMoneyPaidByHandHasItsOwnNotice(t *testing.T) {
	e := progress(stagePaid, channelProvider, 70000)
	e.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND
	requireTold(t, e, forBuyer(codeByHand, buyerReturns, &set{Amount: money(70000)}))
}

func TestAnAnswerThatSkipsAStage(t *testing.T) {
	requireTold(t, progress(stagePaid, channelProvider, 70000),
		forBuyer(codeArrived, buyerReturns, &set{Amount: money(70000), PaymentMethod: methodMomo.Enum()}))
}

func TestEveryCodeOfAnOrderHasAnAudienceAndAType(t *testing.T) {
	money := []notificationv1.NotificationCode{codeRequested, codeEndedBuyer, codeEndedSeller}
	for v := range notificationv1.NotificationCode_name {
		code := notificationv1.NotificationCode(v)
		if v == 0 || (code >= notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_PRICE_DROPPED_SUBSCRIBER &&
			code <= notificationv1.NotificationCode_NOTIFICATION_CODE_REFERRAL_REWARD_RELEASED_REFERRER) {
			continue
		}
		if events.AudienceOf(code) == notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_UNSPECIFIED {
			t.Errorf("%v has no audience", code)
		}
		want := notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER
		if v >= 100 || slices.Contains(money, code) {
			want = notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY
		}
		if got := events.KindOf(code); got != want {
			t.Errorf("%v: type %v, want %v", code, got, want)
		}
	}
}

func TestTheSellerKnowsWhetherGoodsCome(t *testing.T) {
	pending := func(kind orderv1.ReturnKind) *orderv1.ReturnChanged {
		e := claim(orderv1.ReturnStatus_RETURN_STATUS_PENDING, orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER)
		e.Kind, e.ReasonCode = kind, orderv1.ReturnReason_RETURN_REASON_DAMAGED
		return e
	}
	goods := pending(orderv1.ReturnKind_RETURN_KIND_GOODS)
	goods.Lines = claimLines()
	requireTold(t, goods, forSeller(codeRequested, sellerReturns, &set{Amount: money(120000), Units: units(3), Deadline: decideBy}))

	damaged := pending(orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY)
	damaged.RefundAmount = 20000
	requireTold(t, damaged, forSeller(codeNoGoods, sellerReturns, &set{
		Amount: money(20000), UndoKind: kindReturn.Enum(), ReturnReason: orderv1.ReturnReason_RETURN_REASON_DAMAGED.Enum(), Deadline: decideBy,
	}))

	requireTold(t, pending(orderv1.ReturnKind_RETURN_KIND_UNSPECIFIED),
		forSeller(codeRequested, sellerReturns, &set{Amount: money(120000), Deadline: decideBy}))
}

func TestAnAmountThatIsGoneIsTold(t *testing.T) {
	for _, worth := range []int64{82396, 30000} {
		approved := claim(orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED)
		approved.Money, approved.Xu = worth, 0
		requireTold(t, approved,
			forBuyer(codeScheduledBuyer, buyerReturns, &set{Amount: money(worth), Deadline: decideBy}),
			forSeller(codeScheduledSeller, sellerReturns, &set{Amount: money(worth), Deadline: decideBy}))

		decided := refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false)
		worthNothing(decided, orderv1.UndoActor_UNDO_ACTOR_SYSTEM, worth)
		requireTold(t, decided,
			forBuyer(codeNothingDue, buyerReturns, &set{}),
			forSeller(codeDecidedSeller, sellerReturns, &set{Amount: money(0), UndoKind: kindReturn.Enum(), ReturnReason: decided.ReturnReason.Enum(), Units: units(3)}))
	}
}

func TestTheUnitsStandWithTheDecision(t *testing.T) {
	two := []*orderv1.UndoLineFact{{OrderItemId: "I1", Quantity: 2}}
	online := refund(orderv1.UndoActor_UNDO_ACTOR_STAFF, false)
	online.Lines = two
	reason := online.ReturnReason.Enum()
	requireTold(t, online,
		forBuyer(codeDecidedBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000)}),
		forSeller(codeDecidedSeller, sellerReturns, &set{Amount: money(105000), UndoKind: kindReturn.Enum(), ReturnReason: reason, Units: units(2)}))

	cash := decidedFor(payments[1], kindReturn, 0, stageOwes)
	cash.Actor, cash.Lines = orderv1.UndoActor_UNDO_ACTOR_STAFF, two
	requireTold(t, cash,
		forBuyer(codeOwesBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000), Deadline: decideBy}),
		forSeller(codeOwesSeller, sellerReturns, &set{Amount: money(100000), Units: units(2)}))

	noGoods := refund(orderv1.UndoActor_UNDO_ACTOR_STAFF, false)
	requireTold(t, noGoods,
		forBuyer(codeDecidedBuyer, buyerReturns, &set{Amount: money(100000), Xu: money(5000)}),
		forSeller(codeDecidedSeller, sellerReturns, &set{Amount: money(105000), UndoKind: kindReturn.Enum(), ReturnReason: reason}))
}
