package store_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"
	"github.com/buidangphuc/team-order/internal/store"
)

const orderTopic = "order.events"

func newRelayer(t *testing.T, pool *pgxpool.Pool, pub outbox.Publisher) *outbox.Relayer {
	t.Helper()
	rl, err := outbox.NewRelayer(newOutbox(t, pool), pub, outbox.RelayerOptions{
		Topic:       orderTopic,
		BaseBackoff: time.Millisecond,
		MaxBackoff:  time.Millisecond,
	})
	if err != nil {
		t.Fatalf("relayer: %v", err)
	}
	return rl
}

func drain(t *testing.T, rl *outbox.Relayer) {
	t.Helper()
	for i := 0; i < 20; i++ {
		rep, err := rl.RelayOnce(t.Context())
		if err != nil {
			t.Fatalf("relay pass: %v", err)
		}
		if rep.Claimed == 0 {
			return
		}
	}
	t.Fatal("relayer still claiming rows after 20 passes")
}

func eventIDs(recs []testkit.Record) []string {
	var out []string
	for _, r := range recs {
		for _, h := range r.Headers {
			if h.Key == kafkax.HeaderEventID {
				out = append(out, string(h.Value))
			}
		}
	}
	return out
}

func newPaidFixture(t *testing.T, pool *pgxpool.Pool, build store.PaidOutboxBuilder) (store.OrderRepository, store.Order) {
	t.Helper()
	repo := store.NewPostgresOrderRepository(pool, newOutbox(t, pool), store.WithPaidOutbox(build))
	o, err := repo.CreateOrder(t.Context(), store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 10, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l1", Quantity: 1, UnitPrice: 10}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	return repo, o
}

func outboxRows(t *testing.T, pool *pgxpool.Pool, orderID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1`, orderID).Scan(&n); err != nil {
		t.Fatalf("count outbox rows: %v", err)
	}
	return n
}

// Scenario: A paid transition writes its outbox row in the same transaction
func TestPaidTransitionWritesOutboxRow(t *testing.T) {
	pool := pgPool(t)
	repo, o := newPaidFixture(t, pool, BuildPaidOutboxRow)
	pending := []store.OrderStatus{store.OrderStatusPending}

	got, err := repo.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, pending, "")
	if err != nil {
		t.Fatalf("pay: %v", err)
	}
	if got.Status != store.OrderStatusPaid {
		t.Fatalf("status = %v, want PAID", got.Status)
	}
	read, err := repo.GetOrder(t.Context(), o.ID)
	if err != nil || read.Status != store.OrderStatusPaid {
		t.Fatalf("stored order = %+v err=%v, want PAID", read, err)
	}

	var n int
	if err := pool.QueryRow(t.Context(),
		`SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2 AND status = 'pending' AND seq IS NOT NULL`,
		o.ID, OrderPaidEventType).Scan(&n); err != nil || n != 1 {
		t.Fatalf("pending OrderPaidEvent rows for the order = %d err=%v, want exactly 1", n, err)
	}
	if total := outboxRows(t, pool, o.ID); total != 1 {
		t.Fatalf("outbox rows for the order = %d, want 1", total)
	}

	rec := testkit.NewRecorder()
	drain(t, newRelayer(t, pool, rec))
	recs := rec.Records()
	if len(recs) != 1 || recs[0].Topic != orderTopic || string(recs[0].Key) != o.ID {
		t.Fatalf("published = %+v, want one record on %s keyed by the order id", recs, orderTopic)
	}

	if _, err := repo.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, pending, ""); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("second pay: want ErrStatusConflict, got %v", err)
	}
	if total := outboxRows(t, pool, o.ID); total != 1 {
		t.Fatalf("outbox rows after a refused re-pay = %d, want 1", total)
	}
}

// Scenario: A failing enqueue rolls the transition back
func TestPaidTransitionRollsBackWhenOutboxFails(t *testing.T) {
	pool := pgPool(t)
	repo, o := newPaidFixture(t, pool, func(o store.Order) (outbox.Row, error) {
		return outbox.Row{AggregateType: "Order", AggregateID: o.ID, EventType: OrderPaidEventType, Payload: []byte("env")}, nil
	})

	_, err := repo.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, "")
	if err == nil {
		t.Fatal("pay must fail when the outbox insert is rejected")
	}
	got, gerr := repo.GetOrder(t.Context(), o.ID)
	if gerr != nil {
		t.Fatalf("get order: %v", gerr)
	}
	if got.Status != store.OrderStatusPending || got.PaidAt != nil {
		t.Fatalf("order = %+v, want PENDING and unpaid after the rollback", got)
	}
	if n := outboxRows(t, pool, o.ID); n != 0 {
		t.Fatalf("outbox rows = %d, want 0 after the rollback", n)
	}
}

// Scenario: The outbox table has the SDK indexes and sequence
func TestOutboxTableHasSDKIndexesAndSequence(t *testing.T) {
	pool := pgPool(t)
	have := map[string]bool{}
	rows, err := pool.Query(t.Context(), `SELECT indexname FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'order_outbox_events'`)
	if err != nil {
		t.Fatalf("indexes: %v", err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan: %v", err)
		}
		have[n] = true
	}
	rows.Close()
	for _, want := range []string{"order_outbox_events_status_idx", "order_outbox_events_agg_idx", "order_outbox_events_pending_idx"} {
		if !have[want] {
			t.Errorf("index %s missing (have %v)", want, have)
		}
	}
	for _, gone := range []string{"order_outbox_events_claim_idx", "idx_order_outbox_claim"} {
		if have[gone] {
			t.Errorf("index %s must not exist (have %v)", gone, have)
		}
	}
	var nullable, def string
	if err := pool.QueryRow(t.Context(), `SELECT is_nullable, COALESCE(column_default, '') FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'order_outbox_events' AND column_name = 'seq'`).Scan(&nullable, &def); err != nil {
		t.Fatalf("seq column: %v", err)
	}
	if nullable != "NO" || !strings.HasPrefix(def, "nextval(") {
		t.Fatalf("seq nullable=%s default=%q, want NOT NULL with a nextval default", nullable, def)
	}
}

// Scenario: The same event id is independent per consumer
func TestProcessedEventsKeyIsPerConsumer(t *testing.T) {
	pool := pgPool(t)
	dedupe, err := consume.NewDedupe("processed_events")
	if err != nil {
		t.Fatalf("dedupe: %v", err)
	}
	ctx := t.Context()

	if dup, err := dedupe.Seen(ctx, pool, "team-order.payment", "e-1"); err != nil || dup {
		t.Fatalf("first Seen = dup %v err %v, want a fresh insert", dup, err)
	}
	if done, err := dedupe.Processed(ctx, pool, "team-order.dispute", "e-1"); err != nil || done {
		t.Fatalf("dispute Processed(e-1) = %v err %v, want not processed", done, err)
	}
	if done, err := dedupe.Processed(ctx, pool, "team-order.payment", "e-1"); err != nil || !done {
		t.Fatalf("payment Processed(e-1) = %v err %v, want processed", done, err)
	}
	if dup, err := dedupe.Seen(ctx, pool, "team-order.dispute", "e-1"); err != nil || dup {
		t.Fatalf("dispute Seen(e-1) = dup %v err %v, want its own insert", dup, err)
	}
	if dup, err := dedupe.Seen(ctx, pool, "team-order.payment", "e-1"); err != nil || !dup {
		t.Fatalf("payment Seen(e-1) again = dup %v err %v, want a duplicate", dup, err)
	}
}
