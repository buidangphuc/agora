package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
)

func TestProductionConsumerOptionsUseTheRetryBudget(t *testing.T) {
	o := events.ConsumerOptions("chat.events.dlq", nil, nil, nil)
	if o.RetryBudget != 25*time.Second {
		t.Errorf("RetryBudget = %s, want 25s", o.RetryBudget)
	}
	if o.MaxPollRecords != 1 {
		t.Errorf("MaxPollRecords = %d, want 1", o.MaxPollRecords)
	}
	if o.MaxAttempts != 0 {
		t.Errorf("MaxAttempts = %d, want 0", o.MaxAttempts)
	}
}
