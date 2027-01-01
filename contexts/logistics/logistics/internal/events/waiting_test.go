package events_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

type switching struct{ err error }

func (s *switching) Create(context.Context, string, parcel.Parcel) (bool, error) {
	return s.err == nil, s.err
}

type blocked struct{}

func (blocked) Create(ctx context.Context, _ string, _ parcel.Parcel) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

func waitingAge(t *testing.T, reader sdkmetric.Reader) float64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if d, ok := m.Data.(metricdata.Gauge[float64]); ok && m.Name == "logistics.parcel_event_age" && m.Unit == "s" && len(d.DataPoints) == 1 {
				return d.DataPoints[0].Value
			}
		}
	}
	return -1
}

func measuredConsumer(t *testing.T, creator events.ParcelCreator) (*events.OrderConsumer, sdkmetric.Reader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	c := events.NewOrderConsumer(creator, slog.New(slog.DiscardHandler))
	registration, err := c.RegisterMetrics(provider.Meter("logistics/events"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	return c, reader
}

func minuteOld(rec consume.Record) consume.Record {
	rec.Timestamp = time.Now().Add(-time.Minute)
	return rec
}

func TestAWaitingShippedOrderIsMeasured(t *testing.T) {
	store := &switching{}
	c, reader := measuredConsumer(t, store)
	good := minuteOld(record(t, shippedType, shipped()))
	want := func(when string, waiting bool) {
		t.Helper()
		if age := waitingAge(t, reader); (waiting && age < 60) || (!waiting && age != 0) {
			t.Fatalf("%s: age %v, want waiting %v", when, age, waiting)
		}
	}
	outage := func() {
		store.err = errors.New("database is down")
		_ = c.Handle(context.Background(), good)
		want("during an outage", true)
	}

	want("at start", false)

	outage()
	store.err = nil
	_ = c.Handle(context.Background(), good)
	want("after it", false)

	outage()
	store.err = parcel.ErrCodeTaken
	_ = c.Handle(context.Background(), good)
	want("after a refusal by the store", false)

	outage()
	_ = c.Handle(context.Background(), minuteOld(consume.Record{Value: []byte("\xff\xff")}))
	want("after an unreadable record", false)
}

type panickingLater struct{ calls int }

func (p *panickingLater) Create(context.Context, string, parcel.Parcel) (bool, error) {
	p.calls++
	if p.calls > 1 {
		panic("boom")
	}
	return false, errors.New("database is down")
}

func TestAPanicEndsTheWaitOfAShippedOrder(t *testing.T) {
	c, reader := measuredConsumer(t, &panickingLater{})
	rec := minuteOld(record(t, shippedType, shipped()))
	_ = c.Handle(context.Background(), rec)

	func() {
		defer func() {
			if v := recover(); v != "boom" {
				t.Fatalf("recovered %v, want the panic of the store", v)
			}
		}()
		_ = c.Handle(context.Background(), rec)
	}()

	if age := waitingAge(t, reader); age != 0 {
		t.Fatalf("age %v, want 0", age)
	}
}

func TestABlockedShippedOrderIsGivenUpAndMeasured(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, reader := measuredConsumer(t, blocked{})
		rec := minuteOld(record(t, shippedType, shipped()))
		start := time.Now()

		err := c.Handle(context.Background(), rec)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want the deadline", err)
		}
		if took := time.Since(start); took != 30*time.Second {
			t.Fatalf("gave up after %v, want 30s", took)
		}
		if age := waitingAge(t, reader); age < 60 {
			t.Fatalf("age %v, want the age of the waiting event", age)
		}
	})
}
