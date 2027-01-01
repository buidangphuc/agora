package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type rmaEnv struct {
	h      *rpc.OrderHandler
	orders *store.PostgresOrderRepository
	outbox *pgOutbox
}

func newRMAEnv(ctx context.Context, t testing.TB) rmaEnv {
	outbox := newPGOutbox(ctx, t)
	orders := outbox.orders()
	returns := outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	svc := newSvc(t, orders, nil, returns, nil, nil, nil, nil)
	return rmaEnv{h: newHandler(t, svc, nil, nil, withAudit(&fakeAudit{})), orders: orders, outbox: outbox}
}

func (e rmaEnv) order(ctx context.Context, t *testing.T, paidOnline bool) store.Order {
	t.Helper()
	o, err := e.orders.CreateOrder(ctx, store.Order{BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 500000})
	if err != nil {
		t.Fatal(err)
	}
	from := store.OrderStatusPending
	if paidOnline {
		if _, err := e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
		from = store.OrderStatusPaid
	}
	if o, err = e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{from}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, e.orders, o.ID)
	if o, err = e.orders.GetOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	return o
}

func (e rmaEnv) createReturn(ctx context.Context, t *testing.T, orderID string, amount int64) string {
	t.Helper()
	resp, err := e.h.CreateReturnRequest(incomingPrincipalCtxFrom(ctx, "buyer_1"), &orderv1.CreateReturnRequestRequest{
		OrderId: orderID, Reason: "broken", RefundAmount: amount,
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetReturnRequest().GetId()
}

func (e rmaEnv) setStatus(ctx context.Context, id string, st orderv1.ReturnStatus) error {
	return e.decide(ctx, id, map[orderv1.ReturnStatus]orderv1.ReturnDecision{
		orderv1.ReturnStatus_RETURN_STATUS_APPROVED:       approve,
		orderv1.ReturnStatus_RETURN_STATUS_REJECTED:       reject,
		orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED: refundNow,
	}[st])
}

func (e rmaEnv) refundRows(ctx context.Context) int {
	n := 0
	for _, r := range e.outbox.EnqueuedRows(ctx) {
		if r.EventType == events.UndoDecidedEventType && providerUndo(e.outbox.t, r.Payload) {
			n++
		}
	}
	return n
}

func wantCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Fatalf("want %v, got %v", code, err)
	}
}

func adminCtx() context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{Id: "ops", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER, Scopes: staffperm.All()})
}

func TestReturnRefund_Handler(t *testing.T) {
	seller := incomingPrincipalCtx("seller_1", "seller")
	buyer := incomingPrincipalCtx("buyer_1", "buyer")

	t.Run("the seller refunds an approved return and one fact is written", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, true)
		id := e.createReturn(seller, t, o.ID, 200000)
		wantCode(t, e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED), codes.FailedPrecondition) // PENDING -> REFUNDED
		if e.refundRows(seller) != 0 {
			t.Fatal("refused transition wrote a fact")
		}
		if err := e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_APPROVED); err != nil {
			t.Fatal(err)
		}
		if err := e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED); err != nil {
			t.Fatal(err)
		}
		got, err := e.h.GetReturnRequest(seller, &orderv1.GetReturnRequestRequest{Id: id})
		if err != nil || got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED {
			t.Fatalf("status: %v %v", got, err)
		}
		if e.refundRows(seller) != 1 {
			t.Fatalf("want 1 ReturnRefunded row, got %d", e.refundRows(seller))
		}
		wantCode(t, e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED), codes.FailedPrecondition)
		if e.refundRows(seller) != 1 {
			t.Fatal("a repeated refund wrote another fact")
		}
	})

	t.Run("the buyer cannot refund their own return", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, true)
		id := e.createReturn(seller, t, o.ID, 200000)
		if err := e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_APPROVED); err != nil {
			t.Fatal(err)
		}
		wantCode(t, e.setStatus(buyer, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED), codes.PermissionDenied)
		got, err := e.h.GetReturnRequest(buyer, &orderv1.GetReturnRequestRequest{Id: id})
		if err != nil || got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_APPROVED {
			t.Fatalf("status: %v %v", got, err)
		}
		if e.refundRows(seller) != 0 {
			t.Fatal("buyer refund wrote a fact")
		}
	})

	t.Run("the buyer cannot approve their own return", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, true)
		id := e.createReturn(seller, t, o.ID, 100000)
		wantCode(t, e.setStatus(buyer, id, orderv1.ReturnStatus_RETURN_STATUS_APPROVED), codes.PermissionDenied)
		got, err := e.h.GetReturnRequest(buyer, &orderv1.GetReturnRequestRequest{Id: id})
		if err != nil || got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_PENDING {
			t.Fatalf("status: %v %v", got, err)
		}
	})

	t.Run("a return rejected after approval cannot be refunded", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, true)
		id := e.createReturn(seller, t, o.ID, 200000)
		for _, st := range []orderv1.ReturnStatus{orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.ReturnStatus_RETURN_STATUS_REJECTED} {
			if err := e.setStatus(seller, id, st); err != nil {
				t.Fatal(err)
			}
		}
		wantCode(t, e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED), codes.FailedPrecondition)
		got, err := e.h.GetReturnRequest(seller, &orderv1.GetReturnRequestRequest{Id: id})
		if err != nil || got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REJECTED {
			t.Fatalf("status: %v %v", got, err)
		}
		if e.refundRows(seller) != 0 {
			t.Fatal("refused refund wrote a fact")
		}
	})

	t.Run("a COD order's approved return is decided like one paid online", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, false)
		id := e.createReturn(seller, t, o.ID, 200000)
		for _, st := range []orderv1.ReturnStatus{orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED} {
			if err := e.setStatus(seller, id, st); err != nil {
				t.Fatalf("%v on COD: %v", st, err)
			}
		}
		got, _ := e.h.GetReturnRequest(seller, &orderv1.GetReturnRequestRequest{Id: id})
		if got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED {
			t.Fatalf("status %v", got.GetReturnRequest().GetStatus())
		}
		rows := e.outbox.EnqueuedRows(seller)
		if len(rows) != 1 || rows[0].EventID != events.UndoDecidedEventID("return:"+id) || providerUndo(t, rows[0].Payload) {
			t.Fatalf("COD refund wrote %d rows, want one cash undo", len(rows))
		}
		wantCode(t, e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED), codes.FailedPrecondition)
	})

	t.Run("the return cap codes", func(t *testing.T) {
		e := newRMAEnv(seller, t)
		o := e.order(seller, t, true)
		e.createReturn(seller, t, o.ID, 300000)
		_, err := e.h.CreateReturnRequest(buyer, &orderv1.CreateReturnRequestRequest{OrderId: o.ID, Reason: "r", RefundAmount: 300000})
		wantCode(t, err, codes.InvalidArgument)
		e.createReturn(seller, t, o.ID, 200000)
		_, err = e.h.CreateReturnRequest(buyer, &orderv1.CreateReturnRequestRequest{OrderId: o.ID, Reason: "r"})
		wantCode(t, err, codes.FailedPrecondition)
		_, err = e.h.CreateReturnRequest(buyer, &orderv1.CreateReturnRequestRequest{OrderId: o.ID, Reason: "r", RefundAmount: 100000})
		wantCode(t, err, codes.InvalidArgument)
	})
}

func TestListOrderReturns_Handler(t *testing.T) {
	e := newRMAEnv(t.Context(), t)
	o := e.order(t.Context(), t, true)
	first := e.createReturn(t.Context(), t, o.ID, 200000)
	time.Sleep(2 * time.Millisecond)
	second := e.createReturn(t.Context(), t, o.ID, 100000)

	for name, ctx := range map[string]context.Context{
		"buyer":  incomingPrincipalCtx("buyer_1", "buyer"),
		"seller": incomingPrincipalCtx("seller_1", "seller"),
		"admin":  adminCtx(),
	} {
		resp, err := e.h.ListOrderReturns(ctx, &orderv1.ListOrderReturnsRequest{OrderId: o.ID})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := resp.GetReturns()
		if len(got) != 2 || got[0].GetId() != second || got[1].GetId() != first {
			t.Fatalf("%s: newest first: %v", name, got)
		}
		if got[1].GetReason() != "broken" || got[1].GetRefundAmount() != 200000 || got[1].GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_PENDING {
			t.Fatalf("%s: fields %v", name, got[1])
		}
	}

	_, err := e.h.ListOrderReturns(incomingPrincipalCtx("other_buyer", "buyer"), &orderv1.ListOrderReturnsRequest{OrderId: o.ID})
	wantCode(t, err, codes.PermissionDenied)
	_, err = e.h.ListOrderReturns(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.ListOrderReturnsRequest{OrderId: "missing"})
	wantCode(t, err, codes.NotFound)
	_, err = e.h.ListOrderReturns(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.ListOrderReturnsRequest{})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.ListOrderReturns(context.Background(), &orderv1.ListOrderReturnsRequest{OrderId: o.ID})
	if err == nil {
		t.Fatal("no principal must be refused")
	}
}

func TestGetOrder_PaidAtOnTheWire(t *testing.T) {
	e := newRMAEnv(t.Context(), t)
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	paid := e.order(t.Context(), t, true)
	resp, err := e.h.GetOrder(buyer, &orderv1.GetOrderRequest{Id: paid.ID})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetOrder().GetPaidAt() == nil || !resp.GetOrder().GetPaidAt().AsTime().Equal(*paid.PaidAt) {
		t.Fatalf("paid_at %v, want %v", resp.GetOrder().GetPaidAt(), paid.PaidAt)
	}
	cod := e.order(t.Context(), t, false)
	resp, err = e.h.GetOrder(buyer, &orderv1.GetOrderRequest{Id: cod.ID})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetOrder().GetPaidAt() != nil {
		t.Fatalf("a COD order must leave paid_at unset: %v", resp.GetOrder().GetPaidAt())
	}
}

func TestDecideReturnRejectedStaysTerminal(t *testing.T) {
	seller := incomingPrincipalCtx("seller_1", "seller")
	callers := map[string]context.Context{"seller": seller, "order.admin": adminCtx()}
	for name, ctx := range callers {
		t.Run("Dispute refund: Re-approval is not reachable from the decision RPC/"+name, func(t *testing.T) {
			e := newRMAEnv(ctx, t)
			o := e.order(ctx, t, true)
			id := e.createReturn(ctx, t, o.ID, 200000)
			if err := e.setStatus(seller, id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED); err != nil {
				t.Fatal(err)
			}
			wantCode(t, e.setStatus(ctx, id, orderv1.ReturnStatus_RETURN_STATUS_APPROVED), codes.FailedPrecondition)
			got, err := e.h.GetReturnRequest(seller, &orderv1.GetReturnRequestRequest{Id: id})
			if err != nil || got.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REJECTED {
				t.Fatalf("status: %v %v", got, err)
			}
			if e.refundRows(ctx) != 0 {
				t.Fatal("refused re-approval wrote a fact")
			}
		})
	}
}

func providerUndo(t testing.TB, payload []byte) bool {
	t.Helper()
	var env eventsv1.EventEnvelope
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	return ev.GetKind() == orderv1.UndoKind_UNDO_KIND_RETURN && ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
}
