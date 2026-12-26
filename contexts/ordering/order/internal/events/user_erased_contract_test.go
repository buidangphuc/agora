package events_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestTheErasureThatIdentityProducesMasksTheOrdersOfThatUser(t *testing.T) {
	r := newRig(t)
	r.seedErasable("user-1")
	r.seedErasable("user-2")
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})
	if err := events.NewErasureConsumer(r.orders, quietLogger()).Handle(context.Background(), consume.Record{Value: value}); err != nil {
		t.Fatal(err)
	}
	if !r.maskedOrder("user-1") || r.maskedOrder("user-2") {
		t.Fatalf("masked user-1 = %v, user-2 = %v, want only user-1", r.maskedOrder("user-1"), r.maskedOrder("user-2"))
	}
}
