package order_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func newAutoRefundRig(t *testing.T) *rcRig {
	r := newRCRig(t)
	r.returns = r.outbox.returns(
		store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnAutoApproveAfter(rcAutoApprove),
		store.WithReturnAutoRefundAfter(3*24*time.Hour))
	r.svc = newSvc(t, r.orders, nil, r.returns, nil, nil, nil)
	return r
}

func (r *rcRig) refundFacts(t *testing.T, returnID string) []*orderv1.UndoDecided {
	t.Helper()
	var out []*orderv1.UndoDecided
	for _, row := range r.outbox.EnqueuedRows(t.Context()) {
		if row.EventID != events.UndoDecidedEventID("return:"+returnID) {
			continue
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		var ev orderv1.UndoDecided
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
			out = append(out, &ev)
		}
	}
	return out
}

func TestSweepLifecycleRefundsAnApprovedOnlineReturnPastItsDeadline(t *testing.T) {
	r := newAutoRefundRig(t)
	ret := r.newReturn(t, r.shipped(t, true).ID, store.ReturnStatusApproved)

	r.svc.SweepLifecycle(context.Background(), pastDeadline())
	r.svc.SweepLifecycle(context.Background(), pastDeadline())

	got := r.ret(t, ret.ID)
	if got.Status != store.ReturnStatusRefundDecided || got.AutoRefundAt != nil {
		t.Fatalf("return = %+v, want REFUNDED without a deadline", got)
	}
	facts := r.refundFacts(t, ret.ID)
	if len(facts) != 1 || facts[0].GetValue() != ret.RefundAmount || facts[0].GetOrderId() != ret.OrderID {
		t.Fatalf("UndoDecided = %v, want one of %d", facts, ret.RefundAmount)
	}
}

func TestAutoRefundBeforeDeadlineNoOp(t *testing.T) {
	r := newAutoRefundRig(t)
	ret := r.newReturn(t, r.shipped(t, true).ID, store.ReturnStatusApproved)

	n, err := r.svc.AutoRefundReturns(context.Background(), beforeDeadline())
	if err != nil || n != 0 {
		t.Fatalf("refunded %d (%v) before the deadline, want 0", n, err)
	}
	if got := r.ret(t, ret.ID); got.Status != store.ReturnStatusApproved || len(r.refundFacts(t, ret.ID)) != 0 {
		t.Fatalf("return = %+v, want APPROVED and no fact", got)
	}
}

func TestAutoRefundDecidesACashReturn(t *testing.T) {
	r := newAutoRefundRig(t)
	ret := r.newReturn(t, r.shipped(t, false).ID, store.ReturnStatusApproved)

	r.svc.SweepLifecycle(context.Background(), pastDeadline())

	if got := r.ret(t, ret.ID); got.Status != store.ReturnStatusRefundDecided || len(r.refundFacts(t, ret.ID)) != 0 {
		t.Fatalf("cash return = %+v, want REFUND_DECIDED and no fact", got)
	}
}

func TestAutoRefundRacesLeaveOneEnding(t *testing.T) {
	r := newAutoRefundRig(t)
	for round := range 15 {
		ret := r.newReturn(t, r.shipped(t, true).ID, store.ReturnStatusApproved)
		now := pastDeadline()
		start := make(chan struct{})
		var wg sync.WaitGroup
		var swept [8]int
		var sweepErrs [8]error
		var sellerErrs [2]error
		for i := range swept {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				swept[i], sweepErrs[i] = r.svc.AutoRefundReturns(context.Background(), now)
			}()
		}
		for i, to := range []store.ReturnStatus{store.ReturnStatusRefundDecided, store.ReturnStatusRejected} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, sellerErrs[i] = moveReturn(context.Background(), r.svc, ret.ID, to)
			}()
		}
		close(start)
		wg.Wait()

		wins := 0
		for i := range swept {
			if sweepErrs[i] != nil {
				t.Fatalf("round %d: a lost race failed a sweep: %v", round, sweepErrs[i])
			}
			wins += swept[i]
		}
		for _, err := range sellerErrs {
			if err == nil {
				wins++
			} else if !errors.Is(err, order.ErrInvalidReturnStatus) {
				t.Fatalf("round %d: seller error = %v, want ErrInvalidReturnStatus", round, err)
			}
		}
		if wins != 1 {
			t.Fatalf("round %d: %d callers moved the return, want 1", round, wins)
		}
		want := map[store.ReturnStatus]int{store.ReturnStatusRefundDecided: 1, store.ReturnStatusRejected: 0}
		got := r.ret(t, ret.ID).Status
		facts, known := want[got]
		if n := len(r.refundFacts(t, ret.ID)); !known || n != facts {
			t.Fatalf("round %d: return ended %v with %d facts", round, got, n)
		}
	}
}

func TestAutoRefundBatchBound(t *testing.T) {
	r := newAutoRefundRig(t)
	ids := make([]string, rcBatch+1)
	for i := range ids {
		ids[i] = r.newReturn(t, r.shipped(t, true).ID, store.ReturnStatusApproved).ID
	}
	for run, want := range []int{rcBatch, 1, 0} {
		n, err := r.svc.AutoRefundReturns(context.Background(), pastDeadline())
		if err != nil || n != want {
			t.Fatalf("run %d refunded %d (%v), want %d", run+1, n, err, want)
		}
		if last := r.ret(t, ids[rcBatch]).Status; run == 0 && last != store.ReturnStatusApproved {
			t.Fatalf("the newest deadline was refunded in the first run: %v", last)
		}
	}
}

func TestAutoRefundMovesAreInTheReturnTable(t *testing.T) {
	ctx := context.Background()
	paid := time.Now()
	orders := fake.NewInMemoryOrderRepository()
	if _, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), ID: "o", PaidAt: &paid}); err != nil {
		t.Fatal(err)
	}
	returns := &movingReturns{InMemoryReturnRepository: fake.NewInMemoryReturnRepository(store.WithReturnAutoRefundAfter(time.Hour))}
	returns.SetOrderSource(orders)
	ret, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: "o"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := returns.InMemoryReturnRepository.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	n, err := newSvc(t, orders, nil, returns, nil, nil, nil).AutoRefundReturns(ctx, time.Now().Add(2*time.Hour))
	if err != nil || n != 1 || len(returns.moves) != 1 {
		t.Fatalf("refunded %d (%v) with moves %v, want one", n, err, returns.moves)
	}
	if err := order.CheckReturnTransition(returns.moves[0][0], returns.moves[0][1], order.ActorSystem); err != nil {
		t.Error(err)
	}
}
