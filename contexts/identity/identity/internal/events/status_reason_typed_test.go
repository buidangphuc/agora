package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestUserStatusChangedCarriesTheTypedReason(t *testing.T) {
	for stored, want := range map[string]identityv1.UserStatusReason{
		"fraud":              identityv1.UserStatusReason_USER_STATUS_REASON_FRAUD,
		"employment_ended":   identityv1.UserStatusReason_USER_STATUS_REASON_EMPLOYMENT_ENDED,
		"suspension_expired": identityv1.UserStatusReason_USER_STATUS_REASON_UNSPECIFIED,
	} {
		value, err := events.BuildUserStatusChangedEnvelope("e1", "u1", identityv1.UserStatus_USER_STATUS_BANNED,
			identityv1.UserStatus_USER_STATUS_ACTIVE, stored, nil, time.Unix(0, 0), nil, "")
		if err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(value, &env); err != nil {
			t.Fatal(err)
		}
		var ev identityv1.UserStatusChanged
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.GetReason() != want {
			t.Errorf("%s: reason = %s, want %s", stored, ev.GetReason(), want)
		}
	}
}
