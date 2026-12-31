// Package chatfeed tells the open live room of a chat thread that a message was stored.
package chatfeed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	liverooms "github.com/buidangphuc/agora/edge/gateway/internal/rooms"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

const (
	chatMessageType = "platform.chat.v1.ChatMessage"
	hintEvent       = "chat.message"

	probeInterval = 5 * time.Second
	probeTimeout  = 3 * time.Second
)

// Broadcaster sends an event to the connections of a room on this replica.
type Broadcaster interface {
	Broadcast(room string, eventName string, data any)
}

// Stats is a point-in-time view of the feed for its metrics.
type Stats struct {
	Up      bool
	Lag     int64
	Skipped int64
}

// Feed reads the chat events topic from its end without a consumer group, so
// that every replica reads every partition.
type Feed struct {
	client *kgo.Client
	topic  string
	rooms  Broadcaster
	logger *slog.Logger

	up      atomic.Bool
	skipped atomic.Int64
	mu      sync.Mutex
	lag     map[int32]int64
}

// New builds a feed; it does not connect until Run.
func New(kafka config.Kafka, topic string, rooms Broadcaster, logger *slog.Logger) (*Feed, error) {
	if logger == nil {
		logger = slog.Default()
	}
	client, err := kafkax.NewConsumerClient(kafka, "", []string{topic}, kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()))
	if err != nil {
		return nil, fmt.Errorf("chat feed: %w", err)
	}
	return &Feed{client: client, topic: topic, rooms: rooms, logger: logger, lag: map[int32]int64{}}, nil
}

// Stats returns the current metric values.
func (f *Feed) Stats() Stats {
	f.mu.Lock()
	defer f.mu.Unlock()
	var lag int64
	for _, n := range f.lag {
		lag += n
	}
	return Stats{Up: f.up.Load(), Lag: lag, Skipped: f.skipped.Load()}
}

// Run delivers hints until ctx is cancelled and then returns nil.
func (f *Feed) Run(ctx context.Context) error {
	defer func() { _ = kafkax.Closer(f.client)(ctx) }()
	go f.probeLoop(ctx)

	for {
		fetches := f.client.PollFetches(ctx)
		if fetches.IsClientClosed() || ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			f.logger.WarnContext(ctx, "chat feed fetch error", "topic", topic, "partition", int(partition), "err", err)
		})
		fetches.EachPartition(func(p kgo.FetchTopicPartition) { f.deliver(ctx, p) })
	}
}

func (f *Feed) deliver(ctx context.Context, p kgo.FetchTopicPartition) {
	if len(p.Records) == 0 {
		return
	}
	for _, r := range p.Records {
		if err := apply(f.rooms, r.Value); err != nil {
			f.skipped.Add(1)
			f.logger.WarnContext(ctx, "chat feed skipped a bad record", "partition", int(r.Partition), "offset", r.Offset, "err", err)
		}
	}
	behind := p.HighWatermark - p.Records[len(p.Records)-1].Offset - 1
	f.mu.Lock()
	f.lag[p.Partition] = max(behind, 0)
	f.mu.Unlock()
}

func apply(rooms Broadcaster, value []byte) error {
	var envelope eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &envelope); err != nil {
		return fmt.Errorf("decode envelope: %w", err)
	}
	if envelope.GetType() != chatMessageType {
		return nil
	}
	var message chatv1.ChatMessage
	if err := proto.Unmarshal(envelope.GetPayload(), &message); err != nil {
		return fmt.Errorf("decode ChatMessage: %w", err)
	}
	if message.GetThreadId() == "" || message.GetId() == "" {
		return errors.New("a ChatMessage without a thread id or a message id")
	}
	rooms.Broadcast(liverooms.Chat.Of(message.GetThreadId()), hintEvent, map[string]string{"message_id": message.GetId()})
	return nil
}

func (f *Feed) probeLoop(ctx context.Context) {
	t := time.NewTicker(probeInterval)
	defer t.Stop()
	for {
		f.probe(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (f *Feed) probe(ctx context.Context) {
	pctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	ok := f.client.Ping(pctx) == nil
	if was := f.up.Swap(ok); was == ok || ctx.Err() != nil {
		return
	}
	if ok {
		f.logger.InfoContext(ctx, "chat feed connected to Kafka", "topic", f.topic)
	} else {
		f.logger.WarnContext(ctx, "chat feed cannot reach Kafka; open conversations rely on their poll", "topic", f.topic)
	}
}
