package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const onlineMethod = int32(momo)

var lateNow = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

func newLateRepo(t *testing.T, build store.ShipReminderOutboxBuilder) (*pgxpool.Pool, *store.PostgresOrderRepository) {
	t.Helper()
	pool := pgPool(t)
	return pool, store.NewPostgresOrderRepository(pool, newOutbox(t, pool), store.WithShipReminderOutbox(build))
}

func addShippable(t *testing.T, repo store.OrderRepository, id, seller string, status store.OrderStatus, method int32, shipBy *time.Time) {
	t.Helper()
	if _, err := repo.CreateOrder(context.Background(), store.Order{
		ID: id, BuyerID: "b", SellerID: seller, Status: status, PaymentMethod: method, TotalAmount: 10, ShipBy: shipBy,
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 10}},
	}); err != nil {
		t.Fatal(err)
	}
}

func lateIDs(t *testing.T, repo store.OrderRepository, limit int) []string {
	t.Helper()
	got, err := repo.FindLateShipments(context.Background(), lateNow, limit)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for _, o := range got {
		ids = append(ids, o.ID)
	}
	return ids
}

func shipReminders(t *testing.T, pool *pgxpool.Pool) []*orderv1.OrderShipReminder {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT payload FROM order_outbox_events WHERE event_type = $1 ORDER BY seq`, events.OrderShipReminderEventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []*orderv1.OrderShipReminder
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(payload, &env); err != nil {
			t.Fatal(err)
		}
		ev := &orderv1.OrderShipReminder{}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOnlyUnshippedOrdersOfActiveSellersAreLate(t *testing.T) {
	pool, pg := newLateRepo(t, events.BuildShipReminderOutboxRow)
	for name, repo := range map[string]sellerBanRepo{"postgres": pg, "fake": fake.NewInMemoryOrderRepository()} {
		t.Run(name, func(t *testing.T) {
			hours := func(n int) *time.Time {
				at := lateNow.Add(time.Duration(n) * time.Hour)
				return &at
			}
			now := lateNow
			addShippable(t, repo, "paid", "s1", store.OrderStatusPaid, onlineMethod, hours(-1))
			addShippable(t, repo, "cod", "s1", store.OrderStatusPending, store.CodPaymentMethod, hours(-3))
			addShippable(t, repo, "cod-legacy", "s1", store.OrderStatusPending, 0, hours(-2))

			addShippable(t, repo, "due-now", "s1", store.OrderStatusPaid, onlineMethod, &now)
			addShippable(t, repo, "early", "s1", store.OrderStatusPaid, onlineMethod, hours(1))
			addShippable(t, repo, "no-date", "s1", store.OrderStatusPaid, onlineMethod, nil)
			addShippable(t, repo, "unpaid", "s1", store.OrderStatusPending, onlineMethod, hours(-1))
			addShippable(t, repo, "shipped", "s1", store.OrderStatusShipped, onlineMethod, hours(-1))
			addShippable(t, repo, "completed", "s1", store.OrderStatusCompleted, onlineMethod, hours(-1))
			addShippable(t, repo, "cancelled", "s1", store.OrderStatusCancelled, onlineMethod, hours(-1))
			addShippable(t, repo, "banned", "s2", store.OrderStatusPaid, onlineMethod, hours(-1))
			setBan(t, repo, "s2", true, lateNow)

			if got, want := lateIDs(t, repo, 100), []string{"cod", "cod-legacy", "paid"}; !slices.Equal(got, want) {
				t.Fatalf("late orders = %v, want %v", got, want)
			}
			for _, id := range []string{"due-now", "early", "no-date", "unpaid", "shipped", "completed", "cancelled", "banned"} {
				if _, err := repo.MarkShipReminderSent(context.Background(), id, lateNow); !errors.Is(err, store.ErrStatusConflict) {
					t.Errorf("stamp of %s: %v, want a status conflict", id, err)
				}
			}
			if _, err := repo.MarkShipReminderSent(context.Background(), "missing", lateNow); !errors.Is(err, store.ErrOrderNotFound) {
				t.Errorf("stamp of an unknown order: %v, want not found", err)
			}
		})
	}
	if got := shipReminders(t, pool); len(got) != 0 {
		t.Fatalf("reminders = %v, want none", got)
	}
}

func TestALateOrderIsStampedOnceAndOtherwiseUnchanged(t *testing.T) {
	pool, pg := newLateRepo(t, events.BuildShipReminderOutboxRow)
	shipBy := lateNow.Add(-time.Hour)
	for name, repo := range map[string]store.OrderRepository{"postgres": pg, "fake": fake.NewInMemoryOrderRepository()} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			addShippable(t, repo, "late", "s1", store.OrderStatusPaid, onlineMethod, &shipBy)
			before, err := repo.GetOrder(ctx, "late")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := repo.MarkShipReminderSent(ctx, "late", lateNow); err != nil {
				t.Fatal(err)
			}
			after, err := repo.GetOrder(ctx, "late")
			if err != nil {
				t.Fatal(err)
			}
			if after.ShipReminderSentAt == nil || !after.ShipReminderSentAt.Equal(lateNow) {
				t.Fatalf("stamp = %v, want %v", after.ShipReminderSentAt, lateNow)
			}
			if after.Status != before.Status || !after.UpdatedAt.Equal(before.UpdatedAt) || !after.ShipBy.Equal(shipBy) {
				t.Fatalf("order changed from %+v to %+v", before, after)
			}
			if _, err := repo.MarkShipReminderSent(ctx, "late", lateNow.Add(time.Hour)); !errors.Is(err, store.ErrStatusConflict) {
				t.Fatalf("second stamp: %v, want a status conflict", err)
			}
			if got := lateIDs(t, repo, 100); len(got) != 0 {
				t.Fatalf("late orders after the stamp = %v, want none", got)
			}
		})
	}
	got := shipReminders(t, pool)
	if len(got) != 1 || got[0].GetOrderId() != "late" || got[0].GetSellerId() != "s1" || !got[0].GetShipBy().AsTime().Equal(shipBy) {
		t.Fatalf("reminders = %v, want one for the late order of s1", got)
	}
}

func TestConcurrentShipRemindersHaveOneWinner(t *testing.T) {
	pool, repo := newLateRepo(t, events.BuildShipReminderOutboxRow)
	shipBy := lateNow.Add(-time.Hour)
	addShippable(t, repo, "late", "s1", store.OrderStatusPaid, onlineMethod, &shipBy)

	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = repo.MarkShipReminderSent(context.Background(), "late", lateNow) })
	}
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
		} else if !errors.Is(err, store.ErrStatusConflict) {
			t.Errorf("replica: %v, want a win or a status conflict", err)
		}
	}
	if n := len(shipReminders(t, pool)); wins != 1 || n != 1 {
		t.Fatalf("winners = %d and reminders = %d, want 1 and 1", wins, n)
	}
}

func TestAnOrderShippedAfterTheReadGetsNoReminder(t *testing.T) {
	pool, repo := newLateRepo(t, events.BuildShipReminderOutboxRow)
	shipBy := lateNow.Add(-time.Hour)
	addShippable(t, repo, "late", "s1", store.OrderStatusPaid, onlineMethod, &shipBy)
	if got := lateIDs(t, repo, 100); len(got) != 1 {
		t.Fatalf("late orders = %v, want one", got)
	}
	mustMove(t, repo, "late", store.OrderStatusShipped, store.OrderStatusPaid)

	if _, err := repo.MarkShipReminderSent(context.Background(), "late", lateNow); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("stamp: %v, want a status conflict", err)
	}
	if got := shipReminders(t, pool); len(got) != 0 {
		t.Fatalf("reminders = %v, want none", got)
	}
}

func TestAFailedShipReminderEventLeavesNoStamp(t *testing.T) {
	_, repo := newLateRepo(t, func(store.Order) (outbox.Row, error) { return outbox.Row{}, errors.New("no row") })
	shipBy := lateNow.Add(-time.Hour)
	addShippable(t, repo, "late", "s1", store.OrderStatusPaid, onlineMethod, &shipBy)

	if _, err := repo.MarkShipReminderSent(context.Background(), "late", lateNow); err == nil {
		t.Fatal("the stamp must fail with its event")
	}
	if got := lateIDs(t, repo, 100); !slices.Equal(got, []string{"late"}) {
		t.Fatalf("late orders = %v, want the order still due", got)
	}
}

func TestLateShipmentsAreReadInBatches(t *testing.T) {
	_, pg := newLateRepo(t, events.BuildShipReminderOutboxRow)
	for name, repo := range map[string]store.OrderRepository{"postgres": pg, "fake": fake.NewInMemoryOrderRepository()} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for i := range 105 {
				id := fmt.Sprintf("o-%03d", i)
				shipBy := lateNow.Add(time.Duration(i-200) * time.Minute)
				addShippable(t, repo, id, "s1", store.OrderStatusPaid, onlineMethod, &shipBy)
				want = append(want, id)
			}
			first := lateIDs(t, repo, 100)
			if !slices.Equal(first, want[:100]) {
				t.Fatalf("first batch = %v", first)
			}
			for _, id := range first {
				if _, err := repo.MarkShipReminderSent(context.Background(), id, lateNow); err != nil {
					t.Fatal(err)
				}
			}
			if rest := lateIDs(t, repo, 100); !slices.Equal(rest, want[100:]) {
				t.Fatalf("second batch = %v, want %v", rest, want[100:])
			}
		})
	}
}
