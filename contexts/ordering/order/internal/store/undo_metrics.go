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

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	UndoAnswerLate = 15 * time.Minute
	TransferLate   = 3 * 24 * time.Hour
)

var openUndosSQL = fmt.Sprintf(`SELECT 'waiting', count(*) FROM order_undos
		WHERE booking_state <> '%[3]s' AND booking_state = '%[4]s' AND booking_state_at < now() - interval '%[1]d seconds'
	UNION ALL SELECT 'waiting', count(*) FROM order_undos
		WHERE next_ask_at IS NOT NULL AND booking_state = '%[3]s' AND borne_by = '%[5]s' AND money_state = '%[6]s'
		AND money_state_at < now() - interval '%[1]d seconds'
	UNION ALL SELECT 'refused', count(*) FROM order_undos
		WHERE booking_state <> '%[3]s' AND booking_state = '%[7]s'
	UNION ALL SELECT 'stuck', count(*) FROM order_undos
		WHERE money_state IN (%[8]s) AND money_state = '%[9]s'
	UNION ALL SELECT 'on_the_way', count(*) FROM order_undos
		WHERE money_state IN (%[8]s) AND money_state = '%[10]s' AND money_state_at < now() - interval '%[2]d seconds'`,
	int64(UndoAnswerLate/time.Second), int64(TransferLate/time.Second), bookedState,
	enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING), bornByAgora, cashDoneState,
	enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED), sqlWords(openTransferStates),
	enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK), enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY))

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
