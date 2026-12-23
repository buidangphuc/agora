package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"
)

const (
	promotionErrorDomain       = "promotion.platform"
	reasonPromotionUnavailable = "PROMOTION_UNAVAILABLE"
)

func promotionErr(err error) error {
	ce := toConnectErr(err)
	var c *connect.Error
	if errors.As(ce, &c) && c.Code() == connect.CodeUnavailable && len(c.Details()) == 0 {
		addErrorInfo(c, promotionErrorDomain, reasonPromotionUnavailable)
	}
	return ce
}

// CommitReservation and ReleaseReservation are intentionally NOT forwarded: they
// are saga RPCs called by the order service over gRPC with a service principal, never by
// a browser. The embedded UnimplementedVoucherServiceHandler answers
// `unimplemented` (HTTP 501) for every caller. ValidateAndReserve stays routed
// because the checkout preview uses it.

func requireAuthenticated(ctx context.Context) error {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	return nil
}
