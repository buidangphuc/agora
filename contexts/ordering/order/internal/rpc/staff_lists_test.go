package rpc_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestTheOrderListHoldsNoContactData(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	if _, err := orders.CreateOrder(t.Context(), store.Order{
		ID: "ord_1", BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 3000,
		ShippingAddress: store.Address{RecipientName: "Nguyen Thi Contact", Phone: "0900000123", Street: "12 Hidden Street", ProvinceName: "Secret Province", WardName: "Secret Ward"},
		Items:           []store.OrderItem{{ListingID: "l1", Title: "Secret Product", VariantName: "Secret Variant", Quantity: 3, UnitPrice: 1000}},
	}); err != nil {
		t.Fatal(err)
	}
	h := newHandler(t, newSvc(t, orders, nil, nil, nil, nil, nil, nil), nil, nil)
	resp, err := h.ListOrdersForStaff(scopedUser("member_1", staffperm.OrderView), &orderv1.ListOrdersForStaffRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetOrders()) != 1 || resp.GetOrders()[0].GetItemCount() != 3 || resp.GetPage().GetTotal() != -1 {
		t.Fatalf("resp = %v", resp)
	}
	b, err := protojson.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"Contact", "0900000123", "Hidden", "Secret"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("answer holds %q: %s", secret, b)
		}
	}
}

func TestTheStaffListsRefuseBadFilters(t *testing.T) {
	h := newHandler(t, newSvc(t, fake.NewInMemoryOrderRepository(), nil, nil, nil, nil, nil, nil), nil, nil)
	member := scopedUser("member_1", staffperm.OrderView, staffperm.ReturnView)
	now := time.Now()
	orderReqs := map[string]*orderv1.ListOrdersForStaffRequest{
		"cursor":             {Page: &commonv1.PageRequest{Cursor: "not-a-cursor"}},
		"unspecified status": {Statuses: []orderv1.OrderStatus{orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED}},
		"unknown status":     {Statuses: []orderv1.OrderStatus{99}},
		"reversed period":    {CreatedFrom: timestamppb.New(now), CreatedTo: timestamppb.New(now.Add(-time.Hour))},
	}
	for name, req := range orderReqs {
		t.Run("orders/"+name, func(t *testing.T) {
			_, err := h.ListOrdersForStaff(member, req)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
	returnReqs := map[string]*orderv1.ListReturnsForStaffRequest{
		"cursor":             {Page: &commonv1.PageRequest{Cursor: "not-a-cursor"}},
		"unspecified status": {Statuses: []orderv1.ReturnStatus{orderv1.ReturnStatus_RETURN_STATUS_UNSPECIFIED}},
		"unknown status":     {Statuses: []orderv1.ReturnStatus{99}},
	}
	for name, req := range returnReqs {
		t.Run("returns/"+name, func(t *testing.T) {
			_, err := h.ListReturnsForStaff(member, req)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
	t.Run("queue with order.view alone", func(t *testing.T) {
		_, err := h.ListReturnsForStaff(scopedUser("member_1", staffperm.OrderView), &orderv1.ListReturnsForStaffRequest{})
		wantCode(t, err, codes.PermissionDenied)
	})
}

type countingOrders struct {
	*store.PostgresOrderRepository
	calls *atomic.Int64
}

func (c *countingOrders) GetOrder(ctx context.Context, id string) (store.Order, error) {
	c.calls.Add(1)
	return c.PostgresOrderRepository.GetOrder(ctx, id)
}

func (c *countingOrders) ReadUndoInputs(ctx context.Context, ids []string) (map[string]store.UndoInput, error) {
	c.calls.Add(1)
	return c.PostgresOrderRepository.ReadUndoInputs(ctx, ids)
}

type countingReturns struct {
	*store.PostgresReturnRepository
	calls *atomic.Int64
}

func (c *countingReturns) GetReturn(ctx context.Context, id string) (store.OrderReturn, error) {
	c.calls.Add(1)
	return c.PostgresReturnRepository.GetReturn(ctx, id)
}

func (c *countingReturns) ListReturnsByOrder(ctx context.Context, id string) ([]store.OrderReturn, error) {
	c.calls.Add(1)
	return c.PostgresReturnRepository.ListReturnsByOrder(ctx, id)
}

func (c *countingReturns) ListStaffReturns(ctx context.Context, f store.StaffReturnsFilter) ([]store.OrderReturn, *store.StaffCursor, error) {
	c.calls.Add(1)
	return c.PostgresReturnRepository.ListStaffReturns(ctx, f)
}

func TestAQueueRowEqualsTheReturnOfTheOrder(t *testing.T) {
	r := newUndoViewRig(t)
	member := scopedUser("member_1", staffperm.ReturnView)
	for paid, channel := range map[bool]orderv1.UndoChannel{
		true:  orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		false: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH,
	} {
		o := r.delivered(t, paid)
		r.claim(t, o.ID, 82396)
		r.decide(rmaSeller(), t, r.claim(t, o.ID, 5000), reject)
		r.decided(t, o.ID, 7000)
		queue, err := r.h.ListReturnsForStaff(member, &orderv1.ListReturnsForStaffRequest{OrderId: o.ID})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]*orderv1.OrderUndo{}
		for _, u := range r.list(member, t, o.ID).GetUndos() {
			want[u.GetReturnId()] = u
		}
		if len(queue.GetReturns()) != 3 || len(want) != 3 || queue.GetPage().GetTotal() != -1 {
			t.Fatalf("paid %v: queue = %v", paid, queue)
		}
		for _, row := range queue.GetReturns() {
			got := row.GetUndo()
			if !proto.Equal(got, want[got.GetReturnId()]) || got.GetChannel() != channel {
				t.Fatalf("paid %v: row = %v, want %v on %v", paid, got, want[got.GetReturnId()], channel)
			}
		}
	}
}

func TestAPageOfReturnsNeedsAFixedNumberOfReads(t *testing.T) {
	r := newUndoViewRig(t)
	for i := range 20 {
		r.claim(t, r.delivered(t, i%2 == 0).ID, 5000)
	}
	calls := &atomic.Int64{}
	h := newHandler(t, newSvc(t, &countingOrders{r.orders, calls}, nil, &countingReturns{r.returns, calls}, nil, nil, nil, nil), nil, nil)
	reads := func(size int32) int64 {
		calls.Store(0)
		resp, err := h.ListReturnsForStaff(scopedUser("member_1", staffperm.ReturnView),
			&orderv1.ListReturnsForStaffRequest{Page: &commonv1.PageRequest{PageSize: size}})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.GetReturns()) != int(size) {
			t.Fatalf("returns = %d, want %d", len(resp.GetReturns()), size)
		}
		return calls.Load()
	}
	if one, many := reads(1), reads(20); one != many || one == 0 {
		t.Fatalf("reads = %d for 1 and %d for 20", one, many)
	}
}
