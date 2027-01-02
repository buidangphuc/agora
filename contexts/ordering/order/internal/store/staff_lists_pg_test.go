package store_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type staffSeed struct {
	id, buyer, seller string
	status            int
	at                time.Time
}

func newestFirst(a, b staffSeed) int {
	if c := b.at.Compare(a.at); c != 0 {
		return c
	}
	return strings.Compare(b.id, a.id)
}

func seedOrder(t *testing.T, pool *pgxpool.Pool, orders *store.PostgresOrderRepository, s staffSeed) {
	t.Helper()
	if _, err := orders.CreateOrder(t.Context(), store.Order{
		ID: s.id, BuyerID: s.buyer, SellerID: s.seller, TotalAmount: 1000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l1", Quantity: 2, UnitPrice: 500}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET status = $2, created_at = $3 WHERE id = $1`, s.id, s.status, s.at); err != nil {
		t.Fatal(err)
	}
}

func TestStaffOrdersArePagedAndFiltered(t *testing.T) {
	pool := pgPool(t)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var all []staffSeed
	for i := range 45 {
		s := staffSeed{
			id: fmt.Sprintf("ord-%02d", i), buyer: fmt.Sprintf("b%d", i%4), seller: fmt.Sprintf("s%d", i%3),
			status: 1 + i%5, at: base.Add(time.Duration(i/3) * time.Hour),
		}
		seedOrder(t, pool, orders, s)
		all = append(all, s)
	}
	slices.SortFunc(all, newestFirst)

	read := func(f store.StaffOrdersFilter) []string {
		t.Helper()
		var ids []string
		f.Size = 10
		for {
			rows, next, err := orders.ListStaffOrders(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.ItemCount != 2 || r.TotalAmount != 1000 || r.Currency != "VND" {
					t.Fatalf("row = %+v", r)
				}
				ids = append(ids, r.ID)
			}
			if next == nil || len(ids) > len(all) {
				return ids
			}
			f.Cursor = next
		}
	}
	from, to := base.Add(3*time.Hour), base.Add(9*time.Hour)
	cases := map[string]struct {
		filter store.StaffOrdersFilter
		keep   func(staffSeed) bool
	}{
		"all":          {store.StaffOrdersFilter{}, func(staffSeed) bool { return true }},
		"order id":     {store.StaffOrdersFilter{OrderID: "ord-07"}, func(s staffSeed) bool { return s.id == "ord-07" }},
		"buyer":        {store.StaffOrdersFilter{BuyerID: "b1"}, func(s staffSeed) bool { return s.buyer == "b1" }},
		"seller":       {store.StaffOrdersFilter{SellerID: "s2"}, func(s staffSeed) bool { return s.seller == "s2" }},
		"one status":   {store.StaffOrdersFilter{Statuses: []store.OrderStatus{2}}, func(s staffSeed) bool { return s.status == 2 }},
		"two statuses": {store.StaffOrdersFilter{Statuses: []store.OrderStatus{4, 2, 4}}, func(s staffSeed) bool { return s.status == 2 || s.status == 4 }},
		"period": {store.StaffOrdersFilter{From: &from, To: &to}, func(s staffSeed) bool {
			return !s.at.Before(from) && s.at.Before(to)
		}},
		"seller and statuses": {store.StaffOrdersFilter{SellerID: "s1", Statuses: []store.OrderStatus{1, 3}}, func(s staffSeed) bool {
			return s.seller == "s1" && (s.status == 1 || s.status == 3)
		}},
	}
	for name, c := range cases {
		var want []string
		for _, s := range all {
			if c.keep(s) {
				want = append(want, s.id)
			}
		}
		if got := read(c.filter); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestStaffReturnsArePagedOldestFirst(t *testing.T) {
	pool := pgPool(t)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	returns := store.NewPostgresReturnRepository(pool, ob)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var all []staffSeed
	for i := range 30 {
		s := staffSeed{
			id: fmt.Sprintf("ret-%02d", i), buyer: fmt.Sprintf("b%d", i%4), seller: fmt.Sprintf("s%d", i%3),
			status: 1, at: base.Add(time.Duration(i/3) * time.Hour),
		}
		if i >= 25 {
			s.status = 2 + i%2
		}
		orderID := "o-" + s.id
		seedOrder(t, pool, orders, staffSeed{id: orderID, buyer: s.buyer, seller: s.seller, status: 3, at: s.at})
		if _, err := returns.CreateReturn(t.Context(), store.OrderReturn{
			ID: s.id, OrderID: orderID, BuyerID: s.buyer, SellerID: s.seller, Reason: "r", RefundAmount: 100, Status: store.ReturnStatus(s.status),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE order_returns SET created_at = $2 WHERE id = $1`, s.id, s.at); err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	slices.SortFunc(all, func(a, b staffSeed) int { return newestFirst(b, a) })

	cases := map[string]struct {
		filter store.StaffReturnsFilter
		keep   func(staffSeed) bool
	}{
		"requested":    {store.StaffReturnsFilter{Statuses: []store.ReturnStatus{1}}, func(s staffSeed) bool { return s.status == 1 }},
		"two statuses": {store.StaffReturnsFilter{Statuses: []store.ReturnStatus{3, 2}}, func(s staffSeed) bool { return s.status != 1 }},
		"all":          {store.StaffReturnsFilter{}, func(staffSeed) bool { return true }},
		"order id":     {store.StaffReturnsFilter{OrderID: "o-ret-07"}, func(s staffSeed) bool { return s.id == "ret-07" }},
		"buyer":        {store.StaffReturnsFilter{BuyerID: "b1"}, func(s staffSeed) bool { return s.buyer == "b1" }},
		"seller and status": {store.StaffReturnsFilter{SellerID: "s2", Statuses: []store.ReturnStatus{1}}, func(s staffSeed) bool {
			return s.seller == "s2" && s.status == 1
		}},
	}
	for name, c := range cases {
		var want, got []string
		for _, s := range all {
			if c.keep(s) {
				want = append(want, s.id)
			}
		}
		f := c.filter
		f.Size = 10
		for {
			rows, next, err := returns.ListStaffReturns(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				got = append(got, r.ID)
			}
			if next == nil || len(got) > len(all) {
				break
			}
			f.Cursor = next
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

type planNode struct {
	Type     string     `json:"Node Type"`
	Relation string     `json:"Relation Name"`
	Rows     float64    `json:"Actual Rows"`
	Plans    []planNode `json:"Plans"`
}

func checkPlan(t *testing.T, name string, n planNode, maxSorted float64) {
	t.Helper()
	if n.Type == "Seq Scan" && (n.Relation == "orders" || n.Relation == "order_returns") {
		t.Errorf("%s: sequential scan of %s", name, n.Relation)
	}
	if strings.Contains(n.Type, "Sort") {
		for _, child := range n.Plans {
			if child.Rows > maxSorted {
				t.Errorf("%s: sorts %v rows", name, child.Rows)
			}
		}
	}
	for _, child := range n.Plans {
		checkPlan(t, name, child, maxSorted)
	}
}

func TestTheStaffListsUseAnIndex(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	returns := store.NewPostgresReturnRepository(pool, ob)
	seedOrder(t, pool, orders, staffSeed{id: "tmpl", buyer: "b0", seller: "s0", status: 1, at: time.Now()})
	if _, err := returns.CreateReturn(t.Context(), store.OrderReturn{ID: "tmpl", OrderID: "tmpl", BuyerID: "b0", SellerID: "s0", Reason: "r", RefundAmount: 1, Status: store.ReturnStatusPending}); err != nil {
		t.Fatal(err)
	}
	const patch = `jsonb_build_object('id', 'g' || g, 'buyer_id', 'b' || (g %% 200), 'seller_id', 's' || (g %% 100), 'status', 1 + g %% 5, 'created_at', now() - make_interval(secs => g)%s)`
	cols := writableColumns(t, pool, "orders")
	for _, q := range []string{
		`INSERT INTO orders (` + cols + `) SELECT ` + cols + ` FROM (SELECT (jsonb_populate_record(o, ` + fmt.Sprintf(patch, "") + `)).* FROM orders o, generate_series(1, 20000) g WHERE o.id = 'tmpl') copy`,
		`INSERT INTO order_returns SELECT (jsonb_populate_record(r, ` + fmt.Sprintf(patch, ", 'order_id', 'g' || g, 'status', 1 + g % 3") + `)).* FROM order_returns r, generate_series(1, 20000) g WHERE r.id = 'tmpl'`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := openPool(t, db.Owner).Exec(t.Context(), `ANALYZE orders, order_returns, order_items`); err != nil {
		t.Fatal(err)
	}

	explain := func(name, query string, args []any) {
		t.Helper()
		var raw []byte
		if err := pool.QueryRow(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+query, args...).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var out []struct {
			Plan planNode `json:"Plan"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		checkPlan(t, name, out[0].Plan, 200)
		if t.Failed() {
			t.Log(name, string(raw))
			t.FailNow()
		}
	}
	for name, f := range map[string]store.StaffOrdersFilter{
		"orders":             {},
		"orders by status":   {Statuses: []store.OrderStatus{3}},
		"orders by statuses": {Statuses: []store.OrderStatus{1, 3}},
		"orders by buyer":    {BuyerID: "b7"},
		"orders by seller":   {SellerID: "s7"},
	} {
		f.Size = 20
		q, args := store.StaffOrdersQuery(f)
		explain(name, q, args)
	}
	for name, f := range map[string]store.StaffReturnsFilter{
		"returns":             {},
		"returns by status":   {Statuses: []store.ReturnStatus{3}},
		"returns by statuses": {Statuses: []store.ReturnStatus{1, 3}},
		"returns by buyer":    {BuyerID: "b7"},
		"returns by seller":   {SellerID: "s7"},
	} {
		f.Size = 20
		q, args := store.StaffReturnsQuery(f)
		explain(name, q, args)
	}
}
