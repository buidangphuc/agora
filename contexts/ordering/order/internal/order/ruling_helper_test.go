package order_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type returnReader interface {
	GetReturn(ctx context.Context, id string) (store.OrderReturn, error)
}

func buyerWins(returns returnReader, returnID string) store.Ruling {
	var orderID string
	if ret, err := returns.GetReturn(context.Background(), returnID); err == nil {
		orderID = ret.OrderID
	}
	return store.Ruling{
		DisputeNews: store.DisputeNews{DisputeID: uuid.NewString(), OrderID: orderID, ReturnID: returnID},
		End:         store.HoldRuledForBuyer,
		Whole:       true,
	}
}
