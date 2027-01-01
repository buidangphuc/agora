package upstream

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const disputeHoldScope = "order.dispute_hold"

var (
	ErrDisputeOpen       = errors.New("an open dispute already exists for this return")
	ErrDisputeNotAllowed = errors.New("return cannot be escalated")
	ErrHoldUnavailable   = errors.New("return verification unavailable")
)

func (c *OrderClient) OpenDisputeHold(ctx context.Context, returnID, orderID, disputeID, buyerID string) (string, int64, bool, error) {
	resp, err := c.svc.OpenDisputeHold(
		sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, disputeHoldScope),
		&orderv1.OpenDisputeHoldRequest{ReturnId: returnID, OrderId: orderID, DisputeId: disputeID, BuyerId: buyerID},
	)
	switch status.Code(err) {
	case codes.OK:
		if resp.GetSellerId() != "" && resp.GetAwardLimit() > 0 {
			return resp.GetSellerId(), resp.GetAwardLimit(), resp.GetAwardFixed(), nil
		}
	case codes.NotFound:
		return "", 0, false, ErrReturnNotFound
	case codes.AlreadyExists:
		return "", 0, false, ErrDisputeOpen
	case codes.FailedPrecondition:
		return "", 0, false, ErrDisputeNotAllowed
	}
	slog.ErrorContext(ctx, "open dispute hold: the order service gave no usable answer",
		"return_id", returnID, "grpc_code", status.Code(err).String())
	return "", 0, false, ErrHoldUnavailable
}
