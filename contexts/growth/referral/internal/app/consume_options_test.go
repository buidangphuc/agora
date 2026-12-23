package app

import (
	"testing"
	"time"
)

func TestConsumerOptionsUseTheRetryBudget(t *testing.T) {
	const rebalanceTimeout = 60 * time.Second
	const oneHandlerCall = 5 * time.Second
	o := consumerOptions("t.dlq", nil, nil)
	if o.RetryBudget != 25*time.Second {
		t.Errorf("RetryBudget = %s, want 25s", o.RetryBudget)
	}
	if o.MaxAttempts != 0 {
		t.Errorf("MaxAttempts = %d, want unset", o.MaxAttempts)
	}
	if o.MaxPollRecords != 1 {
		t.Errorf("MaxPollRecords = %d, want 1", o.MaxPollRecords)
	}
	if o.DLQTopic != "t.dlq" {
		t.Errorf("DLQTopic = %q, want t.dlq", o.DLQTopic)
	}
	if got := time.Duration(o.MaxPollRecords) * (o.RetryBudget + oneHandlerCall); got >= rebalanceTimeout {
		t.Errorf("one poll takes up to %s, want under the %s rebalance timeout", got, rebalanceTimeout)
	}
}
