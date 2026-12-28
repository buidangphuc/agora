package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestUpdateReturnStatusIsRefusedToEveryoneButTheSellerOfTheReturn(t *testing.T) {
	ctx := context.Background()
	pg := newPGOutbox(ctx, t)
	audit := &fakeAudit{}
	orders := pg.orders()
	returns := pg.returns(store.WithReturnOutbox(BuildReturnRefundedOutboxRow))
	env := rmaEnv{
		h:      newHandler(t, newSvc(t, orders, nil, returns, nil, nil, nil, nil), nil, nil, withAudit(audit)),
		orders: orders, outbox: pg,
	}
	otherOrder, err := orders.CreateOrder(ctx, store.Order{BuyerID: "buyer_2", SellerID: "seller_2", TotalAmount: 500000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: otherOrder.ID, BuyerID: "buyer_2", SellerID: "seller_2", Reason: "broken", RefundAmount: 1}); err != nil {
		t.Fatal(err)
	}

	sources := map[string]store.ReturnStatus{}
	for _, paidOnline := range []bool{true, false} {
		o := env.order(ctx, t, paidOnline)
		pending := env.createReturn(ctx, t, o.ID, 100000)
		approved := env.createReturn(ctx, t, o.ID, 100000)
		if _, err := returns.TransitionReturn(ctx, approved, store.ReturnStatusPending, store.ReturnStatusApproved); err != nil {
			t.Fatal(err)
		}
		sources[pending], sources[approved] = store.ReturnStatusPending, store.ReturnStatusApproved
	}
	rowsBefore := len(pg.EnqueuedRows(ctx))

	callers := map[string]context.Context{
		"another seller":       scopedUser("seller_2", "order.read", "order.write"),
		"an unrelated buyer":   scopedUser("buyer_2", "order.read", "order.write"),
		"the buyer":            scopedUser("buyer_1", "order.read", "order.write"),
		"a bare admin marker":  scopedUser("ops", "admin"),
		"the old admin scopes": scopedUser("ops", "admin", "order.admin"),
		"a member with view":   scopedUser("ops", staffperm.ReturnView, staffperm.OrderEdit),
	}
	targets := []orderv1.ReturnStatus{
		orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.ReturnStatus_RETURN_STATUS_REJECTED,
		orderv1.ReturnStatus_RETURN_STATUS_REFUNDED, orderv1.ReturnStatus_RETURN_STATUS_SETTLED_OUTSIDE,
	}
	for who, caller := range callers {
		for _, to := range targets {
			t.Run(who+" "+to.String(), func(t *testing.T) {
				for id, from := range sources {
					resp, err := env.h.UpdateReturnStatus(caller, &orderv1.UpdateReturnStatusRequest{Id: id, Status: to})
					wantCode(t, err, codes.PermissionDenied)
					if resp != nil {
						t.Fatalf("a refused update answered with %v", resp)
					}
					got, err := returns.GetReturn(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					if got.Status != from {
						t.Fatalf("status = %v, want %v unchanged", got.Status, from)
					}
				}
				if n := len(pg.EnqueuedRows(ctx)); n != rowsBefore {
					t.Fatalf("outbox rows = %d, want %d", n, rowsBefore)
				}
				if audit.n() != 0 {
					t.Fatalf("audit calls = %d, want 0", audit.n())
				}
			})
		}
	}
}
