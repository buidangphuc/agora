package app

import (
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

func SetPurgeInterval(t interface{ Cleanup(func()) }, d time.Duration) {
	prev := purgeInterval
	purgeInterval = d
	t.Cleanup(func() { purgeInterval = prev })
}

func SetDLQWrap(t interface{ Cleanup(func()) }, f func(consume.DLQProducer) consume.DLQProducer) {
	prev := wrapDLQ
	wrapDLQ = f
	t.Cleanup(func() { wrapDLQ = prev })
}

const ConsumerRetryBudget = consumerRetryBudget

func ConsumerOptions(dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Options {
	return consumerOptions(dlqTopic, fp, logger)
}

const ImportWard = listing.ImportWardCode
