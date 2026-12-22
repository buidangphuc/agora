package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/team-sharing/internal/events"
)

func TestConsumerOptionsUseTheSharingDLQ(t *testing.T) {
	o := events.ConsumerOptions("identity.events", nil, nil)
	if o.DLQTopic != "identity.events.sharing.dlq" {
		t.Errorf("DLQTopic = %q", o.DLQTopic)
	}
	if o.RetryBudget != 25*time.Second || o.MaxPollRecords != 1 {
		t.Errorf("RetryBudget = %s, MaxPollRecords = %d", o.RetryBudget, o.MaxPollRecords)
	}
}
