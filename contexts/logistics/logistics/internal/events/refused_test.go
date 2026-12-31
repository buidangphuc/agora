package events_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

type panicking struct{}

func (panicking) Create(context.Context, string, parcel.Parcel) (bool, error) { panic("boom") }

type answering struct{ err error }

func (a answering) Create(context.Context, string, parcel.Parcel) (bool, error) {
	return a.err == nil, a.err
}

func refusedCount(t *testing.T, reader sdkmetric.Reader) int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "logistics.parcel_events_refused" && len(sum.DataPoints) == 1 {
				return sum.DataPoints[0].Value
			}
		}
	}
	return -1
}

func TestARefusedShippedOrderIsCounted(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	logger := slog.New(slog.DiscardHandler)
	handle := func(creator events.ParcelCreator, rec consume.Record) {
		_ = events.NewOrderConsumer(creator, logger).Handle(context.Background(), rec)
	}

	events.NewOrderConsumer(answering{}, logger).ReportRefusals(context.Background())
	if n := refusedCount(t, reader); n != 0 {
		t.Fatalf("refused at start = %d, want a series at 0", n)
	}

	handle(answering{}, record(t, shippedType, shipped()))
	handle(answering{}, record(t, "platform.order.v1.OrderPlaced", &orderv1.OrderPlaced{OrderId: "o-1"}))
	handle(answering{err: errors.New("database is down")}, record(t, shippedType, shipped()))
	if n := refusedCount(t, reader); n != 0 {
		t.Fatalf("refused = %d after a parcel, another event and an outage, want 0", n)
	}

	half := shipped()
	half.ShopId = ""
	handle(answering{}, record(t, shippedType, half))
	handle(answering{}, consume.Record{Value: []byte("\xff\xff")})
	handle(answering{err: parcel.ErrCodeTaken}, record(t, shippedType, shipped()))
	handle(answering{err: &pgconn.PgError{Code: "23514"}}, record(t, shippedType, shipped()))
	handle(answering{err: &pgconn.PgError{Code: "54000"}}, record(t, shippedType, shipped()))
	if n := refusedCount(t, reader); n != 5 {
		t.Fatalf("refused = %d, want 5", n)
	}

	func() {
		defer func() {
			if v := recover(); v != "boom" {
				t.Fatalf("recovered %v, want the panic of the store", v)
			}
		}()
		handle(panicking{}, record(t, shippedType, shipped()))
	}()
	if n := refusedCount(t, reader); n != 6 {
		t.Fatalf("refused = %d after a panic, want 6", n)
	}
}
