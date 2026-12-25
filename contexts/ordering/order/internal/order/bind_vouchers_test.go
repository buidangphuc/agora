package order_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type bindAnswers struct {
	*fulPromo
	platformOnly bool
	refuse       bool
	err          error
}

func (p bindAnswers) BindReservation(ctx context.Context, in *promotionv1.BindReservationRequest, o ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	resp, err := p.fulPromo.BindReservation(ctx, in, o...)
	if p.platformOnly && !strings.HasPrefix(in.GetReservationId(), "platform:") {
		return resp, err
	}
	if p.err != nil {
		return nil, p.err
	}
	return &promotionv1.BindReservationResponse{Bound: !p.refuse}, nil
}

func TestUnboundVoucherHoldPlacesNothing(t *testing.T) {
	for _, tc := range []struct {
		name         string
		platformOnly bool
		refuse       bool
		code         codes.Code
		want, not    error
	}{
		{name: "not bound", refuse: true, want: order.ErrVoucherRejected, not: order.ErrPromotionUnavailable},
		{name: "platform hold not bound", platformOnly: true, refuse: true, want: order.ErrVoucherRejected, not: order.ErrPromotionUnavailable},
		{name: "unknown hold", code: codes.NotFound, want: order.ErrVoucherRejected, not: order.ErrPromotionUnavailable},
		{name: "platform hold refused", platformOnly: true, code: codes.FailedPrecondition, want: order.ErrVoucherRejected, not: order.ErrPromotionUnavailable},
		{name: "unavailable", code: codes.Unavailable, want: order.ErrPromotionUnavailable, not: order.ErrVoucherRejected},
		{name: "deadline", code: codes.DeadlineExceeded, want: order.ErrPromotionUnavailable, not: order.ErrVoucherRejected},
		{name: "internal", code: codes.Internal, want: order.ErrPromotionUnavailable, not: order.ErrVoucherRejected},
		{name: "permission denied", code: codes.PermissionDenied, want: order.ErrPromotionUnavailable, not: order.ErrVoucherRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newFulRig(t, nil, "")
			promo := bindAnswers{fulPromo: r.promo, platformOnly: tc.platformOnly, refuse: tc.refuse}
			if tc.code != codes.OK {
				promo.err = status.Error(tc.code, "bind")
			}
			r.svc = newSvc(t, r.orders, r.cart, nil, nil, r.domain, nil, nil,
				order.WithSagaRepository(r.sagas), order.WithOrderPlacer(r.placer), order.WithPromotionClient(promo),
				order.WithReleaseRetry(time.Second, 2, time.Millisecond))

			_, err := r.checkout(shopAndPlatform())

			if !errors.Is(err, tc.want) || errors.Is(err, tc.not) {
				t.Fatalf("err = %v, want %v and not %v", err, tc.want, tc.not)
			}
			r.assertUntouched(t)
			if r.placer.calls != 0 {
				t.Errorf("PlaceOrders calls = %d, want 0", r.placer.calls)
			}
			if held := r.promo.heldIDs(); len(held) != 0 || len(r.promo.releases()) != 2 {
				t.Errorf("held %v after releases %v, want both holds released", held, r.promo.releases())
			}
		})
	}
}
