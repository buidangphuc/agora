package events_test

import (
	"context"
	"log/slog"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

func TestOnlyAnUnreadableUserErasedIsAPermanentError(t *testing.T) {
	garbage := []byte{0xff, 0xff}
	withPayload := func(typ string) consume.Record {
		b, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "ev", Type: typ, Payload: garbage})
		if err != nil {
			t.Fatal(err)
		}
		return consume.Record{Topic: "identity.events", Value: b}
	}
	c := events.NewUserErasedConsumer(nil, nil, slog.New(slog.DiscardHandler))
	for name, tc := range map[string]struct {
		rec       consume.Record
		permanent bool
	}{
		"unreadable envelope":              {consume.Record{Value: garbage}, true},
		"unreadable UserErased":            {withPayload(userErasedType), true},
		"UserErased without a user":        {envelope(t, "ev", userErasedType, &identityv1.UserErased{}), true},
		"other type with unread payload":   {withPayload("platform.identity.v1.UserStatusChanged"), false},
		"missing type with unread payload": {withPayload(""), false},
		"empty record":                     {consume.Record{}, false},
	} {
		err := c.Handle(context.Background(), tc.rec)
		if (err != nil) != tc.permanent || isPermanent(err) != tc.permanent {
			t.Errorf("%s: err = %v, want permanent = %v", name, err, tc.permanent)
		}
	}
}
