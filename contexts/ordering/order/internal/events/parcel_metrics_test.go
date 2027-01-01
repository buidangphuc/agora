package events_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
)

type panickingEnds struct{ *parcelFake }

func (panickingEnds) MarkDelivered(context.Context, string, string, time.Time) (bool, error) {
	panic("boom")
}

func parcelMeasures(t *testing.T, reader sdkmetric.Reader) (refused int64, age float64) {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	refused, age = -1, -1
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch d := m.Data.(type) {
			case metricdata.Sum[int64]:
				if m.Name == "order.parcel_events_refused" && len(d.DataPoints) == 1 {
					refused = d.DataPoints[0].Value
				}
			case metricdata.Gauge[float64]:
				if m.Name == "order.parcel_event_age" && m.Unit == "s" && len(d.DataPoints) == 1 {
					age = d.DataPoints[0].Value
				}
			}
		}
	}
	return refused, age
}

func TestRefusedAndWaitingParcelEventsAreMeasured(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(provider)
	f, ledger := newParcelFake(shippedOrder("o-1")), &memoryLedger{}
	h := events.NewParcelHandler(f, f, ledger, slog.New(slog.DiscardHandler))
	h.ReportRefusals(context.Background())
	registration, err := h.RegisterMetrics(provider.Meter("order/parcels"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	want := func(when string, refused int64, waiting bool) {
		t.Helper()
		n, age := parcelMeasures(t, reader)
		if n != refused || (waiting && age < 60) || (!waiting && age != 0) {
			t.Fatalf("%s: refused %d, age %v; want %d and waiting %v", when, n, age, refused, waiting)
		}
	}
	old := func(rec consume.Record) consume.Record {
		rec.Timestamp = time.Now().Add(-time.Minute)
		return rec
	}
	delivered := old(parcelRecord(t, "evt-1", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)))

	want("at start", 0, false)

	f.getFails = 1
	_ = h.Handle(context.Background(), delivered)
	want("during an outage", 0, true)

	_ = h.Handle(context.Background(), delivered)
	want("after it", 0, false)

	f.getFails = 1
	_ = h.Handle(context.Background(), old(parcelRecord(t, "evt-2", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED))))
	_ = h.Handle(context.Background(), old(consume.Record{Value: []byte{0xff, 0xff}}))
	want("after a refusal", 1, false)

	func() {
		defer func() {
			if v := recover(); v != "boom" {
				t.Fatalf("recovered %v, want the panic of the store", v)
			}
		}()
		orders := newParcelFake(shippedOrder("o-1"))
		p := events.NewParcelHandler(panickingEnds{orders}, orders, &memoryLedger{}, slog.New(slog.DiscardHandler))
		_ = p.Handle(context.Background(), delivered)
	}()
	want("after a panic", 2, false)
}
