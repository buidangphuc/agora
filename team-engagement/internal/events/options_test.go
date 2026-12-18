package events

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
)

func TestConsumerOptionsUseTheRetryBudgetOneRecordPerPoll(t *testing.T) {
	got := consumerOptions(consume.Options{}, nil)
	if got.RetryBudget != 25*time.Second || got.MaxPollRecords != 1 || got.MaxAttempts != 0 {
		t.Fatalf("options = budget %s, poll %d, attempts %d; want 25s, 1, 0", got.RetryBudget, got.MaxPollRecords, got.MaxAttempts)
	}
	if bound := time.Duration(got.MaxPollRecords) * (got.RetryBudget + 5*time.Second); bound >= 60*time.Second {
		t.Fatalf("one poll can take %s, not under the 60s rebalance timeout", bound)
	}
	short := consumerOptions(consume.Options{}, []ConsumerOption{WithRetryBudget(time.Millisecond)})
	if short.RetryBudget != time.Millisecond {
		t.Fatalf("WithRetryBudget not applied: %s", short.RetryBudget)
	}
}
