package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type orderFactsSink struct {
	app.Sink

	dieAfterWrite bool
	want          int
	mu            sync.Mutex
	written       map[string]bool
	done          chan struct{}
}

func (s *orderFactsSink) WriteOrderFacts(ctx context.Context, facts []*warehouse.OrderFactRecord) error {
	if err := s.Sink.WriteOrderFacts(ctx, facts); err != nil {
		return err
	}
	s.mu.Lock()
	for _, f := range facts {
		s.written[f.EventID] = true
	}
	if len(s.written) >= s.want && s.done != nil {
		close(s.done)
		s.done = nil
	}
	s.mu.Unlock()
	if s.dieAfterWrite {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func useOrderFactsSink(t *testing.T, dieAfterWrite bool, want int) (written <-chan struct{}) {
	t.Helper()
	done := make(chan struct{})
	app.SetHooks(t, app.Hooks{WrapSink: func(s app.Sink) app.Sink {
		return &orderFactsSink{Sink: s, dieAfterWrite: dieAfterWrite, want: want, written: map[string]bool{}, done: done}
	}})
	return done
}

func paidOrderRecord(t *testing.T, id string, lines ...*orderv1.OrderLineItemFact) *kgo.Record {
	t.Helper()
	payload := marshal(t, &orderv1.OrderPaidEvent{OrderId: id, BuyerId: "buyer-1", Items: lines, Currency: "VND"})
	return &kgo.Record{Key: []byte(id), Value: envelope(t, "evt-"+id, events.OrderPaidEventType, "buyer-1", payload)}
}

func TestPaidOrdersAreStoredOnceWhenTheWorkerDiesBeforeTheOffsetCommit(t *testing.T) {
	const written = 60 * time.Second
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	line := func(listing string, quantity int32, price int64) *orderv1.OrderLineItemFact {
		return &orderv1.OrderLineItemFact{ListingId: listing, SellerId: "seller-1", Quantity: quantity, UnitPrice: price}
	}
	produce(t, brokers, s.Kafka.OrderTopic,
		paidOrderRecord(t, "o-1", line("l-1", 2, 150000), line("l-2", 1, 50000)),
		paidOrderRecord(t, "o-2", line("l-1", 1, 150000), line("l-1", 1, 150000)),
	)
	await := func(what string, done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		case <-time.After(written):
			t.Fatalf("%s: the order lines did not reach the warehouse", what)
		}
	}

	done := useOrderFactsSink(t, true, 2)
	first := startProc(t, app.RunConsumer, s)
	await("first run", done)
	first.cancel()
	_ = first.result(t, 30*time.Second)

	done = useOrderFactsSink(t, false, 4)
	second := startProc(t, app.RunConsumer, s)
	await("second run", done)
	second.stopAndWait(t)
	assert.EqualValues(t, 2, committedOffset(t, brokers, s.Kafka.ConsumerGroup, s.Kafka.OrderTopic))

	saleDay := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	w, err := duckdb.Open(context.Background(), s.Warehouse.DuckDBPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = w.Close() })
	var rows int
	require.NoError(t, w.DB().QueryRow("SELECT count(*) FROM order_facts").Scan(&rows))
	assert.Equal(t, 4, rows)
	got, err := query.NewDuckDBRepository(w.DB()).RevenueBreakdown(context.Background(), "seller-1", saleDay, saleDay.AddDate(0, 0, 1), 10)
	require.NoError(t, err)
	require.Len(t, got.Days, 1)
	assert.EqualValues(t, 650000, got.Days[0].Revenue)
	assert.EqualValues(t, 2, got.Days[0].OrderCount)
}
