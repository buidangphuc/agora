package store

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func RegisterOwedXuMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	owed, err := meter.Int64ObservableGauge("order.xu_owed", metric.WithUnit("{row}"),
		metric.WithDescription("Cancelled orders and valued returns whose xu wait to go back for more than an hour"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		var orders, returns int64
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM orders WHERE xu_release_owed AND updated_at < now() - interval '1 hour'),
			(SELECT count(*) FROM order_returns WHERE xu_return_owed AND valued_at < now() - interval '1 hour')`).Scan(&orders, &returns); err != nil {
			slog.WarnContext(ctx, "owed xu gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(owed, orders, metric.WithAttributes(attribute.String("kind", "order")))
		o.ObserveInt64(owed, returns, metric.WithAttributes(attribute.String("kind", "return")))
		return nil
	}, owed)
}
