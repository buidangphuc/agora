package store_test

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func refundReturn(ctx context.Context, returns store.ReturnRepository, id string) (store.OrderReturn, error) {
	return returns.RefundReturn(ctx, id, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
}

func settleCash(ctx context.Context, returns store.ReturnRepository, id string) (store.OrderReturn, error) {
	if _, err := refundReturn(ctx, returns, id); err != nil {
		return store.OrderReturn{}, err
	}
	return returns.ReportCashPaid(ctx, id, store.By{})
}
