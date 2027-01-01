package events

import (
	"math"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
)

const paymentRetryBudget = 25 * time.Second

func NewPaymentConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, keyFP *kafkax.Fingerprinter, s config.Settings) (*consume.Consumer, error) {
	return NewPaymentConsumerWithBudget(client, h, dlq, keyFP, s, paymentRetryBudget)
}

func NewPaymentConsumerWithBudget(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, keyFP *kafkax.Fingerprinter, s config.Settings, retryBudget time.Duration) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consume.Options{
		DLQTopic:       s.Events.PaymentDLQ,
		RetryBudget:    retryBudget,
		MaxPollRecords: 1,
		KeyFP:          keyFP,
	})
}

func NewDisputeConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, keyFP *kafkax.Fingerprinter, s config.Settings) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consume.Options{
		DLQTopic:       s.Events.EngagementDLQ,
		MaxAttempts:    math.MaxInt32,
		MaxBackoff:     5 * time.Second,
		MaxPollRecords: 1,
		KeyFP:          keyFP,
	})
}

func NewErasureKafkaConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, keyFP *kafkax.Fingerprinter, s config.Settings) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consume.Options{
		DLQTopic:       s.Events.ErasureDLQ,
		MaxAttempts:    math.MaxInt32,
		MaxBackoff:     5 * time.Second,
		MaxPollRecords: 1,
		KeyFP:          keyFP,
	})
}

func NewParcelConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, keyFP *kafkax.Fingerprinter, s config.Settings) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consume.Options{
		DLQTopic:       s.Events.LogisticsDLQ,
		MaxAttempts:    math.MaxInt32,
		MaxBackoff:     5 * time.Second,
		MaxPollRecords: 1,
		KeyFP:          keyFP,
	})
}
