package identity_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheErasureEventMatchesTheGoldenFileThatConsumersRead(t *testing.T) {
	repo := &fakeEraser{users: []*erasable{{id: "user-1", roles: []string{"buyer", "seller"}, eraseAfter: eraseT0.Add(-time.Hour)}}}
	if _, err := quietSweeper(repo).SweepOnce(context.Background(), eraseT0); err != nil {
		t.Fatal(err)
	}
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(repo.get("user-1").row.Payload, &env); err != nil {
		t.Fatal(err)
	}
	if env.GetEventId() == "" {
		t.Fatal("the event has no id")
	}
	env.EventId = "event-1"
	value, err := proto.Marshal(&env)
	if err != nil {
		t.Fatal(err)
	}
	testkit.MatchGoldenEvent(t, "testdata/user_erased.golden.json", value, &eventsv1.EventEnvelope{}, &identityv1.UserErased{})
}
