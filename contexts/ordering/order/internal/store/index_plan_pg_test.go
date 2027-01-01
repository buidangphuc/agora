package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheSweepsWithALiteralUseTheirPartialIndex(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testkit.MigratedDB(t).Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{"DROP INDEX orders_status_created_idx, orders_updated_at_idx", "SET enable_seqscan = off"} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, c := range []struct{ index, query string }{
		{"orders_ship_by_unreminded_idx", store.LateShipmentsSQL},
		{"orders_voucher_unsettled_idx", store.VoucherUnsettledSQL},
		{"orders_returns_unclosed_idx", store.ClosableOrdersSQL},
		{"order_dispute_holds_order_idx", store.ClosableOrdersSQL},
		{"orders_cancelled_unreleased_idx", store.ClosableCancelledSQL},
		{"order_undos_reported_idx", store.ReportedCashSQL},
		{"order_dispute_holds_order_idx", store.ReportedCashSQL},
		{"order_dispute_holds_order_idx", store.EndHoldTimeSQL},
		{"order_dispute_holds_order_idx", store.EndCashHoldsSQL},
	} {
		index, query := c.index, c.query
		results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
		if err != nil {
			t.Fatalf("explain %s: %v", query, err)
		}
		var plan strings.Builder
		for _, row := range results[0].Rows {
			plan.Write(row[0])
			plan.WriteByte('\n')
		}
		if !strings.Contains(plan.String(), index) {
			t.Errorf("plan of %s does not use %s:\n%s", query, index, plan.String())
		}
	}
}

func TestTheStockSweepReadsOnlyItsIndex(t *testing.T) {
	ctx := t.Context()
	db := testkit.MigratedDB(t)
	conn, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	o, err := store.NewPostgresOrderRepository(openPool(t, db.App), newOutbox(t, openPool(t, db.App))).CreateOrder(ctx, store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 1000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 1000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"ALTER TABLE order_undos DROP CONSTRAINT order_undos_kind_check, DROP CONSTRAINT order_undos_stock_state_check",
		`INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value, money, xu,
			platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, stock_state)
		SELECT 'done-' || n, '` + o.ID + `', n, 'cancel', 'buyer', 'none', 0, 0, 0, 0, 0, 0, 0, false, 'nothing_to_send', now(), now(), 'returned'
		FROM generate_series(1, 100000) n`,
		"ANALYZE order_undos",
	} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+store.StockOwedSQL).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	if !strings.Contains(plan.String(), "order_undos_stock_owed_idx") || strings.Contains(plan.String(), "Seq Scan on order_undos") {
		t.Errorf("plan:\n%s", plan.String())
	}
}
