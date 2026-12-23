package kafkax_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const closeSlack = 500 * time.Millisecond

func closeWithin(t *testing.T, budget time.Duration, closer func(context.Context) error) time.Duration {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	return closeTime(t, ctx, budget, closer)
}

func closeTime(t *testing.T, ctx context.Context, budget time.Duration, closer func(context.Context) error) time.Duration {
	t.Helper()
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- closer(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("closer = %v, want nil", err)
		}
	case <-time.After(budget + 20*time.Second):
		t.Fatalf("closer still running %v after its deadline", 20*time.Second)
	}
	return time.Since(start)
}

func groupMember(t *testing.T, client *kgo.Client) string {
	t.Helper()
	var member string
	testkit.Eventually(t, 30*time.Second, func() bool {
		member, _ = client.GroupMetadata()
		return member != ""
	})
	return member
}

func TestCloserStopsAtTheDeadlineWhileConsumersJoin(t *testing.T) {
	brokers := testkit.Redpanda(t)
	pollCtx, stopPolling := context.WithCancel(context.Background())
	defer stopPolling()
	var stack lifecycle.Stack
	var clients []*kgo.Client
	for i := range 3 {
		client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, fmt.Sprintf("join-%d", i), []string{"close.join"}, kgo.AllowAutoTopicCreation())
		if err != nil {
			t.Fatal(err)
		}
		stack.Push(kafkax.Closer(client))
		clients = append(clients, client)
		go func() {
			client.PollFetches(pollCtx)
			client.AllowRebalance()
		}()
	}
	for _, client := range clients {
		groupMember(t, client)
	}
	stopPolling()

	const budget = 200 * time.Millisecond
	if took := closeWithin(t, budget, stack.Close); took > budget+closeSlack {
		t.Fatalf("closing three joining consumers took %v with %v left of the shutdown grace", took, budget)
	}
}

type closedHook chan struct{}

func (h closedHook) OnClientClosed(*kgo.Client) { close(h) }

func TestCloserStopsAtTheDeadlineWhenTheBrokerHangs(t *testing.T) {
	brokers := testkit.Redpanda(t)
	testkit.Produce(t, brokers, "close.hang", "k", []byte("v"))
	for name, budget := range map[string]time.Duration{"context deadline": time.Second, "no deadline": kafkax.CloseTimeout} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var network flakyNetwork
			closed := make(closedHook)
			client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, "close-hang "+name, []string{"close.hang"},
				kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.Dialer(network.dial), kgo.WithHooks(closed))
			if err != nil {
				t.Fatal(err)
			}
			pollCtx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if n := client.PollFetches(pollCtx).NumRecords(); n != 1 {
				t.Fatalf("polled %d records, want 1", n)
			}
			client.AllowRebalance()
			network.muted.Store(true)

			ctx := context.Background()
			if budget < kafkax.CloseTimeout {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, budget)
				defer cancel()
			}
			if took := closeTime(t, ctx, budget, kafkax.Closer(client)); took > budget+closeSlack {
				t.Fatalf("closing a consumer of a hanging broker took %v, want at most %v", took, budget)
			}
			select {
			case <-closed:
			case <-time.After(5 * time.Second):
				t.Fatal("the client was not closed after its requests were cancelled")
			}
		})
	}
}

func TestCloserLeavesTheGroupWhileAPollBlocksRebalances(t *testing.T) {
	brokers := testkit.Redpanda(t)
	testkit.Produce(t, brokers, "close.held", "k", []byte("v"))
	open := func() *kgo.Client {
		client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, "close-held", []string{"close.held"},
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	poll := func(client *kgo.Client, within time.Duration) int {
		ctx, cancel := context.WithTimeout(context.Background(), within)
		defer cancel()
		return client.PollFetches(ctx).NumRecords()
	}
	first := open()
	if n := poll(first, 40*time.Second); n != 1 {
		t.Fatalf("polled %d records, want 1", n)
	}

	const budget = 10 * time.Second
	if took := closeWithin(t, budget, kafkax.Closer(first)); took >= budget {
		t.Fatalf("closing took %v: the unfinished poll kept the consumer in its group", took)
	}
	second := open()
	defer second.CloseAllowingRebalance()
	if n := poll(second, 15*time.Second); n != 1 {
		t.Fatalf("the next member polled %d records within 15 s, want the uncommitted one", n)
	}
}
