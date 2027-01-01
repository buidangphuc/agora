package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func UndoDecidedEventID(undoID string) string { return "undo-decided:" + undoID }

func BuildUndoDecidedOutboxRow(d store.DecidedUndo) (outbox.Row, []byte, error) {
	u, o := d.Undo, d.Order
	decidedAt := timestamppb.New(u.DecidedAt.UTC())
	event := &orderv1.UndoDecided{
		UndoId:                u.ID,
		OrderId:               o.ID,
		BuyerId:               o.BuyerID,
		SellerId:              o.SellerID,
		Seq:                   u.Seq,
		Kind:                  u.Kind,
		ReturnId:              u.ReturnID,
		Actor:                 u.Actor,
		Channel:               u.Channel,
		ReturnReason:          d.ReturnReason,
		BeforeValue:           u.Before,
		Value:                 u.Value,
		GoodsValue:            u.Goods,
		ShippingValue:         u.Shipping,
		Money:                 u.Money,
		Xu:                    u.Xu,
		PlatformVoucher:       u.Voucher,
		PlatformVoucherGoods:  u.VoucherGoods,
		Currency:              o.Currency,
		DecidedAt:             decidedAt,
		OrderValue:            o.Value(),
		GoodsPaid:             o.GoodsPaid,
		GoodsUndone:           d.GoodsUndone,
		ShippingUndone:        d.ShippingUndone,
		PlatformVoucherUndone: d.VoucherUndone,
		AllGoodsUndone:        u.AllGoodsUndone,
		AskedValue:            d.AskedValue,
		BorneBy:               u.BorneBy,
		OrderItems:            lineItemFacts(o.Items, o.SellerID, o.Currency),
		Stage:                 store.StageOfUndo(u),
		PaymentMethod:         paymentv1.PaymentMethod(o.PaymentMethod),
		ActorIsBuyer:          d.By.IsBuyer(o),
		ActorIsSeller:         d.By.IsSeller(o),
		BuyerErased:           o.BuyerErased,
		SellerErased:          o.SellerErased,
		ClosesGoods:           d.ClosesGoods,
		ReturnKind:            d.ReturnKind,
		Lines:                 undoLineFacts(o.Items, u.Lines),
	}
	event.DeadlineAt = timestampOf(store.StageDeadline(event.Stage, nil, &u, o))
	if u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL {
		event.CancelReason = orderv1.CancelReason(o.CancelReason)
	}
	if o.PaidAt != nil {
		event.SalePaidAt = timestamppb.New(o.PaidAt.UTC())
	} else if o.Status == store.OrderStatusCompleted && o.CompletedAt != nil {
		event.CashSaleAt = timestamppb.New(o.CompletedAt.UTC())
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return outbox.Row{}, nil, fmt.Errorf("marshal UndoDecided: %w", err)
	}
	eventID := UndoDecidedEventID(u.ID)
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       UndoDecidedEventType,
		OccurredAt: decidedAt,
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, nil, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   o.ID,
		EventType:     UndoDecidedEventType,
		Payload:       value,
	}, payload, nil
}

func undoLineFacts(items []store.OrderItem, lines []store.UndoLine) []*orderv1.UndoLineFact {
	var facts []*orderv1.UndoLineFact
	for _, line := range lines {
		item := itemOf(items, line.ItemID)
		facts = append(facts, &orderv1.UndoLineFact{
			OrderItemId: line.ItemID, ListingId: item.ListingID, VariantId: item.VariantID, Quantity: line.Quantity,
			GoodsValue: line.GoodsValue, CountsAsUndone: line.CountsAsUndone,
		})
	}
	return facts
}
