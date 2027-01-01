package app_test

import (
	"context"
	"slices"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestRunReportsTheParcelEventMeasures(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(previous) })
	r := start(t, orderSettings(testkit.FreePort(t), migratedURL(t), deadBroker))
	waitServing(t, r)

	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			names = append(names, m.Name)
		}
	}
	for _, want := range []string{"order.parcel_events_refused", "order.parcel_event_age"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is not reported by the running service; got %v", want, names)
		}
	}
}
