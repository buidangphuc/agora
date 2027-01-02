package events_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type eraser struct {
	users []string
	err   error
}

func (e *eraser) EraseNotes(_ context.Context, userID string) (int64, error) {
	e.users = append(e.users, userID)
	return 1, e.err
}

func permanent(err error) bool {
	return err != nil && fmt.Sprintf("%T", err) == "consume.permanentError"
}

func record(t *testing.T, eventType, userID string) consume.Record {
	t.Helper()
	payload, err := proto.Marshal(&identityv1.UserErased{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e-1", Type: eventType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Value: value}
}

func TestUserErasedEmptiesTheNotesOfThatUser(t *testing.T) {
	e := &eraser{}
	c := events.NewErasureConsumer(e, nil)
	if err := c.Handle(context.Background(), record(t, "platform.identity.v1.UserStatusChanged", "U")); err != nil || len(e.users) != 0 {
		t.Fatalf("another event = %v, erased %v", err, e.users)
	}
	if err := c.Handle(context.Background(), record(t, "platform.identity.v1.UserErased", "U")); err != nil || len(e.users) != 1 || e.users[0] != "U" {
		t.Fatalf("UserErased = %v, erased %v", err, e.users)
	}
}

func TestAnUnreadableErasureIsPermanentAndAStoreFailureIsRetried(t *testing.T) {
	e := &eraser{}
	c := events.NewErasureConsumer(e, nil)
	for name, rec := range map[string]consume.Record{
		"bytes": {Value: []byte("\xff\xff")}, "no user": record(t, "platform.identity.v1.UserErased", ""),
	} {
		if err := c.Handle(context.Background(), rec); !permanent(err) {
			t.Errorf("%s: %v, want a permanent error", name, err)
		}
	}
	e.err = errors.New("down")
	if err := c.Handle(context.Background(), record(t, "platform.identity.v1.UserErased", "U")); err == nil || permanent(err) {
		t.Errorf("store failure = %v, want a retried error", err)
	}
}
