package rpc_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var orderPermissions = []string{
	staffperm.OrderView, staffperm.OrderEdit, staffperm.OrderForceCancel,
	staffperm.ReturnView, staffperm.ReturnDecide,
	staffperm.CodFlagView, staffperm.CodFlagDecide,
	staffperm.PaymentRefund, staffperm.RefundView, staffperm.DisputeView, staffperm.DisputeDecide,
}

var rigSeq atomic.Int64

type staffRig struct {
	h       *rpc.OrderHandler
	audit   *fakeAudit
	orders  *fake.InMemoryOrderRepository
	returns *fake.InMemoryReturnRepository
	flags   *store.PostgresCodFlagRepository
	flagID  string
}

func newStaffRig(t *testing.T, outbox *pgOutbox) staffRig {
	t.Helper()
	orders := fake.NewInMemoryOrderRepository()
	returns := fake.NewInMemoryReturnRepository()
	returns.SetOrderSource(orders)
	paid := time.Now().Add(-time.Hour)
	for id, st := range map[string]store.OrderStatus{
		"ord_paid": store.OrderStatusPaid, "ord_done": store.OrderStatusShipped, "ord_open": store.OrderStatusPending,
	} {
		if _, err := orders.CreateOrder(t.Context(), sendable(store.Order{
			Items: oneLine(500000),
			ID:    id, BuyerID: "buyer_1", SellerID: "seller_1", Status: st, TotalAmount: 500000, PaidAt: &paid,
		})); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := returns.CreateReturn(t.Context(), store.OrderReturn{
		ID: "ret_1", OrderID: "ord_done", BuyerID: "buyer_1", SellerID: "seller_1",
		Reason: "r", RefundAmount: 1000, Status: store.ReturnStatusPending,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := orders.CreateOrder(t.Context(), store.Order{
		Items: oneLine(500000),
		ID:    "ord_cash", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, TotalAmount: 500000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := returns.CreateReturn(t.Context(), store.OrderReturn{
		ID: "ret_cash", OrderID: "ord_cash", BuyerID: "buyer_1", SellerID: "seller_1",
		Reason: "r", RefundAmount: 1000, Status: store.ReturnStatusApproved,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := returns.RefundReturn(t.Context(), "ret_cash", store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	flags := store.NewPostgresCodFlagRepository(outbox.pool)
	flagID := fmt.Sprintf("flag_%d", rigSeq.Add(1))
	if _, err := outbox.pool.Exec(t.Context(), `INSERT INTO seller_cod_flags
		(id, seller_id, settled_count, delivered_count, window_start, created_at)
		VALUES ($1, $1, 5, 6, now(), now())`, flagID); err != nil {
		t.Fatal(err)
	}
	w := &fakeAudit{}
	svc := newSvc(t, undoReading{orders, returns}, nil, returns, nil, nil, nil, order.WithCodFlags(flags))
	return staffRig{
		h: newHandler(t, svc, nil, nil, withAudit(w)), audit: w,
		orders: orders, returns: returns, flags: flags, flagID: flagID,
	}
}

type undoReading struct {
	*fake.InMemoryOrderRepository
	returns *fake.InMemoryReturnRepository
}

func (u undoReading) ReadUndoInputs(ctx context.Context, ids []string) (map[string]store.UndoInput, error) {
	out := map[string]store.UndoInput{}
	for _, id := range ids {
		o, err := u.GetOrder(ctx, id)
		if err != nil {
			return nil, err
		}
		claims, err := u.returns.ListReturnsByOrder(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = store.UndoInput{Order: o, Claims: claims}
	}
	return out, nil
}

func (u undoReading) CountUndoWork(context.Context, []orderv1.UndoQueue) ([]store.WorkCount, error) {
	return nil, nil
}

func (u undoReading) ListUndoWork(context.Context, orderv1.UndoQueue, *store.StaffCursor, int, time.Time) ([]store.WorkRow, error) {
	return nil, nil
}

type staffCall struct {
	name, permission string
	call             func(context.Context, staffRig) error
}

var staffCalls = []staffCall{
	{"GetOrder", staffperm.OrderView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.GetOrder(ctx, &orderv1.GetOrderRequest{Id: "ord_paid"})
		return err
	}},
	{"GetSagaState", staffperm.OrderView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.GetSagaState(ctx, &orderv1.GetSagaStateRequest{OrderId: "ord_paid"})
		return err
	}},
	{"UpdateOrderStatus", staffperm.OrderEdit, func(ctx context.Context, r staffRig) error {
		_, err := r.h.UpdateOrderStatus(ctx, ship("ord_paid"))
		return err
	}},
	{"ForceFailSaga", staffperm.OrderForceCancel, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ForceFailSaga(ctx, &orderv1.ForceFailSagaRequest{OrderId: "ord_open"})
		return err
	}},
	{"CreateGoodwillRefund", staffperm.PaymentRefund, func(ctx context.Context, r staffRig) error {
		_, err := r.h.CreateGoodwillRefund(ctx, &orderv1.CreateGoodwillRefundRequest{ReasonCode: orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY, OrderId: "ord_done", RefundId: "a", GoodsAmount: 1000, Note: "n"})
		return err
	}},
	{"GetReturnRequest", staffperm.ReturnView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.GetReturnRequest(ctx, &orderv1.GetReturnRequestRequest{Id: "ret_1"})
		return err
	}},
	{"DecideReturn", staffperm.ReturnDecide, func(ctx context.Context, r staffRig) error {
		_, err := r.h.DecideReturn(ctx, &orderv1.DecideReturnRequest{ReturnId: "ret_1", Decision: approve})
		return err
	}},
	{"CloseCashClaim", staffperm.ReturnDecide, func(ctx context.Context, r staffRig) error {
		_, err := r.h.CloseCashClaim(ctx, &orderv1.CloseCashClaimRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: "ret_cash", Note: "n"})
		return err
	}},
	{"ListSellerCodFlags", staffperm.CodFlagView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ListSellerCodFlags(ctx, &orderv1.ListSellerCodFlagsRequest{Status: flagOpen})
		return err
	}},
	{"ResolveSellerCodFlag", staffperm.CodFlagDecide, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ResolveSellerCodFlag(ctx, &orderv1.ResolveSellerCodFlagRequest{Id: r.flagID, Outcome: flagDismissed, Note: "n"})
		return err
	}},
	{"ListOrdersForStaff", staffperm.OrderView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ListOrdersForStaff(ctx, &orderv1.ListOrdersForStaffRequest{})
		return err
	}},
	{"ListReturnsForStaff", staffperm.ReturnView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ListReturnsForStaff(ctx, &orderv1.ListReturnsForStaffRequest{})
		return err
	}},
	{"ListOrderUndos", staffperm.ReturnView, func(ctx context.Context, r staffRig) error {
		_, err := r.h.ListOrderUndos(ctx, &orderv1.ListOrderUndosRequest{OrderId: "ord_done"})
		return err
	}},
	{"CloseDisputeHold", staffperm.DisputeDecide, func(ctx context.Context, r staffRig) error {
		if _, err := r.returns.CreateReturn(ctx, store.OrderReturn{
			ID: "ret_held", OrderID: "ord_done", BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 1000,
			Status: store.ReturnStatusRejected, StatusChangedAt: time.Now(),
		}); err != nil {
			return err
		}
		if _, err := r.returns.OpenDisputeHold(context.WithoutCancel(ctx), store.HoldAsk{
			ReturnID: "ret_held", OrderID: "ord_done", DisputeID: "d_held", BuyerID: "buyer_1",
		}, time.Now().Add(-25*time.Hour)); err != nil {
			return err
		}
		_, err := r.h.CloseDisputeHold(ctx, &orderv1.CloseDisputeHoldRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: "ret_held", Note: "n"})
		return err
	}},
}

var alsoOpens = map[string][]string{"ListOrderUndos": {staffperm.RefundView, staffperm.DisputeView}}

func serviceWith(scopes ...string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{
		Id: "svc", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, Scopes: scopes,
	})
}

func TestEachPermissionOpensItsOwnCalls(t *testing.T) {
	outbox := newPGOutbox(t.Context(), t)
	type caller struct {
		ctx        context.Context
		permission string
		refusal    codes.Code
	}
	callers := map[string]caller{
		"visitor":            {context.Background(), "", codes.Unauthenticated},
		"stranger":           {scopedUser("stranger"), "", codes.PermissionDenied},
		"old admin scopes":   {scopedUser("ops", "admin", "order.admin"), "", codes.PermissionDenied},
		"service with names": {serviceWith(orderPermissions...), "", codes.PermissionDenied},
	}
	for _, p := range orderPermissions {
		callers["member with "+p] = caller{scopedUser("member_1", p), p, codes.PermissionDenied}
	}
	for name, c := range callers {
		for _, rc := range staffCalls {
			t.Run(name+"/"+rc.name, func(t *testing.T) {
				want := c.refusal
				if c.permission == rc.permission || slices.Contains(alsoOpens[rc.name], c.permission) {
					want = codes.OK
				}
				if got := status.Code(rc.call(c.ctx, newStaffRig(t, outbox))); got != want {
					t.Fatalf("code = %v, want %v", got, want)
				}
			})
		}
	}
}

func TestTheOwnersOfAnOrderNeedNoPermission(t *testing.T) {
	outbox := newPGOutbox(t.Context(), t)
	allowed := map[string][]string{
		"buyer_1":  {"GetOrder", "GetSagaState", "GetReturnRequest", "ListOrderUndos"},
		"seller_1": {"GetOrder", "UpdateOrderStatus", "GetReturnRequest", "DecideReturn", "CreateGoodwillRefund", "ListOrderUndos"},
	}
	for user, names := range allowed {
		for _, rc := range staffCalls {
			t.Run(user+"/"+rc.name, func(t *testing.T) {
				r := newStaffRig(t, outbox)
				want := codes.PermissionDenied
				if slices.Contains(names, rc.name) {
					want = codes.OK
				}
				if got := status.Code(rc.call(scopedUser(user), r)); got != want {
					t.Fatalf("code = %v, want %v", got, want)
				}
				if r.audit.n() != 0 {
					t.Fatalf("audit calls = %+v, want none", r.audit.calls)
				}
			})
		}
	}
}

func TestTheOwnerOfTheMarketplaceMayDoAll(t *testing.T) {
	outbox := newPGOutbox(t.Context(), t)
	owner := scopedUser("owner_1", append(staffperm.All(), "admin", "order.admin")...)
	for _, rc := range staffCalls {
		t.Run(rc.name, func(t *testing.T) {
			if err := rc.call(owner, newStaffRig(t, outbox)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEveryStaffChangeIsAuditedFirst(t *testing.T) {
	outbox := newPGOutbox(t.Context(), t)
	orderStatus := func(r staffRig, id string) string {
		o, err := r.orders.GetOrder(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(o.Status)
	}
	changes := map[string]struct {
		state func(staffRig) string
		want  func(staffRig) auditCall
	}{
		"UpdateOrderStatus": {
			func(r staffRig) string { return orderStatus(r, "ord_paid") },
			func(staffRig) auditCall {
				return auditCall{"member_1", "order.admin_status_update", "order", "ord_paid", map[string]string{"seller_id": "seller_1", "to_status": "ORDER_STATUS_SHIPPED"}}
			},
		},
		"CreateGoodwillRefund": {
			func(r staffRig) string {
				o, err := r.orders.GetOrder(context.Background(), "ord_done")
				if err != nil {
					t.Fatal(err)
				}
				return fmt.Sprint(o.UndoneGoods)
			},
			func(staffRig) auditCall {
				return auditCall{"member_1", "order.goodwill_refund", "order", "ord_done", map[string]string{"refund_id": "a", "goods_amount": "1000", "shipping_amount": "0", "borne_by": "UNDO_BEARER_SELLER", "reason": "late_delivery"}}
			},
		},
		"CloseCashClaim": {
			func(r staffRig) string {
				ret, err := r.returns.GetReturn(context.Background(), "ret_cash")
				if err != nil {
					t.Fatal(err)
				}
				return fmt.Sprint(ret.Undo.MoneyState)
			},
			func(staffRig) auditCall {
				return auditCall{"member_1", "return.cash_close", "return_request", "ret_cash", map[string]string{"order_id": "ord_cash", "return_id": "ret_cash", "reason": "agreed"}}
			},
		},
		"DecideReturn": {
			func(r staffRig) string {
				ret, err := r.returns.GetReturn(context.Background(), "ret_1")
				if err != nil {
					t.Fatal(err)
				}
				return fmt.Sprint(ret.Status)
			},
			func(staffRig) auditCall {
				return auditCall{"member_1", "return.admin_status_update", "return_request", "ret_1", map[string]string{"order_id": "ord_done", "to_status": "RETURN_STATUS_APPROVED"}}
			},
		},
		"ForceFailSaga": {
			func(r staffRig) string { return orderStatus(r, "ord_open") },
			func(staffRig) auditCall {
				return auditCall{"member_1", "order.force_fail", "order", "ord_open", map[string]string{"fail_step": "unspecified"}}
			},
		},
		"ResolveSellerCodFlag": {
			func(r staffRig) string {
				f, err := r.flags.GetCodFlag(context.Background(), r.flagID)
				if err != nil {
					t.Fatal(err)
				}
				return f.Status
			},
			func(r staffRig) auditCall {
				return auditCall{"member_1", "return.cod_flag_resolve", "user", r.flagID, map[string]string{"flag_id": r.flagID, "outcome": "dismissed"}}
			},
		},
	}
	for _, rc := range staffCalls {
		change, ok := changes[rc.name]
		if !ok {
			continue
		}
		t.Run(rc.name, func(t *testing.T) {
			r := newStaffRig(t, outbox)
			before := change.state(r)
			if err := rc.call(scopedUser("member_1", rc.permission), r); err != nil {
				t.Fatal(err)
			}
			wantAudit(t, r.audit, change.want(r))
			if change.state(r) == before {
				t.Fatal("nothing changed")
			}

			down := newStaffRig(t, outbox)
			down.audit.err = errAuditDown
			before = change.state(down)
			wantCode(t, rc.call(scopedUser("member_1", rc.permission), down), codes.Unavailable)
			if got := change.state(down); got != before {
				t.Fatalf("state = %s, want %s", got, before)
			}
		})
	}
	t.Run("a seller who holds the permission", func(t *testing.T) {
		r := newStaffRig(t, outbox)
		if _, err := r.h.UpdateOrderStatus(scopedUser("seller_1", staffperm.OrderEdit), ship("ord_paid")); err != nil {
			t.Fatal(err)
		}
		if r.audit.n() != 1 {
			t.Fatalf("audit calls = %d, want 1", r.audit.n())
		}
	})
}

func TestAnOpenedOrderIsAudited(t *testing.T) {
	r := newStaffRig(t, newPGOutbox(t.Context(), t))
	member := scopedUser("member_1", staffperm.OrderView)
	for _, ctx := range []context.Context{member, scopedUser("buyer_1"), scopedUser("seller_1"), serviceWith("order.read")} {
		if _, err := r.h.GetOrder(ctx, &orderv1.GetOrderRequest{Id: "ord_paid"}); err != nil {
			t.Fatal(err)
		}
	}
	wantAudit(t, r.audit, auditCall{Actor: "member_1", Action: "order.staff_view", TargetType: "order", TargetID: "ord_paid"})
}

func TestAnOrderIsNotOpenedWithoutAudit(t *testing.T) {
	r := newStaffRig(t, newPGOutbox(t.Context(), t))
	r.audit.err = errAuditDown
	resp, err := r.h.GetOrder(scopedUser("member_1", staffperm.OrderView), &orderv1.GetOrderRequest{Id: "ord_paid"})
	wantCode(t, err, codes.Unavailable)
	if resp != nil {
		t.Fatalf("resp = %v, want none", resp)
	}
	if _, err := r.h.GetOrder(scopedUser("buyer_1"), &orderv1.GetOrderRequest{Id: "ord_paid"}); err != nil {
		t.Fatal(err)
	}
}

func (u undoReading) ReadUndoInput(ctx context.Context, orderID string) (store.UndoInput, error) {
	in, err := u.ReadUndoInputs(ctx, []string{orderID})
	return in[orderID], err
}
