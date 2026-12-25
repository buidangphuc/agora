package app

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestRegisterDuringBrokerOutageDeliversReferralCodeLater(t *testing.T) {
	const registered = "platform.identity.v1.UserRegistered"
	url := migratedURL(t)
	down := start(t, newSettings(t, url, deadBroker))
	waitServing(t, down)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	began := time.Now()
	reg, err := identityv1.NewAuthServiceClient(down.conn).Register(ctx, &identityv1.RegisterRequest{
		Phone: storetest.Phone("erin"), Password: testPassword, Role: "buyer", ReferralCode: "DOWN1",
	})
	if err != nil {
		t.Fatalf("Register without a broker: %v", err)
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("Register took %v without a broker, want at most 3s", took)
	}
	if n := queryInt(t, url, `SELECT count(*) FROM identity_outbox_events WHERE event_type = $1 AND status = 'pending'`, registered); n != 1 {
		t.Fatalf("pending UserRegistered rows = %d, want 1", n)
	}
	down.stop(t)

	brokers := testkit.Redpanda(t)
	s := newSettings(t, url, brokers)
	waitServing(t, start(t, s))
	record := testkit.ReadAll(t, brokers, s.Events.IdentityTopic, 1, 120*time.Second)[0]
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(record.Value, &env); err != nil {
		t.Fatal(err)
	}
	var ev identityv1.UserRegistered
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if env.GetType() != registered || ev.GetUserId() != reg.GetResult().GetPrincipal().GetId() || ev.GetReferralCode() != "DOWN1" {
		t.Errorf("event %s = %v, want UserRegistered of the new user with code DOWN1", env.GetType(), &ev)
	}
	testkit.Eventually(t, 30*time.Second, func() bool {
		return queryInt(t, url, `SELECT count(*) FROM identity_outbox_events WHERE status = 'pending'`) == 0
	})
}
