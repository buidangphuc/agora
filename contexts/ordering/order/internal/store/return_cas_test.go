package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// returnRowsFn counts the outbox rows written for one return.
type returnRowsFn func(t *testing.T, orderID, returnID string) int

func fakeReturnOutbox(d store.DecidedUndo) (outbox.Row, []byte, error) {
	prefix := "rr-"
	if d.Undo.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		prefix = "cash-"
	}
	return outbox.Row{
		EventID:       prefix + d.Undo.ReturnID,
		AggregateType: "Order",
		AggregateID:   d.Order.ID,
		EventType:     "test.UndoDecided",
		Payload:       []byte(d.Undo.ReturnID + "|" + d.Order.Currency),
	}, []byte("x"), nil
}

type returnFixture struct {
	orders  store.OrderRepository
	returns store.ReturnRepository
	rows    returnRowsFn
}

func newReturnOrder(ctx context.Context, t *testing.T, f returnFixture, total int64) store.Order {
	t.Helper()
	o, err := f.orders.CreateOrder(ctx, store.Order{
		BuyerID: uid("b"), SellerID: uid("s"),
		TotalAmount: total, Currency: "VND", Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: total}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if o, err = f.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
		t.Fatal(err)
	}
	o = shipped(ctx, t, f.orders, o)
	deliver(t, f.orders, o.ID)
	return o
}

func shipped(ctx context.Context, t *testing.T, orders store.OrderRepository, o store.Order) store.Order {
	t.Helper()
	o, err := orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, fromPendingPaid, "TRK-"+o.ID)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func requestOnShipped(ctx context.Context, pool *pgxpool.Pool, returns store.ReturnRepository, ret store.OrderReturn, _ int64) (store.OrderReturn, error) {
	var was int32
	var delivered *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, delivered_at FROM orders WHERE id = $1`, ret.OrderID).Scan(&was, &delivered); err != nil {
		return store.OrderReturn{}, err
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 3, delivered_at = now() WHERE id = $1`, ret.OrderID); err != nil {
		return store.OrderReturn{}, err
	}
	created, err := returns.CreateReturnCapped(ctx, ret, time.Now())
	if _, rerr := pool.Exec(ctx, `UPDATE orders SET status = $2, delivered_at = $3 WHERE id = $1`, ret.OrderID, was, delivered); rerr != nil {
		return store.OrderReturn{}, rerr
	}
	return created, err
}

func newReturn(ctx context.Context, t *testing.T, f returnFixture, o store.Order, amount int64) store.OrderReturn {
	t.Helper()
	r, err := f.returns.CreateReturnCapped(ctx, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID,
		SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func runReturnRepoContract(t *testing.T, f returnFixture) {
	ctx := context.Background()
	P, A, J, R := store.ReturnStatusPending, store.ReturnStatusApproved, store.ReturnStatusRejected, store.ReturnStatusRefundDecided

	t.Run("won approved to refunded writes one outbox row", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		r := newReturn(ctx, t, f, o, 200000)
		if _, err := f.returns.TransitionReturn(ctx, r.ID, P, A, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		if n := f.rows(t, o.ID, r.ID); n != 0 {
			t.Fatalf("approve must write no row, got %d", n)
		}
		got, err := refundReturn(ctx, f.returns, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != R || got.RefundAmount != 200000 {
			t.Fatalf("returned row: %+v", got)
		}
		if n := f.rows(t, o.ID, r.ID); n != 1 {
			t.Fatalf("want 1 row, got %d", n)
		}
		// A replay of the same transition loses the CAS and writes nothing more.
		if _, err := refundReturn(ctx, f.returns, r.ID); !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Fatalf("want ErrReturnStatusConflict, got %v", err)
		}
		if n := f.rows(t, o.ID, r.ID); n != 1 {
			t.Fatalf("lost CAS must not write: %d rows", n)
		}
	})

	t.Run("lost CAS and other transitions write none", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		r := newReturn(ctx, t, f, o, 100000)
		// Pending -> Refunded via a wrong `from` loses the CAS.
		if _, err := refundReturn(ctx, f.returns, r.ID); !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Fatalf("want conflict, got %v", err)
		}
		if got, _ := f.returns.GetReturn(ctx, r.ID); got.Status != P {
			t.Fatalf("status must stay PENDING: %v", got.Status)
		}
		if _, err := f.returns.TransitionReturn(ctx, r.ID, P, A, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.returns.TransitionReturn(ctx, r.ID, A, J, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		if n := f.rows(t, o.ID, r.ID); n != 0 {
			t.Fatalf("approve/reject must write none, got %d", n)
		}
		if _, err := f.returns.TransitionReturn(ctx, "missing-"+r.ID, P, A, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); !errors.Is(err, store.ErrReturnNotFound) {
			t.Fatalf("want not found, got %v", err)
		}
	})

	t.Run("eight concurrent refunds of one return give one winner and one row", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		r := newReturn(ctx, t, f, o, 200000)
		if _, err := f.returns.TransitionReturn(ctx, r.ID, P, A, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		wins, conflicts := 0, 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := refundReturn(ctx, f.returns, r.ID)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					wins++
				case errors.Is(err, store.ErrReturnStatusConflict):
					conflicts++
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}()
		}
		wg.Wait()
		if wins != 1 || conflicts != 7 {
			t.Fatalf("wins=%d conflicts=%d", wins, conflicts)
		}
		if n := f.rows(t, o.ID, r.ID); n != 1 {
			t.Fatalf("want 1 row, got %d", n)
		}
	})

	t.Run("eight concurrent return requests of 100000 on 500000 give five inserts", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok, over := 0, 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := f.returns.CreateReturnCapped(ctx, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID,
					SellerID: o.SellerID, Reason: "r", RefundAmount: 100000,
				}, time.Now())
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					ok++
				case errors.Is(err, store.ErrReturnExceedsRemainder):
					over++
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}()
		}
		wg.Wait()
		if ok != 5 || over != 3 {
			t.Fatalf("ok=%d refused=%d", ok, over)
		}
		list, err := f.returns.ListReturnsByOrder(ctx, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, r := range list {
			sum += r.RefundAmount
		}
		if len(list) != 5 || sum != 500000 {
			t.Fatalf("listed %d returns totalling %d", len(list), sum)
		}
	})

	t.Run("cap rules and a rejected return frees its amount", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		first := newReturn(ctx, t, f, o, 300000)
		if _, err := f.returns.CreateReturnCapped(ctx, store.OrderReturn{
			OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID,
			Reason: "r", RefundAmount: 300000,
		}, time.Now()); !errors.Is(err, store.ErrReturnExceedsRemainder) {
			t.Fatalf("want ErrReturnExceedsRemainder, got %v", err)
		}
		// No amount defaults to the remainder.
		rest := newReturn(ctx, t, f, o, 0)
		if rest.RefundAmount != 200000 {
			t.Fatalf("default amount: %d", rest.RefundAmount)
		}
		if _, err := f.returns.CreateReturnCapped(ctx, store.OrderReturn{
			OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID,
			Reason: "r",
		}, time.Now()); !errors.Is(err, store.ErrNoReturnableRemainder) {
			t.Fatalf("want ErrNoReturnableRemainder, got %v", err)
		}
		if _, err := f.returns.CreateReturnCapped(ctx, store.OrderReturn{
			OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID,
			Reason: "r", RefundAmount: 1,
		}, time.Now()); !errors.Is(err, store.ErrReturnExceedsRemainder) {
			t.Fatalf("a positive amount with nothing left: want ErrReturnExceedsRemainder, got %v", err)
		}
		if _, err := f.returns.TransitionReturn(ctx, first.ID, P, J, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		again := newReturn(ctx, t, f, o, 300000)
		if again.Status != P {
			t.Fatalf("new return status %v", again.Status)
		}
	})

	t.Run("list by order is newest first", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, 500000)
		a := newReturn(ctx, t, f, o, 100000)
		time.Sleep(2 * time.Millisecond)
		b := newReturn(ctx, t, f, o, 200000)
		list, err := f.returns.ListReturnsByOrder(ctx, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 2 || list[0].ID != b.ID || list[1].ID != a.ID {
			t.Fatalf("order: %+v", list)
		}
		if empty, err := f.returns.ListReturnsByOrder(ctx, uid("none")); err != nil || len(empty) != 0 {
			t.Fatalf("unknown order: %v %v", empty, err)
		}
	})
}

func TestReturnRepoContract_Postgres(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	returns := store.NewPostgresReturnRepository(pool, newOutbox(t, pool), store.WithReturnUndoOutbox(fakeReturnOutbox))
	rows := func(t *testing.T, orderID, returnID string) int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_id = $2`,
			orderID, "rr-"+returnID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	runReturnRepoContract(t, returnFixture{orders: orders, returns: returns, rows: rows})

	// Rollback: a failing builder undoes the transition, and nothing is written.
	failing := store.NewPostgresReturnRepository(pool, newOutbox(t, pool), store.WithReturnUndoOutbox(
		func(store.DecidedUndo) (outbox.Row, []byte, error) {
			return outbox.Row{}, nil, errors.New("boom")
		}))
	f := returnFixture{orders: orders, returns: failing, rows: rows}
	o := newReturnOrder(ctx, t, f, 500000)
	r := newReturn(ctx, t, f, o, 200000)
	if _, err := failing.TransitionReturn(ctx, r.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	if _, err := refundReturn(ctx, failing, r.ID); err == nil {
		t.Fatal("expected error from failing return outbox builder")
	}
	if got, _ := failing.GetReturn(ctx, r.ID); got.Status != store.ReturnStatusApproved {
		t.Fatalf("transition must roll back, status %v", got.Status)
	}
	if n := rows(t, o.ID, r.ID); n != 0 {
		t.Fatalf("want 0 rows after rollback, got %d", n)
	}
	// The currency reaches the builder from the order.
	var payload []byte
	ok := newReturn(ctx, t, returnFixture{orders: orders, returns: returns}, o, 100000)
	if _, err := returns.TransitionReturn(ctx, ok.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	if _, err := refundReturn(ctx, returns, ok.ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT payload FROM order_outbox_events WHERE event_id = $1`, "rr-"+ok.ID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if string(payload) != ok.ID+"|VND" {
		t.Fatalf("payload %q", payload)
	}
}

// With the real builder, the stored row carries the stable id, the type, the
// order key, the stored amount and the order currency.
func TestADecidedReturnWritesOneUndoDecided_Postgres(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	returns := store.NewPostgresReturnRepository(pool, newOutbox(t, pool), store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	f := returnFixture{orders: orders, returns: returns}
	o := newReturnOrder(ctx, t, f, 500000)
	r := newReturn(ctx, t, f, o, 200000)
	if _, err := returns.TransitionReturn(ctx, r.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	if _, err := refundReturn(ctx, returns, r.ID); err != nil {
		t.Fatal(err)
	}
	var eventID, eventType string
	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT event_id, event_type, payload FROM order_outbox_events WHERE aggregate_id = $1`, o.ID).
		Scan(&eventID, &eventType, &payload); err != nil {
		t.Fatal(err)
	}
	if eventID != events.UndoDecidedEventID("return:"+r.ID) || eventType != events.UndoDecidedEventType {
		t.Fatalf("row id/type: %s %s", eventID, eventType)
	}
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		t.Fatal(err)
	}
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.GetReturnId() != r.ID || ev.GetOrderId() != o.ID || ev.GetBuyerId() != o.BuyerID || ev.GetSellerId() != o.SellerID ||
		ev.GetValue() != 200000 || ev.GetAskedValue() != 200000 || ev.GetCurrency() != "VND" || ev.GetDecidedAt() == nil {
		t.Fatalf("fact: %+v", &ev)
	}
}
