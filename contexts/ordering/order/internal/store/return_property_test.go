package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// amount is the stored claim; given is what counts against the order, less than amount after a cut ruling.
type modelReturn struct {
	amount int64
	status store.ReturnStatus
	given  int64
}

type returnModel struct {
	total   int64
	returns map[string]modelReturn
}

func (m returnModel) clone() returnModel {
	return returnModel{total: m.total, returns: maps.Clone(m.returns)}
}

func (m returnModel) claimed() int64 {
	var sum int64
	for _, r := range m.returns {
		if r.status != store.ReturnStatusRejected {
			sum += r.given
		}
	}
	return sum
}

type returnStep struct {
	name     string
	id       string
	amount   int64
	from, to store.ReturnStatus
}

func (m returnModel) hasOpen() bool {
	for _, r := range m.returns {
		if r.status == store.ReturnStatusPending || r.status == store.ReturnStatusApproved {
			return true
		}
	}
	return false
}

func (s returnStep) onModel(m returnModel) error {
	left := m.total - m.claimed()
	r, known := m.returns[s.id]
	switch s.name {
	case "request":
		switch {
		case left == 0:
			return store.ErrNoReturnableRemainder
		case s.amount > left:
			return store.ErrReturnExceedsRemainder
		default:
			m.returns[s.id] = modelReturn{s.amount, store.ReturnStatusPending, s.amount}
		}
		return nil
	case "rule":
		switch {
		case !known:
			return store.ErrReturnNotFound
		case r.status == store.ReturnStatusRefundDecided:
			return store.ErrReturnStatusConflict
		case r.status == store.ReturnStatusRejected && left == 0:
			if m.hasOpen() {
				return store.ErrRulingWaits
			}
			return store.ErrNoReturnableRemainder
		}
		given := r.given
		if r.status == store.ReturnStatusRejected {
			given = min(r.amount, left)
		}
		m.returns[s.id] = modelReturn{r.amount, store.ReturnStatusRefundDecided, given}
		return nil
	}
	if !known {
		return store.ErrReturnNotFound
	}
	if r.status != s.from {
		return store.ErrReturnStatusConflict
	}
	m.returns[s.id] = modelReturn{r.amount, s.to, r.given}
	return nil
}

func (s returnStep) onStore(ctx context.Context, returns *store.PostgresReturnRepository, o store.Order) error {
	var err error
	switch s.name {
	case "request":
		_, err = claimAmount(ctx, returns, store.OrderReturn{
			ID: s.id, OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: s.amount,
		}, time.Now())
	case "rule":
		var won bool
		if _, won, err = returns.RuleReturn(ctx, buyerWins(returns, s.id), time.Now()); err == nil && !won {
			err = store.ErrReturnStatusConflict
		}
	case "refund", "sweep":
		if s.to == store.ReturnStatusRefundDecided {
			_, err = refundReturn(ctx, returns, s.id)
			break
		}
		_, err = returns.TransitionReturn(ctx, s.id, s.from, s.to, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	default:
		_, err = returns.TransitionReturn(ctx, s.id, s.from, s.to, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	}
	return err
}

func drawRequestedAmount(t *rapid.T, total int64) int64 {
	return rapid.OneOf(rapid.Int64Range(1, total+1), rapid.Int64Range(max(1, total/2), total)).Draw(t, "amount")
}

func drawReturnStep(t *rapid.T, m returnModel, ids []string) returnStep {
	P, A, J, R := store.ReturnStatusPending, store.ReturnStatusApproved, store.ReturnStatusRejected, store.ReturnStatusRefundDecided
	kinds := []returnStep{
		{name: "request"},
		{name: "approve", from: P, to: A},
		{name: "reject", from: P, to: J},
		{name: "rule"},
		{name: "refund", from: A, to: R},
	}
	s := rapid.SampledFrom(kinds).Draw(t, "step")
	if s.name == "request" || len(ids) == 0 {
		return returnStep{name: "request", id: uid("ret"), amount: drawRequestedAmount(t, m.total)}
	}
	s.id = rapid.SampledFrom(ids).Draw(t, "return")
	return s
}

func sameOutcome(got, want error) bool {
	if want == nil {
		return got == nil
	}
	return errors.Is(got, want)
}

func storedReturns(ctx context.Context, t *rapid.T, returns *store.PostgresReturnRepository, orderID string) map[string]modelReturn {
	list, err := returns.ListReturnsByOrder(ctx, orderID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]modelReturn{}
	for _, r := range list {
		given := r.RefundAmount
		if r.Undo != nil {
			given = r.Undo.Value
		}
		got[r.ID] = modelReturn{r.RefundAmount, r.Status, given}
	}
	return got
}

func refundFacts(ctx context.Context, t *rapid.T, pool *pgxpool.Pool, orderID string) []*orderv1.UndoDecided {
	rows, err := pool.Query(ctx, `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2`,
		orderID, events.UndoDecidedEventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []*orderv1.UndoDecided
	for rows.Next() {
		var raw []byte
		var env eventsv1.EventEnvelope
		var fact orderv1.UndoDecided
		if err := errors.Join(rows.Scan(&raw), proto.Unmarshal(raw, &env), proto.Unmarshal(env.GetPayload(), &fact)); err != nil {
			t.Fatal(err)
		}
		if fact.GetKind() == orderv1.UndoKind_UNDO_KIND_RETURN && fact.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
			out = append(out, &fact)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func requireReturnsMatch(ctx context.Context, t *rapid.T, pool *pgxpool.Pool, returns *store.PostgresReturnRepository, orderID string, m returnModel) {
	got := storedReturns(ctx, t, returns, orderID)
	if sum := (returnModel{returns: got}).claimed(); sum > m.total {
		t.Fatalf("non-rejected returns sum to %d, above the order total %d", sum, m.total)
	}
	if !maps.Equal(got, m.returns) {
		t.Fatalf("stored returns = %v, want %v", got, m.returns)
	}
	want := map[string]int64{}
	for id, r := range m.returns {
		if r.status == store.ReturnStatusRefundDecided {
			want[id] = r.amount
		}
	}
	facts := refundFacts(ctx, t, pool, orderID)
	refunded := map[string]int64{}
	for _, f := range facts {
		refunded[f.GetReturnId()] = f.GetAskedValue()
	}
	if len(facts) != len(want) || !maps.Equal(refunded, want) {
		t.Fatalf("%d provider undo facts %v, want one per refunded return %v", len(facts), refunded, want)
	}
}

func TestReturnsNeverExceedTheOrderTotalAndRefundOnceEach(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	returns := store.NewPostgresReturnRepository(pool, newOutbox(t, pool),
		store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnAutoApproveAfter(time.Hour), store.WithReturnAutoRefundAfter(time.Hour))
	fixture := returnFixture{orders: orders, returns: returns}

	sweep := func(t *rapid.T, orderID string, m returnModel) {
		due, err := returns.ListAutoApprovable(ctx, time.Now().Add(2*time.Hour), math.MaxInt32)
		if err != nil {
			t.Fatal(err)
		}
		refundable, err := returns.ListAutoRefundable(ctx, time.Now().Add(2*time.Hour), math.MaxInt32)
		if err != nil {
			t.Fatal(err)
		}
		next := map[store.ReturnStatus]store.ReturnStatus{
			store.ReturnStatusPending: store.ReturnStatusApproved, store.ReturnStatusApproved: store.ReturnStatusRefundDecided,
		}
		want := map[string]store.ReturnStatus{}
		for id, r := range m.returns {
			if _, moves := next[r.status]; moves {
				want[id] = r.status
			}
		}
		found := map[string]store.ReturnStatus{}
		for _, r := range append(due, refundable...) {
			if r.OrderID != orderID {
				continue
			}
			found[r.ID] = r.Status
			s := returnStep{name: "sweep", id: r.ID, from: r.Status, to: next[r.Status]}
			if err := s.onStore(ctx, returns, store.Order{}); !sameOutcome(err, s.onModel(m)) {
				t.Fatalf("sweep of a due return: %v", err)
			}
		}
		if !maps.Equal(found, want) {
			t.Fatalf("the sweep found the due returns %v, want %v", found, want)
		}
	}

	rapid.Check(t, func(rt *rapid.T) {
		m := returnModel{total: rapid.Int64Range(1, 1000).Draw(rt, "orderTotal"), returns: map[string]modelReturn{}}
		o := newReturnOrder(ctx, t, fixture, m.total)
		var requested, ids []string
		for range rapid.IntRange(1, 24).Draw(rt, "steps") {
			switch rapid.SampledFrom([]string{"one", "one", "one", "pair", "sweep"}).Draw(rt, "kind") {
			case "one":
				s := drawReturnStep(rt, m, ids)
				requested = append(requested, s.id)
				got, want := s.onStore(ctx, returns, o), s.onModel(m)
				if !sameOutcome(got, want) {
					rt.Fatalf("%s: got %v, want %v", s.name, got, want)
				}
			case "pair":
				a, b := drawReturnStep(rt, m, ids), drawReturnStep(rt, m, ids)
				requested = append(requested, a.id, b.id)
				var errA, errB error
				var wg sync.WaitGroup
				wg.Go(func() { errA = a.onStore(ctx, returns, o) })
				wg.Go(func() { errB = b.onStore(ctx, returns, o) })
				wg.Wait()
				ab, ba := m.clone(), m.clone()
				abA, abB := a.onModel(ab), b.onModel(ab)
				baB, baA := b.onModel(ba), a.onModel(ba)
				stored := storedReturns(ctx, rt, returns, o.ID)
				switch {
				case sameOutcome(errA, abA) && sameOutcome(errB, abB) && maps.Equal(stored, ab.returns):
					m = ab
				case sameOutcome(errA, baA) && sameOutcome(errB, baB) && maps.Equal(stored, ba.returns):
					m = ba
				default:
					rt.Fatal(fmt.Sprintf("concurrent %s (%v) and %s (%v) left %v, which neither order of the two explains", a.name, errA, b.name, errB, stored))
				}
			case "sweep":
				sweep(rt, o.ID, m)
			}
			ids = ids[:0]
			for _, id := range requested {
				if _, created := m.returns[id]; created && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			requireReturnsMatch(ctx, rt, pool, returns, o.ID, m)
		}
	})
}
