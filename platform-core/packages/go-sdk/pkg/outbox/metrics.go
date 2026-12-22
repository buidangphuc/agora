package outbox

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// RegisterMetrics registers the observable gauge outbox.rows on meter. It
// reports Stats with the attribute state set to pending (rows ready or
// waiting for their turn, without those backing off), backing_off and parked;
// alert on state=parked, which blocks its aggregate until Requeue. A Stats
// error is logged at Warn and skips that collection. Unregister the returned
// registration when the store is retired; Relayer.Run does so for its own.
func (s *Store) RegisterMetrics(meter metric.Meter) (metric.Registration, error) {
	return s.registerMetrics(meter, slog.Default())
}

func (s *Store) registerMetrics(meter metric.Meter, log *slog.Logger) (metric.Registration, error) {
	rows, err := meter.Int64ObservableGauge("outbox.rows",
		metric.WithUnit("{row}"),
		metric.WithDescription("Unpublished outbox rows by state"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		st, err := s.Stats(ctx)
		if err != nil {
			log.WarnContext(ctx, "outbox rows gauge skipped", "err", err)
			return nil
		}
		o.ObserveInt64(rows, st.Pending-st.BackingOff, metric.WithAttributes(attribute.String("state", "pending")))
		o.ObserveInt64(rows, st.BackingOff, metric.WithAttributes(attribute.String("state", "backing_off")))
		o.ObserveInt64(rows, st.Parked, metric.WithAttributes(attribute.String("state", "parked")))
		return nil
	}, rows)
}
