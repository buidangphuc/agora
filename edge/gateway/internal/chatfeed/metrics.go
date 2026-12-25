package chatfeed

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

// RegisterMetrics exposes the state of the feed on the gateway's OTel meter.
func RegisterMetrics(f *Feed) error {
	m := otel.Meter("gateway")
	up, err := m.Int64ObservableGauge("gateway_chat_feed_up",
		metric.WithDescription("1 when the chat.events feed can reach Kafka, else 0 (open conversations rely on their poll)"))
	if err != nil {
		return err
	}
	lag, err := m.Int64ObservableGauge("gateway_chat_feed_lag",
		metric.WithDescription("Records the chat.events feed was behind the high watermark at its last fetch"))
	if err != nil {
		return err
	}
	skipped, err := m.Int64ObservableCounter("gateway_chat_feed_skipped",
		metric.WithDescription("chat.events records skipped because they could not be decoded or had no ids"))
	if err != nil {
		return err
	}
	_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		s := f.Stats()
		var upV int64
		if s.Up {
			upV = 1
		}
		o.ObserveInt64(up, upV)
		o.ObserveInt64(lag, s.Lag)
		o.ObserveInt64(skipped, s.Skipped)
		return nil
	}, up, lag, skipped)
	return err
}
