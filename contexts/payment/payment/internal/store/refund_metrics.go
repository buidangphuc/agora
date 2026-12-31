package store

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
)

func RegisterRefundMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	failed, err := meter.Int64ObservableGauge("payment.unmatched_refunds_failed", metric.WithUnit("{refund}"),
		metric.WithDescription("Failed transfers of money that belongs to no undo"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		var count int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM provider_refunds p WHERE p.status = $1
			AND NOT EXISTS (SELECT 1 FROM payment_undos u WHERE u.transfer_id = p.id)`, wordOf(ProviderRefundFailed)).Scan(&count); err != nil {
			slog.WarnContext(ctx, "failed refunds gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(failed, count)
		return nil
	}, failed)
}
