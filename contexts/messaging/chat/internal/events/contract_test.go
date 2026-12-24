package events_test

import (
	"encoding/json"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/events"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

func TestTheChatEventIsTheGoldenOneThatNotificationReads(t *testing.T) {
	raw, err := os.ReadFile("testdata/chat_message_event.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Envelope, Payload json.RawMessage }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	wantEnvelope, wantMessage := &eventsv1.EventEnvelope{}, &chatv1.ChatMessage{}
	if err := protojson.Unmarshal(golden.Envelope, wantEnvelope); err != nil {
		t.Fatal(err)
	}
	if err := protojson.Unmarshal(golden.Payload, wantMessage); err != nil {
		t.Fatal(err)
	}

	msg := sampleMessage()
	msg.Content = "Dạ còn hàng bạn nhé"
	msg.Payload = ""
	row, err := events.BuildMessageOutboxRow(principalCtx("seller-1", "r1"), msg)
	if err != nil {
		t.Fatal(err)
	}
	envelope, message := decode(t, row.Payload)
	if want := string(message.ProtoReflect().Descriptor().FullName()); envelope.GetType() != want || row.EventType != want {
		t.Errorf("type = %q in the envelope and %q in the row, want the contract name %q", envelope.GetType(), row.EventType, want)
	}
	envelope.Payload = nil
	if !proto.Equal(envelope, wantEnvelope) {
		t.Errorf("envelope = %v, want %v", envelope, wantEnvelope)
	}
	if !proto.Equal(message, wantMessage) {
		t.Errorf("message = %v, want %v", message, wantMessage)
	}
}
