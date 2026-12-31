package events

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func UndoProgressedEventID(undoID string, state orderv1.UndoMoneyState) string {
	return "undo-progressed:" + undoID + ":" + enumtext.Of(state)
}

func BuildUndoProgressedOutboxRow(u store.Undo, ret store.OrderReturn, previous orderv1.UndoMoneyState) (outbox.Row, error) {
	changedAt := timestamppb.New(u.MoneyStateAt.UTC())
	return orderRow(UndoProgressedEventID(u.ID, u.MoneyState), UndoProgressedEventType, ret.OrderID, changedAt, &orderv1.UndoProgressed{
		UndoId:             u.ID,
		OrderId:            ret.OrderID,
		BuyerId:            ret.BuyerID,
		SellerId:           ret.SellerID,
		ReturnId:           ret.ID,
		MoneyState:         u.MoneyState,
		PreviousMoneyState: previous,
		Money:              u.Money,
		Xu:                 u.Xu,
		ChangedAt:          changedAt,
	})
}
