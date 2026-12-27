package events_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestABanBeforeTheFirstStartIsApplied(t *testing.T) {
	r := newRig(t)
	cfg := config.Kafka{Brokers: testkit.Redpanda(t)}
	at := time.Now()
	send := func(user string, status identityv1.UserStatus, changedAt time.Time) {
		rec := envelope(t, "e", statusChangedType, &identityv1.UserStatusChanged{
			UserId: user, Status: status, ChangedAt: timestamppb.New(changedAt),
		})
		testkit.Produce(t, cfg.Brokers, rec.Topic, "k", rec.Value)
	}
	banned := func(user string) bool {
		got, err := r.w.BannedSellers(context.Background(), []string{user})
		if err != nil {
			t.Fatal(err)
		}
		return got[user]
	}
	send("S", identityv1.UserStatus_USER_STATUS_BANNED, at)

	producer, err := kafkax.NewProducer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(producer.Close)
	client, err := events.NewAccountStatusClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := consume.NewConsumer(client, events.NewAccountStatusHandler(r.w, quietLogger()).Handle, producer,
		consume.Options{DLQTopic: events.AccountStatusDLQ, Logger: quietLogger()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	t.Cleanup(func() {
		stop()
		<-done
		_ = kafkax.Closer(client)(context.Background())
	})

	testkit.Eventually(t, 60*time.Second, func() bool { return banned("S") })
	send("S", identityv1.UserStatus_USER_STATUS_ACTIVE, at.Add(-time.Hour))
	send("marker", identityv1.UserStatus_USER_STATUS_BANNED, at)
	testkit.Eventually(t, 60*time.Second, func() bool { return banned("marker") })
	if !banned("S") {
		t.Fatal("an older active lifted the ban")
	}
	send("S", identityv1.UserStatus_USER_STATUS_ACTIVE, at.Add(time.Hour))
	testkit.Eventually(t, 60*time.Second, func() bool { return !banned("S") })
}
