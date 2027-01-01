package store_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func closingRepos(t *testing.T) (*pgxpool.Pool, *store.PostgresOrderRepository, *store.PostgresReturnRepository) {
	t.Helper()
	pool := pgPool(t)
	ob := newOutbox(t, pool)
	return pool, store.NewPostgresOrderRepository(pool, ob),
		store.NewPostgresReturnRepository(pool, ob, store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
}

func completedOrder(t *testing.T, pool *pgxpool.Pool, orders *store.PostgresOrderRepository, windowEnd time.Time) string {
	t.Helper()
	o, err := orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_p", SellerID: "s1", TotalAmount: 3000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l1", Quantity: 1, UnitPrice: 3000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET status = 4, paid_at = now(), delivered_at = now(), return_window_ends_at = $2 WHERE id = $1`, o.ID, windowEnd); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

func closeAll(ctx context.Context, returns *store.PostgresReturnRepository, now time.Time) error {
	ids, err := returns.ListClosableOrders(ctx, now, 100)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := returns.CloseReturns(ctx, id, now); err != nil {
			return err
		}
	}
	return nil
}

func closedEvents(t *testing.T, pool *pgxpool.Pool, orderID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+outboxTable+` WHERE aggregate_id = $1 AND event_type = $2`,
		orderID, events.OrderReturnsClosedEventType).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnOrderIsClosedOnce(t *testing.T) {
	pool, orders, returns := closingRepos(t)
	now := time.Now()
	var ids []string
	for range 30 {
		ids = append(ids, completedOrder(t, pool, orders, now.Add(-time.Minute)))
	}

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 2 {
				if err := closeAll(t.Context(), returns, now); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if err := closeAll(t.Context(), returns, now); err != nil {
		t.Fatal(err)
	}

	for _, id := range ids {
		if n := closedEvents(t, pool, id); n != 1 {
			t.Fatalf("order %s has %d events, want 1", id, n)
		}
	}
}

func TestAReturnAndTheSweepNeverBothWin(t *testing.T) {
	pool, orders, returns := closingRepos(t)
	end := time.Now().Truncate(time.Microsecond)
	var ids []string
	for range 20 {
		ids = append(ids, completedOrder(t, pool, orders, end))
	}

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			_, err := returns.CreateReturnCapped(t.Context(), store.OrderReturn{
				OrderID: id, BuyerID: "buyer_p", SellerID: "s1", Reason: "r", RefundAmount: 1000,
			}, end.Add(-time.Millisecond))
			if err != nil && !errors.Is(err, store.ErrReturnWindowClosed) {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := returns.CloseReturns(t.Context(), id, end.Add(time.Second)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	for _, id := range ids {
		rets, err := returns.ListReturnsByOrder(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(rets) > 0 && closedEvents(t, pool, id) > 0 {
			t.Fatalf("order %s has an open return and the event", id)
		}
	}
}

func TestAReturnIsCheckedAgainUnderTheLock(t *testing.T) {
	pool, orders, returns := closingRepos(t)
	now := time.Now()
	request := func(id string, at time.Time) error {
		_, err := returns.CreateReturnCapped(t.Context(), store.OrderReturn{
			OrderID: id, BuyerID: "buyer_p", SellerID: "s1", Reason: "r", RefundAmount: 1000,
		}, at)
		return err
	}

	paid := completedOrder(t, pool, orders, now.Add(time.Hour))
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET status = 2 WHERE id = $1`, paid); err != nil {
		t.Fatal(err)
	}
	if err := request(paid, now); !errors.Is(err, store.ErrOrderNotReturnable) {
		t.Fatalf("paid order: %v", err)
	}
	ended := completedOrder(t, pool, orders, now)
	if err := request(ended, now.Add(time.Second)); !errors.Is(err, store.ErrReturnWindowClosed) {
		t.Fatalf("after the window: %v", err)
	}
	closed := completedOrder(t, pool, orders, now)
	if ok, err := returns.CloseReturns(t.Context(), closed, now.Add(time.Second)); err != nil || !ok {
		t.Fatalf("close: %v %v", ok, err)
	}
	if err := request(closed, now.Add(-time.Minute)); !errors.Is(err, store.ErrReturnWindowClosed) {
		t.Fatalf("after the mark, with a late clock: %v", err)
	}
}

func TestTheSweepUsesItsIndex(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	now := time.Now()
	id := completedOrder(t, pool, orders, now.Add(-time.Minute))
	cols := writableColumns(t, pool, "orders")
	if _, err := pool.Exec(t.Context(), `INSERT INTO orders (`+cols+`) SELECT `+cols+` FROM (
		SELECT (jsonb_populate_record(o, jsonb_build_object('id', 'closed-' || g, 'returns_closed_at', now()))).*
		FROM orders o, generate_series(1, 10000) g WHERE o.id = $1) copy`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := openPool(t, db.Owner).Exec(t.Context(), `ANALYZE orders`); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(t.Context(), "EXPLAIN "+store.ClosableOrdersSQL, now, now.Add(-store.ReturnClaimWindow), 100, []string{"seller_owes"}, "booked")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "orders_returns_unclosed_idx") {
		t.Fatalf("plan does not use the index:\n%s", strings.Join(plan, "\n"))
	}
}

func TestTheClosingSaysWhetherAllGoodsWereUndone(t *testing.T) {
	pool := pgPool(t)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	returns := store.NewPostgresReturnRepository(pool, ob, store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
	now := time.Now()
	plain := completedOrder(t, pool, orders, now.Add(time.Hour))
	partial := completedOrder(t, pool, orders, now.Add(time.Hour))
	all := completedOrder(t, pool, orders, now.Add(time.Hour))
	vouchers := completedOrder(t, pool, orders, now.Add(time.Hour))
	mustExec(t, pool, `UPDATE orders SET total_amount = 0, discount_amount = 3000, platform_discount_amount = 3000 WHERE id = $1`, vouchers)

	decide := func(orderID string, amount int64) {
		ret, err := returns.CreateReturnCapped(t.Context(), store.OrderReturn{
			OrderID: orderID, BuyerID: "buyer_p", SellerID: "s1", Reason: "r", RefundAmount: amount,
		}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		if _, err := returns.RefundReturn(t.Context(), ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
	}
	decide(partial, 1000)
	decide(all, 1000)
	if _, err := returns.RefundGoodwill(t.Context(), all, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: uid("g"), Goods: 2000, Note: "n"}, now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `UPDATE order_undos SET booking_state = 'booked'`)
	if err := closeAll(t.Context(), returns, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]bool{plain: false, partial: false, all: true, vouchers: false} {
		var raw []byte
		if err := pool.QueryRow(t.Context(), `SELECT payload FROM order_outbox_events WHERE event_id = $1`, events.OrderReturnsClosedEventID(id)).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var ev orderv1.OrderReturnsClosed
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.GetAllGoodsUndone() != want {
			t.Errorf("order %s: all_goods_undone = %v, want %v", id, ev.GetAllGoodsUndone(), want)
		}
	}
}

func TestTheSweepOfCancelledOrdersUsesItsIndex(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	id := completedOrder(t, pool, orders, time.Now())
	mustExec(t, pool, `UPDATE orders SET status = 5 WHERE id = $1`, id)
	cols := writableColumns(t, pool, "orders")
	if _, err := pool.Exec(t.Context(), `INSERT INTO orders (`+cols+`) SELECT `+cols+` FROM (
		SELECT (jsonb_populate_record(o, jsonb_build_object('id', 'released-' || g, 'returns_closed_at', now()))).*
		FROM orders o, generate_series(1, 10000) g WHERE o.id = $1) copy`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := openPool(t, db.Owner).Exec(t.Context(), `ANALYZE orders`); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(t.Context(), "EXPLAIN "+store.ClosableCancelledSQL, "booked", 100)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "orders_cancelled_unreleased_idx") {
		t.Fatalf("plan does not use the index:\n%s", strings.Join(plan, "\n"))
	}
}
