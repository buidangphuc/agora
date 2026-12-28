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

type queueRig struct {
	orders  *countingOrders
	returns *countingReturns
}

type countingOrders struct {
	*fake.InMemoryOrderRepository
	calls *atomic.Int64
}

func (c *countingOrders) GetOrder(ctx context.Context, id string) (store.Order, error) {
	c.calls.Add(1)
	return c.InMemoryOrderRepository.GetOrder(ctx, id)
}

func (c *countingOrders) ListOrdersByIDs(ctx context.Context, ids []string) ([]store.Order, error) {
	c.calls.Add(1)
	return c.InMemoryOrderRepository.ListOrdersByIDs(ctx, ids)
}

type countingReturns struct {
	*fake.InMemoryReturnRepository
	calls *atomic.Int64
}

func (c *countingReturns) GetReturn(ctx context.Context, id string) (store.OrderReturn, error) {
	c.calls.Add(1)
	return c.InMemoryReturnRepository.GetReturn(ctx, id)
}

func (c *countingReturns) ListReturnsByOrder(ctx context.Context, id string) ([]store.OrderReturn, error) {
	c.calls.Add(1)
	return c.InMemoryReturnRepository.ListReturnsByOrder(ctx, id)
}

func (c *countingReturns) ListStaffReturns(ctx context.Context, f store.StaffReturnsFilter) ([]store.OrderReturn, *store.StaffCursor, error) {
	c.calls.Add(1)
	return c.InMemoryReturnRepository.ListStaffReturns(ctx, f)
}

func (c *countingReturns) ListReturnsByOrders(ctx context.Context, ids []string) ([]store.OrderReturn, error) {
	c.calls.Add(1)
	return c.InMemoryReturnRepository.ListReturnsByOrders(ctx, ids)
}

func newQueueRig(t *testing.T) queueRig {
	t.Helper()
	orders := fake.NewInMemoryOrderRepository()
	returns := fake.NewInMemoryReturnRepository()
	returns.SetOrderSource(orders)
	calls := &atomic.Int64{}
	return queueRig{&countingOrders{orders, calls}, &countingReturns{returns, calls}}
}

func (r queueRig) add(t *testing.T, orderID string, paid bool, sts ...store.ReturnStatus) {
	t.Helper()
	o := store.Order{ID: orderID, BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, TotalAmount: 900000, XuAmount: 90000, PlatformDiscountAmount: 30000}
	if paid {
		at := time.Now()
		o.PaidAt = &at
	}
	if _, err := r.orders.CreateOrder(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	for i, st := range sts {
		ret := store.OrderReturn{ID: orderID + "_ret_" + string(rune('a'+i)), OrderID: orderID, BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 100000, Status: st}
		if _, err := r.returns.CreateReturn(t.Context(), ret); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAQueueRowEqualsTheReturnOfTheOrder(t *testing.T) {
	r := newQueueRig(t)
	r.add(t, "ord_cash", false, store.ReturnStatusPending, store.ReturnStatusRejected)
	r.add(t, "ord_paid", true, store.ReturnStatusPending)
	h := newHandler(t, newSvc(t, r.orders, nil, r.returns, nil, nil, nil, nil), nil, nil)
	member := scopedUser("member_1", staffperm.ReturnView)
	for orderID, paid := range map[string]bool{"ord_cash": false, "ord_paid": true} {
		of, err := h.ListOrderReturns(member, &orderv1.ListOrderReturnsRequest{OrderId: orderID})
		if err != nil {
			t.Fatal(err)
		}
		queue, err := h.ListReturnsForStaff(member, &orderv1.ListReturnsForStaffRequest{OrderId: orderID})
		if err != nil {
			t.Fatal(err)
		}
		if len(queue.GetReturns()) != len(of.GetReturns()) || queue.GetPage().GetTotal() != -1 {
			t.Fatalf("%s: queue = %v", orderID, queue)
		}
		want := map[string]*orderv1.OrderReturn{}
		for _, w := range of.GetReturns() {
			want[w.GetId()] = w
		}
		for _, row := range queue.GetReturns() {
			got := row.GetReturnRequest()
			if !proto.Equal(got, want[got.GetId()]) || row.GetPaidOnline() != paid {
				t.Fatalf("%s: row = %v, want %v paid %v", orderID, row, want[got.GetId()], paid)
			}
		}
	}
}

func TestAPageOfReturnsNeedsAFixedNumberOfReads(t *testing.T) {
	r := newQueueRig(t)
	for i := range 25 {
		r.add(t, "ord_"+string(rune('a'+i)), i%2 == 0, store.ReturnStatusPending)
	}
	h := newHandler(t, newSvc(t, r.orders, nil, r.returns, nil, nil, nil, nil), nil, nil)
	reads := func(size int32) int64 {
		r.orders.calls.Store(0)
		resp, err := h.ListReturnsForStaff(scopedUser("member_1", staffperm.ReturnView),
			&orderv1.ListReturnsForStaffRequest{Page: &commonv1.PageRequest{PageSize: size}})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.GetReturns()) != int(size) {
			t.Fatalf("returns = %d, want %d", len(resp.GetReturns()), size)
		}
		return r.orders.calls.Load()
	}
	if one, many := reads(1), reads(20); one != many || one == 0 {
		t.Fatalf("reads = %d for 1 and %d for 20", one, many)
	}
}
