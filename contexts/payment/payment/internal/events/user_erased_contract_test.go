package events_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestTheErasureThatIdentityProducesErasesThePayoutsOfThatUser(t *testing.T) {
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})
	eraser := &recordingEraser{}
	if err := events.NewErasureConsumer(eraser, quietLogger()).Handle(context.Background(), consume.Record{Value: value}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(eraser.users, []string{"user-1"}) {
		t.Fatalf("erased the payouts of %q, want user-1", eraser.users)
	}
}
