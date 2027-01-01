package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var openHoldsSQL = fmt.Sprintf(`SELECT count(*) FILTER (WHERE opened_at <= now() - interval '%d seconds'),
		count(*) FILTER (WHERE confirmed_at IS NULL AND opened_at <= now() - interval '%d seconds')
	FROM order_dispute_holds WHERE closed_at IS NULL`, int64(DisputeLate/time.Second), int64(HoldUnconfirmedLate/time.Second))

func RegisterDisputeHoldMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	gauge, err := meter.Int64ObservableGauge("order.dispute_holds", metric.WithUnit("{row}"),
		metric.WithDescription("Open dispute holds that are too old or were never announced"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		var old, unconfirmed int64
		if err := pool.QueryRow(ctx, openHoldsSQL).Scan(&old, &unconfirmed); err != nil {
			slog.WarnContext(ctx, "dispute holds gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(gauge, old, metric.WithAttributes(attribute.String("state", "old")))
		o.ObserveInt64(gauge, unconfirmed, metric.WithAttributes(attribute.String("state", "unconfirmed")))
		return nil
	}, gauge)
}
