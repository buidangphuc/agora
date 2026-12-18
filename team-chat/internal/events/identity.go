package events

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
	eventsv1 "github.com/buidangphuc/team-chat/generated/platform/events/v1"
	identityv1 "github.com/buidangphuc/team-chat/generated/platform/identity/v1"
)

const (
	userErasedType = "platform.identity.v1.UserErased"
	retryBudget    = 25 * time.Second
)

type ConsumerOption func(*consume.Options)

func WithRetryBudget(d time.Duration) ConsumerOption {
	return func(o *consume.Options) { o.RetryBudget = d }
}

type UserEraser interface {
	Erase(ctx context.Context, userID string) (int64, error)
}

func NewIdentityClient(k config.Kafka, group, topic string) (*kgo.Client, error) {
	return kafkax.NewConsumerClient(k, group, []string{topic},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.AllowAutoTopicCreation(),
	)
}

func NewIdentityConsumer(client *kgo.Client, store UserEraser, dlq consume.DLQProducer, topic string, fp *kafkax.Fingerprinter, logger *slog.Logger, opts ...ConsumerOption) (*consume.Consumer, error) {
	return consume.NewConsumer(client, IdentityEventHandler(store, fp, logger), dlq, consumerOptions(topic, fp, logger, opts))
}

func consumerOptions(topic string, fp *kafkax.Fingerprinter, logger *slog.Logger, opts []ConsumerOption) consume.Options {
	o := consume.Options{
		DLQTopic:       topic + ".chat.dlq",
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

func IdentityEventHandler(store UserEraser, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Handler {
	return func(ctx context.Context, r consume.Record) error {
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(r.Value, &env); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal envelope: %w", err))
		}
		if env.GetType() != userErasedType {
			return nil
		}
		var erased identityv1.UserErased
		if err := proto.Unmarshal(env.GetPayload(), &erased); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal UserErased: %w", err))
		}
		id := erased.GetUserId()
		if id == "" {
			return consume.Permanent(fmt.Errorf("UserErased has no user id"))
		}
		rows, err := store.Erase(ctx, id)
		if err != nil {
			return fmt.Errorf("erase user: %w", err)
		}
		attrs := []any{"rows", rows}
		if fp != nil {
			attrs = append(attrs, "user_fp", fp.Of([]byte(id)))
		}
		logger.InfoContext(ctx, "user erased", attrs...)
		return nil
	}
}
