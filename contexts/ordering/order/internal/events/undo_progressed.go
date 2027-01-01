package events

import (
	"strconv"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func UndoProgressedEventID(undoID string, version int32) string {
	return "undo-progressed:" + undoID + ":" + strconv.Itoa(int(version))
}

func BuildUndoProgressedOutboxRow(c store.StageChange) (outbox.Row, error) {
	u, o := c.Undo, c.Order
	changedAt := timestamppb.New(c.At.UTC())
	stage := store.StageOfUndo(u)
	return orderRow(UndoProgressedEventID(u.ID, u.Version), UndoProgressedEventType, u.OrderID, changedAt, &orderv1.UndoProgressed{
		UndoId:             u.ID,
		OrderId:            u.OrderID,
		BuyerId:            o.BuyerID,
		SellerId:           o.SellerID,
		ReturnId:           u.ReturnID,
		MoneyState:         u.MoneyState,
		PreviousMoneyState: c.PreviousMoneyState,
		Money:              u.MoneyBack(),
		Xu:                 u.Xu,
		ChangedAt:          changedAt,
		Version:            u.Version,
		Stage:              stage,
		PreviousStage:      c.Previous,
		DeadlineAt:         timestampOf(store.StageDeadline(stage, nil, &u, o)),
		Actor:              c.By.Role,
		PaymentMethod:      paymentv1.PaymentMethod(o.PaymentMethod),
		ActorIsBuyer:       c.By.IsBuyer(o),
		ActorIsSeller:      c.By.IsSeller(o),
		Channel:            u.Channel,
		BuyerErased:        o.BuyerErased,
		SellerErased:       o.SellerErased,
	})
}
