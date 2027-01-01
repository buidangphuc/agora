package rpc

import (
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
)

var notHandedOverRefusal = refusal(order.ErrNotHandedOver, codes.FailedPrecondition, "", "ORDER_NOT_HANDED_OVER")
