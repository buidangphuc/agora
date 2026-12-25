package events_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type recordingEraser struct {
	err   error
	users []string
}

func (e *recordingEraser) EraseSellerPayouts(_ context.Context, userID string) error {
	e.users = append(e.users, userID)
	return e.err
}

func isPermanent(err error) bool {
	permanent := reflect.TypeOf(consume.Permanent(errors.New("any")))
	for ; err != nil; err = errors.Unwrap(err) {
		if reflect.TypeOf(err) == permanent {
			return true
		}
	}
	return false
}

func undecodable(t *testing.T, typ string) consume.Record {
	t.Helper()
	v, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e1", Type: typ, Payload: []byte{0xff}})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Value: v}
}

func TestOnlyAMalformedErasureEventIsPermanent(t *testing.T) {
	refused := errors.New("connection refused")
	cases := map[string]struct {
		record    consume.Record
		storeErr  error
		erased    []string
		cause     error
		permanent bool
	}{
		"valid erasure":             {record: userErased(t, "e1", "S"), erased: []string{"S"}},
		"store failure":             {record: userErased(t, "e1", "S"), storeErr: refused, erased: []string{"S"}, cause: refused},
		"bytes without an envelope": {record: consume.Record{Value: []byte{0xff}}, permanent: true},
		"undecodable erasure":       {record: undecodable(t, userErasedType), permanent: true},
		"erasure without a user":    {record: userErased(t, "e1", ""), permanent: true},
		"another event":             {record: envelope(t, "e1", userRegisteredType, &identityv1.UserRegistered{UserId: "S"})},
		"unknown undecodable event": {record: undecodable(t, "platform.identity.v1.Unknown")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			eraser := &recordingEraser{err: tc.storeErr}
			err := events.NewErasureConsumer(eraser, quietLogger()).Handle(context.Background(), tc.record)
			if !slices.Equal(eraser.users, tc.erased) {
				t.Fatalf("erased %q, want %q", eraser.users, tc.erased)
			}
			if isPermanent(err) != tc.permanent {
				t.Fatalf("permanent = %v for %v, want %v", isPermanent(err), err, tc.permanent)
			}
			if !tc.permanent && !errors.Is(err, tc.cause) {
				t.Fatalf("error %v, want %v", err, tc.cause)
			}
		})
	}
}
