package store

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func RegisterOwedXuMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	owed, err := meter.Int64ObservableGauge("order.xu_owed", metric.WithUnit("{row}"),
		metric.WithDescription("Undos whose xu wait to go back for more than an hour"))
	if err != nil {
		return nil, err
	}
	kinds := []orderv1.UndoKind{orderv1.UndoKind_UNDO_KIND_CANCEL, orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoKind_UNDO_KIND_GOODWILL}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		rows, err := pool.Query(ctx, `SELECT kind, count(*) FROM order_undos WHERE xu_owed AND decided_at < now() - interval '1 hour' GROUP BY kind`)
		if err != nil {
			slog.WarnContext(ctx, "owed xu gauge skipped", "err", err)
			return nil
		}
		counts := map[string]int64{}
		var kind string
		var count int64
		if _, err := pgx.ForEachRow(rows, []any{&kind, &count}, func() error {
			counts[kind] = count
			return nil
		}); err != nil {
			slog.WarnContext(ctx, "owed xu gauge skipped", "err", err)
			return nil
		}
		for _, k := range kinds {
			name := enumtext.Of(k)
			o.ObserveInt64(owed, counts[name], metric.WithAttributes(attribute.String("kind", name)))
		}
		return nil
	}, owed)
}
