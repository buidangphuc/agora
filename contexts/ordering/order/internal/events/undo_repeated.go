package events

import (
	"fmt"
	"strconv"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func UndoMoneyRepeatedEventID(undoID string, ask int32) string {
	return "undo-money-repeated:" + undoID + ":" + strconv.Itoa(int(ask))
}

func BuildUndoMoneyRepeatedOutboxRow(q store.UndoQuestion) (outbox.Row, error) {
	var undo orderv1.UndoDecided
	if err := proto.Unmarshal(q.Body, &undo); err != nil {
		return outbox.Row{}, fmt.Errorf("unmarshal the UndoDecided of undo %q: %w", q.UndoID, err)
	}
	return orderRow(UndoMoneyRepeatedEventID(q.UndoID, q.Ask), UndoMoneyRepeatedEventType, q.OrderID, timestamppb.New(q.AskedAt.UTC()),
		&orderv1.UndoMoneyRepeated{Undo: &undo, Ask: q.Ask, MoneyState: q.MoneyState, CashRuled: q.CashRuled})
}
