package store

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var xuBooked, _ = otel.Meter("promotion/xu").Int64Counter("promotion.xu_booked",
	metric.WithDescription("Xu booked by kind of entry, always positive"))

const staleXuHoldsSQL = `SELECT count(*) FROM xu_holds
			WHERE state = '` + xuHeld + `' AND created_at < now() - interval '30 minutes'`

func StaleXuHoldsSQL() string { return staleXuHoldsSQL }

func countXu(ctx context.Context, kind XuKind, amount int64) {
	xuBooked.Add(ctx, max(amount, -amount), metric.WithAttributes(attribute.String("kind", string(kind))))
}

func RegisterXuMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	stale, err := meter.Int64ObservableGauge("promotion.xu_stale_holds", metric.WithUnit("{hold}"),
		metric.WithDescription("Xu holds of open checkouts older than 30 minutes"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		var holds int64
		if err := pool.QueryRow(ctx, staleXuHoldsSQL).Scan(&holds); err != nil {
			slog.WarnContext(ctx, "stale xu holds gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(stale, holds)
		return nil
	}, stale)
}
