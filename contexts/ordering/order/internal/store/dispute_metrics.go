package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
)

var openHoldsSQL = "SELECT 1"

func RegisterDisputeHoldMetrics(meter metric.Meter, _ *pgxpool.Pool) (metric.Registration, error) {
	gauge, err := meter.Int64ObservableGauge("order.dispute_holds")
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(context.Context, metric.Observer) error { return nil }, gauge)
}
