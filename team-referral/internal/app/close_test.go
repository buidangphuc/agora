package app

import (
	"context"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	sdkconfig "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/lifecycle"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-referral/internal/config"
)

func TestConsumerCloseStopsAtTheShutdownDeadline(t *testing.T) {
	s := config.Settings{Kafka: sdkconfig.Kafka{Brokers: testkit.Redpanda(t)}}
	var stack lifecycle.Stack
	pollCtx, stopPolling := context.WithCancel(context.Background())
	defer stopPolling()
	var clients []*kgo.Client
	for _, group := range []string{"close-a", "close-b", "close-c"} {
		client, err := newConsumerClient(s, &stack, group, "close.events")
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, client)
		go func() {
			client.PollFetches(pollCtx)
			client.AllowRebalance()
		}()
	}
	for _, client := range clients {
		testkit.Eventually(t, 20*time.Second, func() bool {
			member, _ := client.GroupMetadata()
			return member != ""
		})
	}
	stopPolling()

	const budget = 200 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	start := time.Now()
	_ = stack.Close(ctx)
	if took := time.Since(start); took > budget+500*time.Millisecond {
		t.Fatalf("closing three joining consumers took %v with %v left of the shutdown grace", took, budget)
	}
}
