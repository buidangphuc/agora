package store_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

type placerFixture struct {
	placer  store.OrderPlacer
	orders  store.OrderRepository
	sagas   store.SagaRepository
	countFn func(orderIDs ...string) int
}

// newCheckout opens a saga with one RESERVED reservation per listing and returns
// the saga id and the reservation ids.
func newCheckout(ctx context.Context, t *testing.T, sagas store.SagaRepository, listings ...string) (string, []string) {
	t.Helper()
	sg, _, err := sagas.CreateSaga(ctx, store.Saga{BuyerID: "buyer_p"})
	if err != nil {
		t.Fatalf("create saga: %v", err)
	}
	var ids []string
	for _, l := range listings {
		id := uid("res")
		if _, err := sagas.CreateReservation(ctx, store.Reservation{
			ID: id, SagaID: sg.ID, BuyerID: "buyer_p", ListingID: l, Quantity: 1,
			Status: store.ReservationStatusReserved, ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatalf("create reservation: %v", err)
		}
		ids = append(ids, id)
	}
	return sg.ID, ids
}

func order(id, seller string) store.Order {
	return store.Order{
		ID: id, BuyerID: "buyer_p", SellerID: seller, TotalAmount: 10,
		Items: []store.OrderItem{{ListingID: "l-" + seller, Quantity: 1, UnitPrice: 10}},
	}
}

func runPlacerContract(t *testing.T, fx func(t *testing.T) placerFixture) {
	ctx := context.Background()

	t.Run("everything commits together", func(t *testing.T) {
		f := fx(t)
		sagaID, res := newCheckout(ctx, t, f.sagas, "la", "lb")
		oa, ob := uid("ord"), uid("ord")
		got, err := f.placer.PlaceOrders(ctx, sagaID, []store.PlacedOrder{
			{Order: order(oa, "sa"), ReservationIDs: res[:1]},
			{Order: order(ob, "sb"), ReservationIDs: res[1:]},
		})
		if err != nil || len(got) != 2 {
			t.Fatalf("place: %v %d", err, len(got))
		}
		if n := f.countFn(oa, ob); n != 2 {
			t.Fatalf("want 2 orders, got %d", n)
		}
		for i, id := range res {
			r, _ := f.sagas.GetReservation(ctx, id)
			want := []string{oa, ob}[i]
			if r.Status != store.ReservationStatusCommitted || r.OrderID != want {
				t.Fatalf("reservation %s: %+v, want COMMITTED to %s", id, r, want)
			}
		}
		all, _ := f.sagas.ListReservationsBySaga(ctx, sagaID)
		if len(all) != 2 {
			t.Fatalf("want 2 reservations, got %d", len(all))
		}
		if o, err := f.orders.GetOrder(ctx, oa); err != nil || len(o.Items) != 1 || o.Status != store.OrderStatusPending {
			t.Fatalf("order a: %v %+v", err, o)
		}
	})

	t.Run("a failed binding leaves zero orders", func(t *testing.T) {
		f := fx(t)
		sagaID, res := newCheckout(ctx, t, f.sagas, "la")
		oa, ob := uid("ord"), uid("ord")
		_, err := f.placer.PlaceOrders(ctx, sagaID, []store.PlacedOrder{
			{Order: order(oa, "sa"), ReservationIDs: res},
			{Order: order(ob, "sb"), ReservationIDs: []string{uid("missing")}},
		})
		if !errors.Is(err, store.ErrReservationLost) {
			t.Fatalf("want ErrReservationLost, got %v", err)
		}
		if n := f.countFn(oa, ob); n != 0 {
			t.Fatalf("want 0 orders after a failed binding, got %d", n)
		}
		if r, _ := f.sagas.GetReservation(ctx, res[0]); r.Status != store.ReservationStatusReserved || r.OrderID != "" {
			t.Fatalf("first binding must roll back: %+v", r)
		}
	})

	t.Run("a released reservation rolls everything back", func(t *testing.T) {
		f := fx(t)
		sagaID, res := newCheckout(ctx, t, f.sagas, "la", "lb")
		if err := f.sagas.UpdateReservationStatus(ctx, res[1], store.ReservationStatusReleased); err != nil {
			t.Fatal(err)
		}
		oa := uid("ord")
		_, err := f.placer.PlaceOrders(ctx, sagaID, []store.PlacedOrder{{Order: order(oa, "sa"), ReservationIDs: res}})
		if !errors.Is(err, store.ErrReservationLost) {
			t.Fatalf("want ErrReservationLost, got %v", err)
		}
		if n := f.countFn(oa); n != 0 {
			t.Fatalf("want 0 orders, got %d", n)
		}
	})

	t.Run("a saga no longer pending refuses placement", func(t *testing.T) {
		f := fx(t)
		sagaID, res := newCheckout(ctx, t, f.sagas, "la")
		if err := f.sagas.UpdateSagaStatus(ctx, sagaID, store.SagaStatusCompensated); err != nil {
			t.Fatal(err)
		}
		oa := uid("ord")
		if _, err := f.placer.PlaceOrders(ctx, sagaID, []store.PlacedOrder{{Order: order(oa, "sa"), ReservationIDs: res}}); !errors.Is(err, store.ErrReservationLost) {
			t.Fatalf("want ErrReservationLost, got %v", err)
		}
		if n := f.countFn(oa); n != 0 {
			t.Fatalf("want 0 orders, got %d", n)
		}
	})
}

func TestOrderPlacer_InMemory(t *testing.T) {
	runPlacerContract(t, func(*testing.T) placerFixture {
		orders := fake.NewInMemoryOrderRepository()
		sagas := fake.NewInMemorySagaRepository()
		return placerFixture{
			placer: fake.NewInMemoryOrderPlacer(orders, sagas), orders: orders, sagas: sagas,
			countFn: func(ids ...string) int {
				n := 0
				for _, id := range ids {
					if _, err := orders.GetOrder(context.Background(), id); err == nil {
						n++
					}
				}
				return n
			},
		}
	})
}

func TestOrderPlacer_Postgres(t *testing.T) {
	pool := pgPool(t)
	runPlacerContract(t, func(t *testing.T) placerFixture {
		orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
		return placerFixture{
			placer: orders, orders: orders, sagas: store.NewPostgresSagaRepository(pool),
			countFn: func(ids ...string) int { return countOrders(t, pool, ids...) },
		}
	})
}

func countOrders(t *testing.T, pool *pgxpool.Pool, ids ...string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM orders WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	var items int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM order_items WHERE order_id = ANY($1)`, ids).Scan(&items); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if n == 0 && items != 0 {
		t.Fatalf("orphan order items: %d", items)
	}
	return n
}

func TestAPlacementKeepsTheValueOfItsLines(t *testing.T) {
	ctx := t.Context()
	pool := pgPool(t)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	sagas := store.NewPostgresSagaRepository(pool)
	rng := rand.New(rand.NewPCG(13, 13))

	for range 50 {
		listings := make([]string, 1+rng.IntN(4))
		for i := range listings {
			listings[i] = uid("l")
		}
		sagaID, reservations := newCheckout(ctx, t, sagas, listings...)
		in := store.Order{BuyerID: "buyer_p", SellerID: uid("s"), ShippingFee: rng.Int64N(40000)}
		var goods int64
		for i, listing := range listings {
			item := store.OrderItem{ListingID: listing, Quantity: 1 + rng.Int32N(3), UnitPrice: 1 + rng.Int64N(200000), ReservationID: reservations[i]}
			net := item.UnitPrice * int64(item.Quantity)
			if rng.IntN(2) == 0 {
				item.BundleID, item.BundleDiscount = "bundle", rng.Int64N(net)
				net -= item.BundleDiscount
			}
			goods += net
			in.Items = append(in.Items, item)
		}
		in.ItemsSubtotal = goods
		in.PlatformDiscountAmount = rng.Int64N(goods/2 + 1)
		in.DiscountAmount = in.PlatformDiscountAmount + rng.Int64N(goods/3+1)
		due := goods + in.ShippingFee - in.DiscountAmount
		in.XuAmount = rng.Int64N(due/2 + 1)
		in.TotalAmount = due - in.XuAmount

		placed, err := store.NewPostgresOrderRepository(pool, ob).PlaceOrders(ctx, sagaID, []store.PlacedOrder{{Order: in, ReservationIDs: reservations}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := orders.GetOrder(ctx, placed[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for i, item := range got.Items {
			sum += item.GoodsValue
			if item.ListingID != listings[i] || item.ReservationID != reservations[i] {
				t.Fatalf("line %d is %s with reservation %q, want %s with %q", i, item.ListingID, item.ReservationID, listings[i], reservations[i])
			}
		}
		if sum != got.GoodsPaid {
			t.Fatalf("the lines of %+v sum to %d, goods paid %d", got.Items, sum, got.GoodsPaid)
		}
		var places string
		if err := pool.QueryRow(ctx, `SELECT string_agg(position::text, ',' ORDER BY position) FROM order_items WHERE order_id = $1`, got.ID).Scan(&places); err != nil {
			t.Fatal(err)
		}
		if want := "1,2,3,4"[:2*len(listings)-1]; places != want {
			t.Fatalf("places %q, want %q", places, want)
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	short := order(uid("ord"), uid("s"))
	short.ShippingAddress, short.Items[0].GoodsValue = nil, short.TotalAmount-1
	if err := store.InsertOrderTx(ctx, tx, &short, nil); err == nil {
		t.Fatal("line values 1 short of the goods were kept")
	}

	id := uid("ord")
	if _, err := orders.CreateOrder(ctx, store.Order{ID: id, BuyerID: "buyer_p", SellerID: uid("s"), TotalAmount: 100}); err == nil {
		t.Fatal("an order whose line values do not sum to its goods was kept")
	}
	if n := countOrders(t, pool, id); n != 0 {
		t.Fatalf("the refused order left %d rows", n)
	}
}
