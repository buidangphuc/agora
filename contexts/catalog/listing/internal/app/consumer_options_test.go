package app_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
)

const rebalanceTimeout = 60 * time.Second

func TestConsumersRetryByTheBudgetOneRecordPerPoll(t *testing.T) {
	// scenario: Seller hold: Identity consumers retry by the 25 s budget one record per poll
	o := app.ConsumerOptions("identity.events.dlq", nil, nil)
	if o.RetryBudget != 25*time.Second {
		t.Errorf("RetryBudget = %v, want 25s", o.RetryBudget)
	}
	if o.MaxAttempts != 0 {
		t.Errorf("MaxAttempts = %d, want 0 (the budget decides)", o.MaxAttempts)
	}
	if o.MaxPollRecords != 1 {
		t.Errorf("MaxPollRecords = %d, want 1", o.MaxPollRecords)
	}
	if o.DLQTopic != "identity.events.dlq" {
		t.Errorf("DLQTopic = %q, want identity.events.dlq", o.DLQTopic)
	}
	if worst := time.Duration(o.MaxPollRecords) * (app.ConsumerRetryBudget + 5*time.Second); worst >= rebalanceTimeout {
		t.Errorf("one poll takes up to %v, want under the %v rebalance timeout", worst, rebalanceTimeout)
	}
}
