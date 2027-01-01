package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// UndoAnswerLate and TransferLate are the limits of the alerts and of the queues.
const (
	UndoAnswerLate = 15 * time.Minute
	TransferLate   = 3 * 24 * time.Hour
)

var openUndosSQL = fmt.Sprintf(`SELECT 'waiting', count(*) FROM order_undos
		WHERE booking_state <> 'booked' AND booking_state = 'waiting' AND booking_state_at < now() - interval '%[1]d seconds'
	UNION ALL SELECT 'waiting', count(*) FROM order_undos
		WHERE next_ask_at IS NOT NULL AND booking_state = 'booked' AND borne_by = 'agora' AND money_state = 'cash_done'
		AND money_state_at < now() - interval '%[1]d seconds'
	UNION ALL SELECT 'refused', count(*) FROM order_undos
		WHERE booking_state <> 'booked' AND booking_state = 'refused'
	UNION ALL SELECT 'stuck', count(*) FROM order_undos
		WHERE money_state IN ('on_the_way', 'stuck') AND money_state = 'stuck'
	UNION ALL SELECT 'on_the_way', count(*) FROM order_undos
		WHERE money_state IN ('on_the_way', 'stuck') AND money_state = 'on_the_way' AND money_state_at < now() - interval '%[2]d seconds'`,
	int64(UndoAnswerLate/time.Second), int64(TransferLate/time.Second))

func RegisterOpenUndoMetrics(meter metric.Meter, pool *pgxpool.Pool) (metric.Registration, error) {
	open, err := meter.Int64ObservableGauge("order.undos_open", metric.WithUnit("{row}"),
		metric.WithDescription("Undos that wait, were refused, are stuck or are too long on their way"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		rows, err := pool.Query(ctx, openUndosSQL)
		if err != nil {
			slog.WarnContext(ctx, "open undos gauge skipped", "err", err)
			return nil
		}
		counts := map[string]int64{}
		var state string
		var count int64
		if _, err := pgx.ForEachRow(rows, []any{&state, &count}, func() error {
			counts[state] += count
			return nil
		}); err != nil {
			slog.WarnContext(ctx, "open undos gauge skipped", "err", err)
			return nil
		}
		for state, count := range counts {
			o.ObserveInt64(open, count, metric.WithAttributes(attribute.String("state", state)))
		}
		return nil
	}, open)
}
