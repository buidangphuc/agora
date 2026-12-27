package consumer_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	typeStatusChanged = "platform.identity.v1.UserStatusChanged"
	statusDLQ         = "identity.events.promotion-status.dlq"
)

func statusRecord(t testing.TB, eventID, user string, status identityv1.UserStatus, changedAt time.Time) consume.Record {
	ev := &identityv1.UserStatusChanged{UserId: user, Status: status}
	if !changedAt.IsZero() {
		ev.ChangedAt = timestamppb.New(changedAt)
	}
	return consume.Record{Topic: identityTopic, Key: []byte(user), Value: envelope(t, eventID, typeStatusChanged, ev)}
}

func TestAMalformedStatusEventIsPermanent(t *testing.T) {
	// Scenario: Account status: A malformed event is dead-lettered
	brokers := testkit.Redpanda(t)
	e := newEnv(t)
	h := consumer.NewAccountStatusHandler(e.pool, e.cfg)

	for name, rec := range map[string]consume.Record{
		"no user id":    statusRecord(t, "s-1", "", identityv1.UserStatus_USER_STATUS_BANNED, t0),
		"no changed_at": statusRecord(t, "s-2", "u1", identityv1.UserStatus_USER_STATUS_BANNED, time.Time{}),
	} {
		if err := h(t.Context(), rec); !isPermanent(err) {
			t.Fatalf("%s: err = %v, want permanent", name, err)
		}
	}

	runConsumer(t, brokers, "promotion.account-status.test", identityTopic, statusDLQ, h)
	testkit.Produce(t, brokers, identityTopic, "k", statusRecord(t, "s-bad", "", identityv1.UserStatus_USER_STATUS_BANNED, t0).Value)
	testkit.Produce(t, brokers, identityTopic, "u-good", statusRecord(t, "s-good", "u-good", identityv1.UserStatus_USER_STATUS_BANNED, t0).Value)

	testkit.ReadAll(t, brokers, statusDLQ, 1, dlqWait)
	testkit.Eventually(t, dlqWait, func() bool {
		return count(t, e.pool, `SELECT count(*) FROM promotion_account_status WHERE user_id = 'u-good' AND status = 'banned'`) == 1
	})
}
