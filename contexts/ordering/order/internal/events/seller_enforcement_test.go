package events_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func statusChanged(t *testing.T, eventID, userID string, to identityv1.UserStatus, at *timestamppb.Timestamp) consume.Record {
	return erasureEnvelope(t, eventID, identityStatusChangedType, &identityv1.UserStatusChanged{UserId: userID, Status: to, ChangedAt: at})
}

func (r *rig) banned(seller string) int {
	r.t.Helper()
	return r.count(`SELECT count(*) FROM seller_enforcement WHERE seller_id = $1 AND banned`, seller)
}

func TestOnlyABanIsStoredAsBanned(t *testing.T) {
	for status, want := range map[identityv1.UserStatus]int{
		identityv1.UserStatus_USER_STATUS_BANNED:     1,
		identityv1.UserStatus_USER_STATUS_SUSPENDED:  0,
		identityv1.UserStatus_USER_STATUS_RESTRICTED: 0,
		identityv1.UserStatus_USER_STATUS_ACTIVE:     0,
	} {
		t.Run(status.String(), func(t *testing.T) {
			r := newRig(t)
			r.seedErasable("u-1")
			before := r.snapshot()
			h := events.NewErasureConsumer(r.orders, quietLogger())
			if err := h.Handle(context.Background(), statusChanged(t, "e-1", "s-1", status, timestamppb.Now())); err != nil {
				t.Fatal(err)
			}
			if got := r.banned("s-1"); got != want {
				t.Fatalf("banned rows = %d, want %d", got, want)
			}
			if n := r.count(`SELECT count(*) FROM seller_enforcement WHERE seller_id = 's-1'`); n != 1 {
				t.Fatalf("stored rows = %d, want 1", n)
			}
			if after := r.snapshot(); after != before {
				t.Fatalf("the consumer only stores the status, but orders changed\nbefore: %s\nafter:  %s", before, after)
			}
		})
	}
}

func TestStatusEventsOutOfOrderKeepTheNewest(t *testing.T) {
	r := newRig(t)
	h := events.NewErasureConsumer(r.orders, quietLogger())
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	ban := statusChanged(t, "e-1", "s-1", identityv1.UserStatus_USER_STATUS_BANNED, timestamppb.New(at))
	lift := statusChanged(t, "e-2", "s-1", identityv1.UserStatus_USER_STATUS_ACTIVE, timestamppb.New(at.Add(time.Minute)))
	for i, step := range []struct {
		rec  consume.Record
		want int
	}{{ban, 1}, {ban, 1}, {lift, 0}, {ban, 0}} {
		if err := h.Handle(context.Background(), step.rec); err != nil {
			t.Fatal(err)
		}
		if got := r.banned("s-1"); got != step.want {
			t.Fatalf("step %d: banned rows = %d, want %d", i, got, step.want)
		}
	}
}

func TestUnusableStatusEventsArePermanentFailures(t *testing.T) {
	r := newRig(t)
	h := events.NewErasureConsumer(r.orders, quietLogger())
	banned, now := identityv1.UserStatus_USER_STATUS_BANNED, timestamppb.Now()
	garbage, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e", Type: identityStatusChangedType, Payload: []byte("\xff\xff")})
	if err != nil {
		t.Fatal(err)
	}
	for name, rec := range map[string]consume.Record{
		"no user_id":         statusChanged(t, "e", "", banned, now),
		"no changed_at":      statusChanged(t, "e", "s-1", banned, nil),
		"unusable time":      statusChanged(t, "e", "s-1", banned, &timestamppb.Timestamp{Seconds: 1, Nanos: -1}),
		"unspecified status": statusChanged(t, "e", "s-1", identityv1.UserStatus_USER_STATUS_UNSPECIFIED, now),
		"unknown status":     statusChanged(t, "e", "s-1", identityv1.UserStatus(99), now),
		"broken payload":     {Topic: "identity.events", Value: garbage},
	} {
		t.Run(name, func(t *testing.T) { mustPermanent(t, h.Handle(context.Background(), rec)) })
	}
	if n := r.count(`SELECT count(*) FROM seller_enforcement`); n != 0 {
		t.Fatalf("stored rows = %d, want 0", n)
	}
}

func TestStatusEventStoreFailureIsRetried(t *testing.T) {
	r := newRig(t)
	h := events.NewErasureConsumer(r.orders, quietLogger())
	r.pool.Close()
	mustTransient(t, h.Handle(context.Background(), statusChanged(t, "e-1", "s-1", identityv1.UserStatus_USER_STATUS_BANNED, timestamppb.Now())))
}

func TestStatusEventLogsNoRawUserID(t *testing.T) {
	r := newRig(t)
	logger, buf := captureLogs(t)
	h := events.NewErasureConsumer(r.orders, logger)
	const userID = "user-raw-id-7f3a9c"
	if err := h.Handle(context.Background(), statusChanged(t, "e-1", userID, identityv1.UserStatus_USER_STATUS_BANNED, timestamppb.Now())); err != nil {
		t.Fatal(err)
	}
	mustPermanent(t, h.Handle(context.Background(), statusChanged(t, "e-2", userID, identityv1.UserStatus_USER_STATUS_UNSPECIFIED, timestamppb.Now())))
	if strings.Contains(buf.String(), userID) {
		t.Fatalf("log holds a raw user id:\n%s", buf.String())
	}
}

func TestIdentityLoopParksABrokenStatusEventAndStoresTheNext(t *testing.T) {
	e := newLoopEnv(t)
	topic := "identity.events." + e.s.Events.PaymentGroup
	e.s.Events.ErasureGroup = "order.erasure." + topic
	e.s.Events.ErasureDLQ = "identity.events.order.dlq." + topic
	r := newRig(t)
	broken := statusChanged(t, "e-1", "s-1", identityv1.UserStatus_USER_STATUS_BANNED, nil)
	testkit.Produce(t, e.brokers, topic, "s-1", broken.Value)
	testkit.Produce(t, e.brokers, topic, "s-1", statusChanged(t, "e-2", "s-1", identityv1.UserStatus_USER_STATUS_BANNED, timestamppb.Now()).Value)

	dlq := testkit.NewRecorder()
	client := e.client(t, e.s.Events.ErasureGroup, topic)
	c, err := events.NewErasureKafkaConsumer(client, events.NewErasureConsumer(r.orders, quietLogger()).Handle, dlq, e.fp, e.s)
	if err != nil {
		t.Fatal(err)
	}
	run := start(t, c, client)
	testkit.Eventually(t, loopWait, func() bool { return r.banned("s-1") == 1 })
	if err := run.stop(t); err != nil {
		t.Fatalf("consumer stopped with %v", err)
	}
	if got := dlq.Records(); len(got) != 1 || got[0].Topic != e.s.Events.ErasureDLQ || string(got[0].Value) != string(broken.Value) {
		t.Fatalf("DLQ = %v, want the event without changed_at", got)
	}
}
