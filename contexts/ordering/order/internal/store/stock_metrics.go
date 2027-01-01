package store

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
)

// RegisterOwedStockMetrics counts the returns whose units wait for listing for more than an hour.
func RegisterOwedStockMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	owed, err := meter.Int64ObservableGauge("order.stock_owed", metric.WithUnit("{row}"),
		metric.WithDescription("Returns whose units wait to go back into the stock for more than an hour"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		var n int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM order_undos WHERE stock_state = `+stockOwedWord+` AND stock_state_at < now() - interval '1 hour'`).Scan(&n); err != nil {
			slog.WarnContext(ctx, "owed stock gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(owed, n)
		return nil
	}, owed)
}
