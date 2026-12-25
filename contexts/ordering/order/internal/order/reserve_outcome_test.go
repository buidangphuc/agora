package order_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type lostReserveReply struct {
	*upstreamtest.Domain
	err error
}

func (d lostReserveReply) ReserveStock(ctx context.Context, in *listingv1.ReserveStockRequest, o ...grpc.CallOption) (*listingv1.ReserveStockResponse, error) {
	resp, err := d.Domain.ReserveStock(ctx, in, o...)
	if d.err != nil {
		return nil, d.err
	}
	return resp, err
}

func checkoutWithFailedReserve(t *testing.T, domain *upstreamtest.Domain, reply error) store.Reservation {
	t.Helper()
	ctx := context.Background()
	carts := fake.NewInMemoryCartRepository()
	if _, err := carts.AddItem(ctx, store.CartItem{UserID: "buyer_1", ListingID: "lst_1", Quantity: 2, UnitPrice: 1000, SellerID: "s1"}); err != nil {
		t.Fatal(err)
	}
	sagas := &recordingSagaRepo{SagaRepository: fake.NewInMemorySagaRepository()}
	svc := newSvc(t, fake.NewInMemoryOrderRepository(), carts, nil, nil, lostReserveReply{domain, reply}, nil, nil,
		order.WithSagaRepository(sagas), order.WithReleaseRetry(time.Second, 1, time.Millisecond))

	placed, err := svc.CreateOrdersFromCart(ctx, "buyer_1", addr(), nil, 1, "")

	if len(placed) != 0 || !errors.Is(err, order.ErrInsufficientStock) {
		t.Fatalf("checkout = %+v, %v; want ErrInsufficientStock", placed, err)
	}
	all, err := sagas.ListReservationsBySaga(ctx, sagas.lastSagaID())
	if err != nil || len(all) != 1 {
		t.Fatalf("reservations = %+v, %v; want one", all, err)
	}
	return all[0]
}

func TestUnansweredReserveIsReleasedByItsID(t *testing.T) {
	for name, reply := range map[string]error{
		"deadline exceeded": status.Error(codes.DeadlineExceeded, "timeout"),
		"canceled":          status.Error(codes.Canceled, "canceled"),
		"unknown":           status.Error(codes.Unknown, "stream closed"),
		"unavailable":       status.Error(codes.Unavailable, "connection lost"),
		"no status":         errors.New("broken pipe"),
	} {
		t.Run(name, func(t *testing.T) {
			domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 10})

			res := checkoutWithFailedReserve(t, domain, reply)

			if res.Status != store.ReservationStatusReleased || domain.State(res.ID) != upstreamtest.StateReleased {
				t.Errorf("reservation = %d, listing state %q; want released in both", res.Status, domain.State(res.ID))
			}
			if domain.Calls.Release != 1 || domain.Stock("lst_1") != 10 {
				t.Errorf("release calls %d, stock %d; want 1 and 10", domain.Calls.Release, domain.Stock("lst_1"))
			}
		})
	}
}

func TestRefusedReserveIsFailedAndNeverReleased(t *testing.T) {
	for _, code := range []codes.Code{codes.ResourceExhausted, codes.InvalidArgument, codes.NotFound, codes.Internal} {
		t.Run(code.String(), func(t *testing.T) {
			domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 10})
			refused := status.Error(code, "refused")
			domain.ReserveErr = func(*listingv1.ReserveStockRequest) error { return refused }

			res := checkoutWithFailedReserve(t, domain, nil)

			if res.Status != store.ReservationStatusFailed || domain.Calls.Release != 0 {
				t.Errorf("reservation = %d after %d release calls, want FAILED and none", res.Status, domain.Calls.Release)
			}
		})
	}
}

func TestDeclinedReserveIsFailedAndNeverReleased(t *testing.T) {
	domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 1})

	res := checkoutWithFailedReserve(t, domain, nil)

	if res.Status != store.ReservationStatusFailed || domain.Calls.Release != 0 {
		t.Errorf("reservation = %d after %d release calls, want FAILED and none", res.Status, domain.Calls.Release)
	}
}
