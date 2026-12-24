package consumer_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type inputRecorder struct {
	store.ReferralRepository
	registered store.UserRegisteredInput
	completed  store.OrderCompletedInput
}

func (r *inputRecorder) ApplyUserRegistered(_ context.Context, in store.UserRegisteredInput) error {
	r.registered = in
	return nil
}

func (r *inputRecorder) ApplyOrderCompleted(_ context.Context, in store.OrderCompletedInput) error {
	r.completed = in
	return nil
}

func recordAt(t *testing.T, typ string, occurredAt *timestamppb.Timestamp, payload proto.Message) consume.Record {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "ev", Type: typ, OccurredAt: occurredAt, Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Value: value}
}

func TestBusinessTimeComesFromTheEventThenTheEnvelopeThenTheClock(t *testing.T) {
	inPayload, inEnvelope := t0.Add(-10*24*time.Hour), t0.Add(-24*time.Hour)
	for name, tc := range map[string]struct {
		payload, envelope *timestamppb.Timestamp
		want              time.Time
	}{
		"event time":         {timestamppb.New(inPayload), timestamppb.New(inEnvelope), inPayload},
		"no event time":      {nil, timestamppb.New(inEnvelope), inEnvelope},
		"invalid event time": {&timestamppb.Timestamp{Seconds: inPayload.Unix(), Nanos: -1}, timestamppb.New(inEnvelope), inEnvelope},
		"no time at all":     {nil, nil, t0},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &inputRecorder{}
			cfg := consumer.Config{Now: func() time.Time { return t0 }}
			registered := recordAt(t, typeUserRegistered, tc.envelope, &identityv1.UserRegistered{UserId: "invitee", RegisteredAt: tc.payload})
			if err := consumer.NewIdentityHandler(repo, cfg)(context.Background(), registered); err != nil {
				t.Fatal(err)
			}
			if got := repo.registered.RegisteredAt; !got.Equal(tc.want) {
				t.Errorf("RegisteredAt = %v, want %v", got, tc.want)
			}
			completed := recordAt(t, typeOrderCompleted, tc.envelope, &orderv1.OrderCompleted{
				OrderId: "o-1", BuyerId: "invitee", CompletedAt: tc.payload, ReturnWindowEndsAt: timestamppb.New(t0.Add(time.Hour)),
			})
			if err := consumer.NewOrderHandler(repo, cfg)(context.Background(), completed); err != nil {
				t.Fatal(err)
			}
			if got := repo.completed.CompletedAt; !got.Equal(tc.want) {
				t.Errorf("CompletedAt = %v, want %v", got, tc.want)
			}
			if !repo.registered.At.Equal(t0) || !repo.completed.At.Equal(t0) {
				t.Errorf("processing times = %v, %v; want the consumer clock", repo.registered.At, repo.completed.At)
			}
		})
	}
}
