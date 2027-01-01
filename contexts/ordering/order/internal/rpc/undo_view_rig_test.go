package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func now() time.Time { return time.Now() }

func codeOf(err error) codes.Code { return status.Code(err) }

type undoViewRig struct {
	h       *rpc.OrderHandler
	audit   *fakeAudit
	outbox  *pgOutbox
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
}

func newUndoViewRig(t *testing.T) *undoViewRig {
	t.Helper()
	r := &undoViewRig{audit: &fakeAudit{}, outbox: newPGOutbox(t.Context(), t)}
	r.orders = r.outbox.orders(store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	r.returns = r.outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnAutoApproveAfter(time.Hour), store.WithReturnAutoRefundAfter(time.Hour))
	r.h = newHandler(t, newSvc(t, r.orders, nil, r.returns, nil, nil, nil), nil, nil, withAudit(r.audit))
	return r
}

func (r *undoViewRig) placed(t *testing.T, paid bool) store.Order {
	t.Helper()
	o, err := r.orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 392000, XuAmount: 37000, ShippingFee: 32000,
		DiscountAmount: 50000, PlatformDiscountAmount: 50000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 447000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid {
		if o, err = r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
	}
	return r.get(t, o.ID)
}

func (r *undoViewRig) get(t *testing.T, id string) store.Order {
	t.Helper()
	o, err := r.orders.GetOrder(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (r *undoViewRig) delivered(t *testing.T, paid bool) store.Order {
	t.Helper()
	o := r.placed(t, paid)
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusShipped,
		[]store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, r.orders, o.ID)
	return r.get(t, o.ID)
}

func (r *undoViewRig) claim(t *testing.T, orderID string, amount int64) string {
	t.Helper()
	req := claimAmount(orderID, "broken", amount)
	if amount == 0 {
		in, err := r.orders.ReadUndoInput(t.Context(), orderID)
		if err != nil {
			t.Fatal(err)
		}
		req = claimAll(orderID, "broken", in.Order.Items)
	}
	resp, err := r.h.CreateReturnRequest(buyerCtxForRMA(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetReturnRequest().GetId()
}

func (r *undoViewRig) decide(ctx context.Context, t *testing.T, returnID string, d orderv1.ReturnDecision) {
	t.Helper()
	req := &orderv1.DecideReturnRequest{ReturnId: returnID, Decision: d}
	if d == reject {
		req.RejectReason = orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED
	}
	if _, err := r.h.DecideReturn(ctx, req); err != nil {
		t.Fatal(err)
	}
}

func (r *undoViewRig) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := r.outbox.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (r *undoViewRig) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := r.outbox.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}
