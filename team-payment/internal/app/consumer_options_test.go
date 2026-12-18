package app

import (
	"log/slog"
	"testing"
	"time"
)

func TestConsumersRetryByA25sBudgetOnePollRecord(t *testing.T) {
	// scenario: A transient database error is retried within the budget and then parked
	o := consumerOptions("dlq", slog.New(slog.DiscardHandler), nil)
	if o.DLQTopic != "dlq" {
		t.Fatalf("DLQTopic = %q, want dlq", o.DLQTopic)
	}
	if o.RetryBudget != 25*time.Second {
		t.Fatalf("RetryBudget = %s, want 25s", o.RetryBudget)
	}
	if o.MaxPollRecords != 1 {
		t.Fatalf("MaxPollRecords = %d, want 1", o.MaxPollRecords)
	}
	if o.MaxAttempts != 0 {
		t.Fatalf("MaxAttempts = %d, want 0 (unset)", o.MaxAttempts)
	}
	const handlerCall = 5 * time.Second
	if got := time.Duration(o.MaxPollRecords) * (o.RetryBudget + handlerCall); got >= 60*time.Second {
		t.Fatalf("one poll takes up to %s, must stay under the 60s rebalance timeout", got)
	}
}
