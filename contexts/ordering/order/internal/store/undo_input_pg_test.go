package store_test

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type queryCounter struct {
	n    atomic.Int64
	mu   sync.Mutex
	seen []string
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen = append(c.seen, d.SQL)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestTheListNeedsAFixedNumberOfQueries(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	returns := store.NewPostgresReturnRepository(pool, ob)
	counted := func(refunds int) int64 {
		t.Helper()
		id := completedOrder(t, pool, orders, time.Now().Add(time.Hour))
		for range refunds {
			if _, err := returns.RefundGoodwill(t.Context(), id, byStaff, store.Goodwill{RefundID: uid("g"), Goods: 1, Note: "n"}, time.Now()); err != nil {
				t.Fatal(err)
			}
			if _, err := claimAmount(t.Context(), returns, store.OrderReturn{OrderID: id, Reason: "r", RefundAmount: 1}, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		counter.n.Store(0)
		in, err := orders.ReadUndoInput(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(in.Undos) != refunds || len(in.Claims) < refunds {
			t.Fatalf("read %d undos and %d claims", len(in.Undos), len(in.Claims))
		}
		all := strings.Join(counter.seen, "\n")
		for _, table := range []string{"order_items", "order_returns", "order_return_lines", "order_undos", "order_undo_lines", "order_dispute_holds"} {
			if !strings.Contains(all, "FROM "+table+" ") {
				t.Fatalf("the read has no statement over %s", table)
			}
		}
		return counter.n.Load()
	}
	if one, thirty := counted(1), counted(30); one != thirty {
		t.Fatalf("%d queries for 1 and %d for 30", one, thirty)
	}
}

func TestTheReadBringsTheLines(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true, func(in *store.Order) {
		in.Items = []store.OrderItem{
			{ListingID: "first", Quantity: 3, UnitPrice: 99000},
			{ListingID: "second", Quantity: 1, UnitPrice: 150000},
		}
	})
	first, second := o.Items[0].ID, o.Items[1].ID
	claimID := uid("ret")
	undoID := "return:" + claimID
	for _, sql := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, status, goods_amount, request_key)
			VALUES ($1, $2, 'b', 's', 'r', 1, 1, 1, 'key-1')`, []any{claimID, o.ID}},
		{`INSERT INTO order_return_lines (return_id, order_item_id, quantity) VALUES ($1, $2, 1), ($1, $3, 2)`, []any{claimID, second, first}},
		{`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value, money, xu,
			platform_voucher, all_goods_undone, money_state, money_state_at, xu_owed, decided_at, borne_by, asked_value, stock_state)
			VALUES ($1, $2, 1, 'return', $3, 'seller', 'provider', 0, 3, 3, 0, 3, 0, 0, false, 'to_send', now(), false, now(), 'seller', 7, 'owed')`, []any{undoID, o.ID, claimID}},
		{`INSERT INTO order_undo_lines (undo_id, order_item_id, quantity, goods_value, counts_as_undone, restock_quantity)
			VALUES ($1, $2, 1, 2, false, 1), ($1, $3, 2, 1, true, NULL)`, []any{undoID, second, first}},
	} {
		if _, err := r.pool.Exec(t.Context(), sql.q, sql.args...); err != nil {
			t.Fatal(err)
		}
	}
	one, err := r.orders.ReadUndoInput(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := r.orders.ReadUndoInputs(t.Context(), []string{o.ID})
	if err != nil {
		t.Fatal(err)
	}
	restock := int32(1)
	for name, in := range map[string]store.UndoInput{"one order": one, "a page": page[o.ID]} {
		if len(in.Order.Items) != 2 || in.Order.Items[0].ID != first || len(in.Claims) != 1 || len(in.Undos) != 1 {
			t.Fatalf("%s: read %+v", name, in)
		}
		claim, undo := in.Claims[0], in.Undos[0]
		if want := []store.ClaimLine{{ItemID: first, Quantity: 2}, {ItemID: second, Quantity: 1}}; !reflect.DeepEqual(claim.Lines, want) || claim.RequestKey != "key-1" {
			t.Errorf("%s: claim lines %+v, key %q", name, claim.Lines, claim.RequestKey)
		}
		want := []store.UndoLine{{ItemID: first, Quantity: 2, GoodsValue: 1, CountsAsUndone: true}, {ItemID: second, Quantity: 1, GoodsValue: 2, Restock: &restock}}
		if !reflect.DeepEqual(undo.Lines, want) {
			t.Errorf("%s: undo lines %+v", name, undo.Lines)
		}
		if undo.Asked != 7 || undo.StockState != orderv1.UndoStockState_UNDO_STOCK_STATE_OWED || undo.StockStateAt.IsZero() {
			t.Errorf("%s: asked %d, stock %v at %v", name, undo.Asked, undo.StockState, undo.StockStateAt)
		}
	}
}

func TestTheReadsBringTheHolds(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	claimID := uid("ret")
	undoID := "return:" + claimID
	for _, q := range []string{
		`INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, dispute_again_until)
			VALUES ('` + claimID + `', '` + o.ID + `', 'b', 's', 'r', 1, 1, 6, '2027-02-01Z')`,
		`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value,
			money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, borne_by, next_ask_at, booking_state_at, asked_value, stock_state, awarded_value, ruled_at)
			SELECT '` + undoID + `', '` + o.ID + `', 1, 'return', '` + claimID + `', 'dispute', 'seller_cash', 0, 1, 1, 0,
			1, 0, 0, false, 'seller_owes_ruled', now(), now(), 'seller', now(), now(), 1, 'none', 7, '2027-01-02Z'`,
		`INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, confirmed_at, award_goods, award_shipping)
			VALUES ('` + uid("d") + `', '` + claimID + `', '` + o.ID + `', now(), now(), now(), 3, 2)`,
	} {
		if _, err := r.pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, ret store.OrderReturn) {
		t.Helper()
		if len(ret.Holds) != 1 || ret.Holds[0].AwardGoods != 3 || ret.Holds[0].AwardShipping != 2 || !ret.Disputed || ret.DisputeAgainUntil == nil {
			t.Fatalf("%s: claim holds %+v, disputed %v, again %v", name, ret.Holds, ret.Disputed, ret.DisputeAgainUntil)
		}
		if u := ret.Undo; u == nil || len(u.Holds) != 1 || !u.Disputed || u.AwardedValue != 7 || u.RuledAt == nil {
			t.Fatalf("%s: undo %+v", name, ret.Undo)
		}
	}
	in, err := r.orders.ReadUndoInput(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	check("one order", in.Claims[0])
	many, err := r.orders.ReadUndoInputs(t.Context(), []string{o.ID})
	if err != nil {
		t.Fatal(err)
	}
	check("a page of orders", many[o.ID].Claims[0])
	got, err := r.returns.GetReturn(t.Context(), claimID)
	if err != nil {
		t.Fatal(err)
	}
	check("one return", got)
}
