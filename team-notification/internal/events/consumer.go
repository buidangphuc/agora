package events

import (
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

const retryBudget = 25 * time.Second

type ConsumerOption func(*consume.Options)

func WithRetryBudget(d time.Duration) ConsumerOption {
	return func(o *consume.Options) { o.RetryBudget = d }
}

func NewConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger, opts ...ConsumerOption) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consumerOptions(dlqTopic, fp, logger, opts))
}

func consumerOptions(dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger, opts []ConsumerOption) consume.Options {
	o := consume.Options{
		DLQTopic:       dlqTopic,
		MaxPollRecords: 1,
		RetryBudget:    retryBudget,
		Logger:         logger,
		KeyFP:          fp,
	}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
